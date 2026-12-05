package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type DockerInstallReq struct {
	Mirror          string `json:"mirror"` // "aliyun" | "tuna" | "official"
	InstallCompose  bool   `json:"install_compose"`
	ConfigureDaemon bool   `json:"configure_daemon"`
	EnableSystemd   bool   `json:"enable_systemd"`
}

type DockerInstallStatus struct {
	Running    bool     `json:"running"`
	Done       bool     `json:"done"`
	Success    bool     `json:"success"`
	Step       int      `json:"step"` // 0..4
	StepLabel  string   `json:"step_label"`
	Error      string   `json:"error,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	FinishedAt string   `json:"finished_at,omitempty"`
	Logs       []string `json:"logs"`
}

func (m *dockerManager) GetInstallStatus() DockerInstallStatus {
	m.installMu.Lock()
	defer m.installMu.Unlock()
	cp := m.installJob
	cp.Logs = append([]string(nil), m.installJob.Logs...)
	return cp
}

func (m *dockerManager) appendInstallLog(step int, label, line string) {
	m.installMu.Lock()
	defer m.installMu.Unlock()
	if step > 0 {
		m.installJob.Step = step
	}
	if label != "" {
		m.installJob.StepLabel = label
	}
	if line != "" {
		m.installJob.Logs = append(m.installJob.Logs, line)
		if len(m.installJob.Logs) > 300 {
			m.installJob.Logs = m.installJob.Logs[len(m.installJob.Logs)-300:]
		}
	}
}

func (m *dockerManager) StartHostInstall(req DockerInstallReq) error {
	if m.GetConfig().ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止执行宿主机安装")
	}
	host := detectHostInfo()
	if !host.IsLinuxHost {
		return errors.New(host.InstallReason)
	}
	if !host.CanInstallDocker {
		return errors.New(host.InstallReason)
	}

	m.installMu.Lock()
	if m.installJob.Running {
		m.installMu.Unlock()
		return errors.New("宿主机 Docker 安装任务正在执行中，请稍候")
	}
	m.installJob = DockerInstallStatus{
		Running:   true,
		Step:      1,
		StepLabel: "环境检测",
		StartedAt: time.Now().Format(time.RFC3339),
		Logs: []string{
			fmt.Sprintf("[1/4] 检测到宿主机：%s (%s/%s)，开始安装 Docker…", host.Distro, runtime.GOOS, runtime.GOARCH),
		},
	}
	m.installMu.Unlock()

	go m.runHostInstall(req)
	return nil
}

func (m *dockerManager) runHostInstall(req DockerInstallReq) {
	finish := func(err error) {
		m.installMu.Lock()
		defer m.installMu.Unlock()
		m.installJob.Running = false
		m.installJob.Done = true
		m.installJob.FinishedAt = time.Now().Format(time.RFC3339)
		if err != nil {
			m.installJob.Success = false
			m.installJob.Error = err.Error()
			m.installJob.Logs = append(m.installJob.Logs, "[失败] "+err.Error())
		} else {
			m.installJob.Success = true
			m.installJob.Step = 4
			m.installJob.StepLabel = "安装完成"
			m.installJob.Logs = append(m.installJob.Logs, "[完成] Docker 引擎安装并启动成功！")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	// Step 2: Prepare install script command
	m.appendInstallLog(2, "配置软件源", "[2/4] 正在准备 Docker 安装脚本与软件源…")
	mirrorFlag := ""
	switch strings.ToLower(strings.TrimSpace(req.Mirror)) {
	case "aliyun":
		mirrorFlag = "--mirror Aliyun"
	case "tuna":
		mirrorFlag = "--mirror AzureChinaCloud"
	default:
		mirrorFlag = ""
	}
	installCmd := fmt.Sprintf("curl -fsSL https://get.docker.com | sh -s -- %s", mirrorFlag)
	if mirrorFlag == "" {
		installCmd = "curl -fsSL https://get.docker.com | sh"
	}

	m.appendInstallLog(3, "安装引擎", "[3/4] 执行安装命令："+installCmd)
	if err := m.execPrivilegedStream(ctx, installCmd); err != nil {
		finish(fmt.Errorf("执行 Docker 安装脚本失败: %w", err))
		return
	}

	// Step 4: Configure daemon.json & enable systemd
	m.appendInstallLog(4, "启动验证", "[4/4] 配置守护进程并验证 /var/run/docker.sock…")
	if req.ConfigureDaemon {
		daemonCfg := map[string]any{
			"log-driver": "json-file",
			"log-opts": map[string]string{
				"max-size": "50m",
				"max-file": "3",
			},
		}
		if raw, err := json.MarshalIndent(daemonCfg, "", "  "); err == nil {
			if os.Geteuid() == 0 {
				_ = os.MkdirAll("/etc/docker", 0o755)
				if _, statErr := os.Stat("/etc/docker/daemon.json"); os.IsNotExist(statErr) {
					_ = os.WriteFile("/etc/docker/daemon.json", raw, 0o644)
					m.appendInstallLog(4, "启动验证", "已写入默认 /etc/docker/daemon.json（开启 50MB 日志轮转）")
				}
			}
		}
	}

	if req.EnableSystemd {
		if _, err := exec.LookPath("systemctl"); err == nil {
			_ = m.execPrivilegedStream(ctx, "systemctl enable --now docker")
		}
	}

	// Verify docker socket connectivity
	var lastErr error
	for i := 0; i < 6; i++ {
		st := m.Status(ctx, defaultDockerEndpoint)
		if st.Connected {
			m.appendInstallLog(4, "启动验证", fmt.Sprintf("连接验证通过：Docker Engine %s (API %s)", st.EngineVersion, st.APIVersion))
			finish(nil)
			return
		}
		lastErr = errors.New(st.Error)
		time.Sleep(2 * time.Second)
	}
	if lastErr == nil {
		lastErr = errors.New("安装脚本已退出，但未检测到运行中的 /var/run/docker.sock")
	}
	finish(lastErr)
}

func (m *dockerManager) execPrivilegedStream(ctx context.Context, shellCmd string) error {
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", shellCmd)
	} else {
		cmd = exec.CommandContext(ctx, "sudo", "-n", "/bin/sh", "-c", shellCmd)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(io.LimitReader(stdout, 4<<20))
	sc.Buffer(make([]byte, 32*1024), 256*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			m.appendInstallLog(0, "", line)
		}
	}
	return cmd.Wait()
}

// Helper for compose directory auto-creation check
func ensureDirWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe := filepath.Join(dir, fmt.Sprintf(".gh-write-test-%d", time.Now().UnixNano()))
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}
