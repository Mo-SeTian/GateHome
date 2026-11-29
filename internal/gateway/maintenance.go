package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

type maintenanceOperation struct {
	Kind            string `json:"kind"`
	Version         string `json:"version"`
	Digest          string `json:"digest,omitempty"`
	FromVersion     string `json:"from_version,omitempty"`
	BackupID        string `json:"backup_id,omitempty"`
	CreatedBackupID string `json:"created_backup_id,omitempty"`
}
type maintenanceStage struct {
	ID, Kind, Version, Digest string
	Created                   time.Time
	Payload                   *backupPayload
}
type Maintenance struct {
	mu            sync.Mutex
	dir, appDir   string
	paths         StoragePaths
	supervised    bool
	backupFiles   bool
	sunPanelFiles bool
	updateHistory bool
	stage         *maintenanceStage
	busy          bool
	restart       chan struct{}
}

func NewMaintenance(data, appDir string) (*Maintenance, error) {
	return NewMaintenancePaths(legacyStorage(data), appDir)
}

func NewMaintenancePaths(paths StoragePaths, appDir string) (*Maintenance, error) {
	dir := filepath.Join(paths.Data, "maintenance")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Maintenance{dir: dir, appDir: appDir, paths: paths, supervised: os.Getenv("GATEHOUSE_SUPERVISED") == "1", backupFiles: os.Getenv("GATEHOUSE_BACKUP_FILES") == "1", sunPanelFiles: os.Getenv("GATEHOUSE_SUNPANEL_STORAGE") == "1", updateHistory: os.Getenv("GATEHOUSE_UPDATE_HISTORY") == "1", restart: make(chan struct{}, 1)}, nil
}

func (m *Maintenance) Available() bool {
	return m.appDir != "" && m.supervised && runtime.GOOS == "linux" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")
}

const updateLauncherRequired = "请先使用新版安装包更新启动器，或重新部署新版 Docker 镜像"

func (m *Maintenance) UpdateHistoryAvailable() bool {
	return m != nil && m.Available() && m.sunPanelFiles && m.updateHistory
}
func (m *Maintenance) Busy() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.busy
}
func (m *Maintenance) SunPanelFilesSupported() bool {
	return m != nil && m.sunPanelFiles
}
func (m *Maintenance) RestartSignal() <-chan struct{} { return m.restart }
func (m *Maintenance) requestRestart() {
	select {
	case m.restart <- struct{}{}:
	default:
	}
}

func (m *Maintenance) inspectUpdate(data []byte) (map[string]any, error) {
	return m.inspectUpdateVersion(data, "")
}

func (m *Maintenance) verifiedUpdateStage(id, version string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy || m.stage == nil || m.stage.ID != id || m.stage.Kind != "update" || m.stage.Version != version || time.Since(m.stage.Created) > 15*time.Minute {
		return false
	}
	binary, err := os.ReadFile(filepath.Join(m.dir, "update-staged"))
	sum := sha256.Sum256(binary)
	return err == nil && hex.EncodeToString(sum[:]) == m.stage.Digest
}

// refreshStageExpiry validates an already-staged artifact on disk and resets its TTL so manual confirmation stays valid.
func (m *Maintenance) refreshStageExpiry(id, kind string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy || m.stage == nil || m.stage.ID != id || m.stage.Kind != kind || m.stage.Digest == "" {
		return false
	}
	if kind == "update" {
		binary, err := os.ReadFile(filepath.Join(m.dir, "update-staged"))
		if err != nil {
			return false
		}
		sum := sha256.Sum256(binary)
		if hex.EncodeToString(sum[:]) != m.stage.Digest {
			return false
		}
	}
	m.stage.Created = time.Now()
	return true
}

func (m *Maintenance) inspectUpdateVersion(data []byte, expectedVersion string) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy {
		return nil, errors.New("正在执行维护操作")
	}
	version, binary, err := inspectRelease(data, releaseArch())
	if err != nil {
		return nil, err
	}
	if expectedVersion != "" && version != expectedVersion {
		return nil, errors.New("更新包版本与 GitHub 发行版本不一致，请重新检查版本")
	}
	id, err := stageID()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(binary)
	if err := atomicWrite(filepath.Join(m.dir, "update-staged"), binary); err != nil {
		return nil, errors.New("更新暂存失败")
	}
	m.stage = &maintenanceStage{ID: id, Kind: "update", Version: version, Digest: hex.EncodeToString(sum[:]), Created: time.Now()}
	comparison, _ := compareVersions(version, Version)
	message := "校验通过，应用时会先创建回退备份，再安装更新"
	if comparison <= 0 {
		message = "更新包版本不高于当前版本，无需更新"
	} else if !m.Available() {
		message = "可检查更新包，应用更新需要 Linux 安装脚本或新版 Docker 启动方式"
	} else if !m.UpdateHistoryAvailable() {
		message = "校验通过，可正常更新；当前启动器不支持保留更新前备份和历史版本回退"
	}
	compatible := m.checkSunPanelFiles()
	if compatible != nil && m.Available() {
		message = compatible.Error()
	}
	return map[string]any{"id": id, "version": version, "can_apply": m.Available() && comparison > 0 && compatible == nil, "message": message}, nil
}

func (m *Maintenance) inspectBackup(data []byte, password string, adminPort int) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy {
		return nil, errors.New("正在执行维护操作")
	}
	payload, manifest, err := decodeBackup(data, password)
	if err != nil {
		return nil, err
	}
	if err := validateAdminPort(payload.State.Config, adminPort); err != nil {
		return nil, errors.New("备份业务端口与当前管理端口冲突")
	}
	id, err := stageID()
	if err != nil {
		return nil, err
	}
	// A single private staging slot bounds disk and memory use; passwords are not stored.
	if err := writeJSON(filepath.Join(m.dir, "restore-staged.json"), payload); err != nil {
		return nil, errors.New("恢复暂存失败")
	}
	m.stage = &maintenanceStage{ID: id, Kind: "restore", Version: Version, Created: time.Now()}
	c := payload.State.Config
	images, logs, caches := backupFileCounts(payload)
	compatible := m.checkSunPanelFiles()
	canApply := m.Available() && (payload.Files == nil || m.backupFiles) && compatible == nil
	message := "恢复会覆盖当前配置和管理员账户；完成后使用备份时的管理员账号和管理密码登录"
	if payload.Files != nil && !m.backupFiles && m.Available() {
		message = "当前启动器不支持完整数据恢复。请使用此版本安装脚本更新启动器，再重新检查备份；仅网页更新程序不会更新启动器。"
	}
	if compatible != nil && m.Available() {
		message = compatible.Error()
	}
	if payload.SkippedImages > 0 {
		message += fmt.Sprintf(" 已跳过 %d 张缺失或无效的图标，相关反代将使用默认图标。", payload.SkippedImages)
	}
	return map[string]any{"id": id, "version": manifest.Version, "created_at": manifest.CreatedAt, "can_apply": canApply, "routes": len(c.Routes), "forwards": len(c.Forwards), "groups": len(c.Groups), "sunpanel_files": sunPanelFileCount(payload.Files), "sunpanel_images": sunPanelBackupImageCount(payload.Files), "mihomo_files": mihomoFileCount(payload.Files), "ddns_groups": len(c.DDNS.Groups), "firewalls": len(c.Firewalls), "subscriptions": len(c.Subscriptions), "certificates": len(payload.Certificates), "images": images, "log_entries": logs, "subscription_caches": caches, "includes_files": payload.Files != nil, "token_configured": payload.State.HasDNSToken(), "message": message}, nil
}

func stageID() (string, error) {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}

func (m *Maintenance) schedule(id, kind string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.Available() {
		return errors.New("此部署尚未启用自动维护，请使用 Linux 安装脚本或更新后的 Docker 部署")
	}
	if m.busy {
		return errors.New("正在执行维护操作")
	}
	if m.stage == nil || m.stage.ID != id || m.stage.Kind != kind || time.Since(m.stage.Created) > 15*time.Minute {
		return errors.New("暂存包不存在或已过期，请重新上传并检查")
	}
	if kind == "update" {
		cmp, err := compareVersions(m.stage.Version, Version)
		if err != nil || cmp <= 0 {
			return errors.New("只可更新到更高版本")
		}
	}
	var current State
	stateData, err := os.ReadFile(m.paths.file("state.json"))
	if err != nil || json.Unmarshal(stateData, &current) != nil {
		return errors.New("当前配置无法进行容量预检")
	}
	if err := checkBackupCapacity(m.paths, current); err != nil {
		return err
	}
	if kind == "restore" {
		var payload diskBackup
		data, err := os.ReadFile(filepath.Join(m.dir, "restore-staged.json"))
		if err != nil || json.Unmarshal(data, &payload) != nil {
			return errors.New("恢复暂存数据无效")
		}
		if payload.Files != nil && !m.backupFiles {
			return errors.New("请先使用此版本安装脚本更新启动器，才能完整恢复图片、日志和订阅缓存")
		}
		var state State
		if json.Unmarshal(payload.State, &state) != nil {
			return errors.New("恢复配置无效")
		}
		if err := m.checkSunPanelFiles(); err != nil {
			return err
		}
	} else if err := m.checkSunPanelFiles(); err != nil {
		return err
	}
	op := maintenanceOperation{Kind: kind, Version: m.stage.Version, Digest: m.stage.Digest}
	if kind == "update" && m.UpdateHistoryAvailable() {
		op.FromVersion = Version
	}
	if err := writeJSON(filepath.Join(m.dir, "operation.json"), op); err != nil {
		return errors.New("维护操作写入失败")
	}
	m.busy = true
	return nil
}

func (m *Maintenance) scheduleRestart() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.Available() {
		return errors.New("此部署未启用启动管理程序，请使用安装脚本或新版 Docker 启动方式")
	}
	if m.busy {
		return errors.New("正在执行维护操作")
	}
	// A plain restart does not mutate data, so legacy launchers can still apply it.
	// Full update and restore operations remain guarded by checkSunPanelFiles.
	binary, err := os.ReadFile(filepath.Join(m.appDir, "gatehouse"))
	if err != nil {
		return errors.New("当前程序读取失败")
	}
	if err := validateELF(binary, releaseArch()); err != nil {
		return err
	}
	sum := sha256.Sum256(binary)
	if err := atomicWrite(filepath.Join(m.dir, "update-staged"), binary); err != nil {
		return errors.New("重启暂存失败")
	}
	if err := writeJSON(filepath.Join(m.dir, "operation.json"), maintenanceOperation{Kind: "update", Version: Version, Digest: hex.EncodeToString(sum[:])}); err != nil {
		return errors.New("重启请求写入失败")
	}
	m.busy = true
	return nil
}

func (m *Maintenance) markReady() error {
	return writeJSON(filepath.Join(m.dir, "ready.json"), map[string]any{"pid": os.Getpid(), "version": Version})
}

func copyProgram(source, destination string) error {
	b, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return writeProgram(destination, b)
}

func writeProgram(destination string, b []byte) error {
	if err := atomicWrite(destination, b); err != nil {
		return err
	}
	if err := os.Chmod(destination, 0750); err != nil {
		return err
	}
	return syncUpdateDir(filepath.Dir(destination))
}

func (m *Maintenance) beginTransition() (bool, error) {
	path := filepath.Join(m.dir, "operation.json")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var op maintenanceOperation
	if json.Unmarshal(b, &op) != nil || (op.Kind != "update" && op.Kind != "restore" && op.Kind != "rollback") {
		return false, errors.New("维护请求无效")
	}
	var program []byte
	var restored diskBackup
	switch op.Kind {
	case "update":
		program, err = readUpdateFile(filepath.Join(m.dir, "update-staged"), maxUpdateExpandedBytes)
		if err != nil || digestBytes(program) != op.Digest {
			return false, errors.New("暂存程序校验失败")
		}
		if err := validateELF(program, releaseArch()); err != nil {
			return false, err
		}
		if op.FromVersion != "" {
			if comparison, err := compareVersions(op.Version, op.FromVersion); err != nil || comparison <= 0 {
				return false, errors.New("更新版本无效")
			}
		}
	case "rollback":
		var backup updateBackup
		backup, restored, program, err = m.loadUpdateBackup(op.BackupID)
		if err != nil || backup.Version != op.Version {
			return false, errors.New("更新回退备份无效")
		}
	case "restore":
		b, err := os.ReadFile(filepath.Join(m.dir, "restore-staged.json"))
		if err != nil || json.Unmarshal(b, &restored) != nil {
			return false, errors.New("暂存备份无效")
		}
	}
	previous, err := snapshotDiskPaths(m.paths)
	if err != nil {
		return false, err
	}
	snapshot, err := json.Marshal(previous)
	if err != nil {
		return false, err
	}
	if err := atomicWrite(filepath.Join(m.dir, "rollback.json"), snapshot); err != nil {
		return false, err
	}
	if err := copyProgram(filepath.Join(m.appDir, "gatehouse"), filepath.Join(m.appDir, "gatehouse.previous")); err != nil {
		return false, err
	}
	if op.Kind == "update" && op.FromVersion != "" {
		createdID, err := m.saveUpdateBackupUnpruned(op.FromVersion, op.Version, snapshot)
		if err != nil {
			return false, errors.New("更新前自动备份失败，已取消更新")
		}
		op.CreatedBackupID = createdID
	}
	// Persist the transaction before any mutation, so interrupted startups can roll back.
	if err := writeJSON(filepath.Join(m.dir, "transition.json"), op); err != nil {
		return false, err
	}
	if err := syncUpdateDir(m.dir); err != nil {
		return true, err
	}
	if op.Kind != "update" {
		var oldRevision struct {
			Revision int `json:"revision"`
		}
		if json.Unmarshal(previous.State, &oldRevision) != nil {
			return true, errors.New("原配置版本无效")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(restored.State, &fields) != nil {
			return true, errors.New("恢复配置无效")
		}
		fields["revision"], _ = json.Marshal(oldRevision.Revision + 1)
		state, _ := json.Marshal(fields)
		if err := restoreFilesPaths(m.paths, state, restored.Certificates, restored.Files); err != nil {
			return true, err
		}
	}
	if program != nil {
		return true, writeProgram(filepath.Join(m.appDir, "gatehouse"), program)
	}
	return true, nil
}

func (m *Maintenance) rollbackTransition() error {
	b, err := os.ReadFile(filepath.Join(m.dir, "rollback.json"))
	if err != nil {
		return err
	}
	var previous diskBackup
	if json.Unmarshal(b, &previous) != nil {
		return errors.New("回滚数据无效")
	}
	for _, target := range restoreTargets(m.paths, true, previous.Files) {
		if err := os.RemoveAll(target.path + ".restore-old"); err != nil {
			return err
		}
	}
	if err := restoreFilesPaths(m.paths, previous.State, previous.Certificates, previous.Files); err != nil {
		return err
	}
	if err := copyProgram(filepath.Join(m.appDir, "gatehouse.previous"), filepath.Join(m.appDir, "gatehouse")); err != nil {
		return err
	}
	if tb, err := os.ReadFile(filepath.Join(m.dir, "transition.json")); err == nil {
		var op maintenanceOperation
		if json.Unmarshal(tb, &op) == nil && validUpdateBackupID(op.CreatedBackupID) {
			_ = os.RemoveAll(filepath.Join(m.updateBackupDir(), op.CreatedBackupID))
			_ = syncUpdateDir(m.updateBackupDir())
		}
	}
	return m.finishTransitionFiles(false)
}

func (m *Maintenance) finishTransition() error {
	return m.finishTransitionFiles(true)
}

func (m *Maintenance) finishTransitionFiles(prune bool) error {
	if prune {
		if tb, err := os.ReadFile(filepath.Join(m.dir, "transition.json")); err == nil {
			var op maintenanceOperation
			if json.Unmarshal(tb, &op) == nil && op.CreatedBackupID != "" {
				if err := m.pruneUpdateBackups(); err != nil {
					return err
				}
			}
		}
	}
	for _, name := range []string{"operation.json", "transition.json", "rollback.json", "restore-staged.json", "update-staged"} {
		if err := os.Remove(filepath.Join(m.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return syncUpdateDir(m.dir)
}
