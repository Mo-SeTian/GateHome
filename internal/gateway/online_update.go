package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const onlineReleasesAPI = "https://api.github.com/repos/Mo-SeTian/GateHome/releases"
const onlineReleaseAPI = onlineReleasesAPI + "/latest"
const onlineReleaseBase = "https://github.com/Mo-SeTian/GateHome/releases/"
const onlineReleaseAssetsAPI = "https://api.github.com/repos/Mo-SeTian/GateHome/releases/assets/"
const maxReleaseNotesBytes = 64 << 10

type updateChannel string

const (
	stableChannel updateChannel = "stable"
	betaChannel   updateChannel = "beta"
)

func isBetaVersion(version string) bool {
	return strings.Contains(version, "-beta.")
}

func defaultUpdateChannel() updateChannel {
	if isBetaVersion(Version) {
		return betaChannel
	}
	return stableChannel
}

func parseUpdateChannel(channel updateChannel) (updateChannel, error) {
	switch channel {
	case "", stableChannel:
		return stableChannel, nil
	case betaChannel:
		return betaChannel, nil
	default:
		return "", errors.New("请选择正式版或 Beta 测试版渠道")
	}
}

func (channel updateChannel) acceptsVersion(version string) bool {
	return versionPattern.MatchString(version) && (channel == betaChannel) == isBetaVersion(version)
}

type onlineRelease struct {
	Channel          updateChannel `json:"channel"`
	Version          string        `json:"version"`
	PublishedAt      time.Time     `json:"published_at"`
	Size             int64         `json:"size"`
	UpdateAvailable  bool          `json:"update_available"`
	ReleaseURL       string        `json:"release_url"`
	ReleaseNotes     string        `json:"release_notes,omitempty"`
	CheckedAt        time.Time     `json:"checked_at"`
	CacheUntil       time.Time     `json:"cache_until"`
	assetURL, digest string
	assetID          int64
}

func validateGitHubToken(token string) error {
	if len(token) > 512 {
		return errors.New("GitHub Token 格式无效")
	}
	for _, ch := range token {
		if ch <= ' ' || ch > '~' {
			return errors.New("GitHub Token 格式无效，不可包含空格或控制字符")
		}
	}
	return nil
}

type onlineUpdateStatus struct {
	Channel    updateChannel `json:"channel"`
	Phase      string        `json:"phase"`
	Version    string        `json:"version"`
	Downloaded int64         `json:"downloaded"`
	Total      int64         `json:"total"`
	Error      string        `json:"error"`
	RetryAt    *time.Time    `json:"retry_at,omitempty"`
}

type onlineUpdateJob struct {
	mu                         sync.Mutex
	status                     onlineUpdateStatus
	preparedID, preparedDigest string
}

func (j *onlineUpdateJob) snapshot() onlineUpdateStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

func (j *onlineUpdateJob) setPhase(phase, message string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.status.Phase, j.status.Error = phase, message
	j.status.RetryAt = nil
}

func (j *onlineUpdateJob) setFailure(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.status.Phase, j.status.Error, j.status.RetryAt = "error", err.Error(), nil
	var limited *githubRateLimitError
	if errors.As(err, &limited) {
		j.status.RetryAt = &limited.retryAt
	}
}

func (j *onlineUpdateJob) preparedStage(m *Maintenance, release onlineRelease) string {
	j.mu.Lock()
	id, digest := j.preparedID, j.preparedDigest
	j.mu.Unlock()
	if id != "" && digest == release.digest && m.verifiedUpdateStage(id, release.Version) {
		return id
	}
	return ""
}

type updateProgressWriter struct {
	bytes  int64
	notify func(int64)
}

func (w *updateProgressWriter) Write(data []byte) (int, error) {
	w.bytes += int64(len(data))
	w.notify(w.bytes)
	return len(data), nil
}

func onlineUpdateClient(state State) *http.Client {
	c := outboundClient(state, 4*time.Minute)
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !allowedUpdateURL(r.URL) {
			return errors.New("更新下载重定向地址不受信任")
		}
		if r.URL.Hostname() != "api.github.com" {
			r.Header.Del("Authorization")
		}
		return nil
	}
	return c
}

func allowedUpdateURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	switch u.Hostname() {
	case "github.com", "api.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	}
	return false
}

func fetchOnlineUpdate(ctx context.Context, c *http.Client, address string, limit int64, token string) ([]byte, error) {
	return fetchOnlineUpdateProgress(ctx, c, address, limit, token, nil)
}

func fetchOnlineUpdateProgress(ctx context.Context, c *http.Client, address string, limit int64, token string, progress func(int64)) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !allowedUpdateURL(r.URL) {
		return nil, errors.New("更新请求无效")
	}
	r.Header.Set("User-Agent", "GateHome/"+Version)
	if r.URL.Hostname() == "api.github.com" {
		r.Header.Set("Accept", "application/vnd.github+json")
		if strings.HasPrefix(address, onlineReleaseAssetsAPI) {
			r.Header.Set("Accept", "application/octet-stream")
		}
		r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	}
	response, err := c.Do(r)
	if err != nil {
		return nil, errors.New("连接 GitHub 失败，请检查网络和已保存的出站代理")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusUnauthorized && token != "" {
			return nil, errors.New("GitHub Token 无效或已过期，请在更新页面更换或清除后重试")
		}
		if response.StatusCode == http.StatusTooManyRequests || (response.StatusCode == http.StatusForbidden && (response.Header.Get("X-RateLimit-Remaining") == "0" || response.Header.Get("Retry-After") != "")) {
			return nil, &githubRateLimitError{retryAt: githubRetryTime(response.Header)}
		}
		return nil, fmt.Errorf("GitHub 请求失败（HTTP %d），请稍后重试或检查出站代理", response.StatusCode)
	}
	if response.ContentLength > limit {
		return nil, errors.New("更新下载超过大小限制")
	}
	reader := io.LimitReader(response.Body, limit+1)
	if progress != nil {
		reader = io.TeeReader(reader, &updateProgressWriter{notify: progress})
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, errors.New("更新下载中断，请检查网络或出站代理后重试")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("更新下载超过大小限制")
	}
	return data, nil
}

type githubRelease struct {
	Tag         string    `json:"tag_name"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Body        string    `json:"body"`
	Assets      []struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		State  string `json:"state"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"assets"`
}

func truncateReleaseNotes(notes string) string {
	trimmed := strings.TrimSpace(notes)
	if len(trimmed) <= maxReleaseNotesBytes {
		return trimmed
	}
	cut := maxReleaseNotesBytes
	for cut > 0 && !utf8.RuneStart(trimmed[cut]) {
		cut--
	}
	return strings.TrimRight(trimmed[:cut], "\r\n ") + "\n…"
}

func (r githubRelease) versionFor(channel updateChannel) string {
	version := strings.TrimPrefix(r.Tag, "v")
	if r.Draft || r.Prerelease != (channel == betaChannel) || version == r.Tag ||
		r.PublishedAt.IsZero() || !channel.acceptsVersion(version) {
		return ""
	}
	return version
}

func latestOnlineRelease(ctx context.Context, c *http.Client, token string) (onlineRelease, error) {
	data, err := fetchOnlineUpdate(ctx, c, onlineReleaseAPI, 1<<20, token)
	if err != nil {
		return onlineRelease{}, err
	}
	var release githubRelease
	if json.Unmarshal(data, &release) != nil || release.versionFor(stableChannel) == "" {
		return onlineRelease{}, errors.New("GitHub 未返回有效的正式版本")
	}
	return release.update(stableChannel)
}

func latestBetaRelease(ctx context.Context, c *http.Client, token string) (onlineRelease, error) {
	const pageSize = 100
	var latest githubRelease
	var highest string
	for page := 1; page <= 10; page++ {
		address := fmt.Sprintf("%s?per_page=%d&page=%d", onlineReleasesAPI, pageSize, page)
		data, err := fetchOnlineUpdate(ctx, c, address, 8<<20, token)
		if err != nil {
			return onlineRelease{}, err
		}
		var releases []githubRelease
		if json.Unmarshal(data, &releases) != nil {
			return onlineRelease{}, errors.New("GitHub 返回的测试版列表无效")
		}
		for _, release := range releases {
			version := release.versionFor(betaChannel)
			if version == "" {
				continue
			}
			if comparison, _ := compareVersions(version, highest); highest == "" || comparison > 0 {
				latest, highest = release, version
			}
		}
		if len(releases) < pageSize {
			break
		}
	}
	if highest == "" {
		return onlineRelease{Channel: betaChannel}, nil
	}
	return latest.update(betaChannel)
}

func (release githubRelease) update(channel updateChannel) (onlineRelease, error) {
	version := release.versionFor(channel)
	comparison, err := compareVersions(version, Version)
	if err != nil {
		return onlineRelease{}, errors.New("GitHub 发行版本号无效")
	}
	name := "gatehouse-" + version + "-update.zip"
	wantURL := onlineReleaseBase + "download/" + release.Tag + "/" + name
	result := onlineRelease{
		Channel:         channel,
		Version:         version,
		PublishedAt:     release.PublishedAt,
		UpdateAvailable: comparison > 0,
		ReleaseURL:      onlineReleaseBase + "tag/" + release.Tag,
		ReleaseNotes:    truncateReleaseNotes(release.Body),
	}
	for _, asset := range release.Assets {
		if asset.Name != name {
			continue
		}
		digest := strings.TrimPrefix(asset.Digest, "sha256:")
		decoded, err := hex.DecodeString(digest)
		if result.assetURL != "" || asset.ID < 1 || asset.State != "uploaded" || asset.URL != wantURL || asset.Size < 1 || asset.Size > maxUpdateBytes || !strings.HasPrefix(asset.Digest, "sha256:") || err != nil || len(decoded) != sha256.Size {
			return onlineRelease{}, errors.New("更新包的地址、大小或 SHA-256 校验信息无效")
		}
		result.assetURL, result.digest, result.Size = asset.URL, strings.ToLower(digest), asset.Size
		result.assetID = asset.ID
	}
	if result.assetURL == "" {
		return onlineRelease{}, errors.New("该版本尚未提供完整的更新 ZIP，请稍后重试")
	}
	return result, nil
}

func downloadOnlineRelease(ctx context.Context, c *http.Client, release onlineRelease, token string) ([]byte, error) {
	return downloadOnlineReleaseProgress(ctx, c, release, token, nil)
}

func downloadOnlineReleaseProgress(ctx context.Context, c *http.Client, release onlineRelease, token string, progress func(int64)) ([]byte, error) {
	address := release.assetURL
	if token != "" {
		address = fmt.Sprintf("%s%d", onlineReleaseAssetsAPI, release.assetID)
	}
	data, err := fetchOnlineUpdateProgress(ctx, c, address, release.Size, token, progress)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != release.Size || hex.EncodeToString(sum[:]) != release.digest {
		return nil, errors.New("更新 ZIP 的大小或 SHA-256 校验失败，当前版本保持运行，请重新检查版本后重试")
	}
	return data, nil
}

func shouldPromoteBetaToStable(currentVersion, betaVersion string, stable onlineRelease) bool {
	if stable.Version == "" || !stable.UpdateAvailable {
		return false
	}
	if cmpCurrent, err := compareVersions(stable.Version, currentVersion); err != nil || cmpCurrent <= 0 {
		return false
	}
	if betaVersion != "" {
		if cmpBeta, err := compareVersions(stable.Version, betaVersion); err != nil || cmpBeta <= 0 {
			return false
		}
	}
	return true
}

func (a *Admin) checkOnlineRelease(ctx context.Context, client *http.Client, state State, channel updateChannel) (onlineRelease, error) {
	release, err := a.releaseCache.latest(ctx, client, state, channel)
	if channel == betaChannel && isBetaVersion(Version) {
		betaVersion := ""
		if err == nil {
			betaVersion = release.Version
		}
		if stable, stableErr := a.releaseCache.latest(ctx, client, state, stableChannel); stableErr == nil && shouldPromoteBetaToStable(Version, betaVersion, stable) {
			return stable, nil
		}
	}
	if err != nil {
		return onlineRelease{}, err
	}
	return release, nil
}

func (a *Admin) onlineUpdateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/maintenance/online-update-status", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, 200, a.onlineUpdate.snapshot())
	}))
	mux.HandleFunc("POST /api/maintenance/check-online-update", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Channel updateChannel `json:"channel"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		channel := input.Channel
		if channel == "" {
			channel = defaultUpdateChannel()
		}
		channel, err := parseUpdateChannel(channel)
		if err != nil {
			apiError(w, 400, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		state := a.store.Snapshot()
		client := onlineUpdateClient(state)
		defer closeClient(client)
		release, err := a.checkOnlineRelease(ctx, client, state, channel)
		if err != nil {
			onlineCheckError(w, err)
			return
		}
		jsonResponse(w, 200, release)
	}))
	mux.HandleFunc("POST /api/maintenance/download-online-update", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Version string        `json:"version"`
			Channel updateChannel `json:"channel"`
		}
		if !decodeBody(w, r, &input) {
			return
		}
		channel := input.Channel
		if channel == "" {
			channel = defaultUpdateChannel()
		}
		channel, err := parseUpdateChannel(channel)
		if err != nil {
			apiError(w, 400, err.Error())
			return
		}
		comparison, err := compareVersions(input.Version, Version)
		if err != nil || comparison <= 0 || !channel.acceptsVersion(input.Version) {
			apiError(w, 400, "请选择当前渠道中检查到的更高版本")
			return
		}
		// Return promptly even when another download or config write owns the lock.
		if !a.updateMu.TryLock() {
			apiError(w, 409, "正在保存配置或执行维护操作，请稍后重试")
			return
		}
		if a.maintenance == nil || !a.maintenance.Available() {
			a.updateMu.Unlock()
			apiError(w, 409, "此部署尚未启用自动维护，请使用 Linux 安装脚本或更新后的 Docker 部署")
			return
		}
		if err := a.maintenance.checkSunPanelFiles(); err != nil {
			a.updateMu.Unlock()
			apiError(w, 409, err.Error())
			return
		}
		if a.maintenance.Busy() {
			a.updateMu.Unlock()
			apiError(w, 409, "正在执行维护操作，请稍后重试")
			return
		}
		state := a.store.Snapshot()
		if err := checkBackupCapacity(a.store.paths, state); err != nil {
			a.updateMu.Unlock()
			apiError(w, 400, err.Error())
			return
		}
		a.onlineUpdate.mu.Lock()
		a.onlineUpdate.status = onlineUpdateStatus{Channel: channel, Phase: "checking", Version: input.Version}
		a.onlineUpdate.mu.Unlock()
		jsonResponse(w, 202, a.onlineUpdate.snapshot())
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go func() {
			defer a.updateMu.Unlock()
			if err := a.runOnlineUpdate(state, input.Version, channel); err != nil {
				a.releaseCache.noteLimit(state, err)
				a.onlineUpdate.setFailure(err)
				if a.logs != nil {
					a.logs.Add(LogEntry{Category: "admin", Action: "在线更新", Target: input.Version, OK: false, Message: err.Error()})
				}
			}
		}()
	}))
	mux.HandleFunc("POST /api/maintenance/apply-online-update", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var input struct{}
		if !decodeBody(w, r, &input) {
			return
		}
		if !a.updateMu.TryLock() {
			apiError(w, 409, "正在保存配置或执行维护操作，请稍后重试")
			return
		}
		defer a.updateMu.Unlock()
		if a.maintenance == nil || !a.maintenance.Available() {
			apiError(w, 409, "此部署尚未启用自动维护，请使用 Linux 安装脚本或更新后的 Docker 部署")
			return
		}
		if err := a.maintenance.checkSunPanelFiles(); err != nil {
			apiError(w, 409, err.Error())
			return
		}
		if a.maintenance.Busy() {
			apiError(w, 409, "正在执行维护操作，请稍后重试")
			return
		}
		a.onlineUpdate.mu.Lock()
		status := a.onlineUpdate.status
		id := a.onlineUpdate.preparedID
		a.onlineUpdate.mu.Unlock()
		if status.Phase != "ready_to_restart" || id == "" || status.Version == "" {
			apiError(w, 409, "当前没有已就绪的在线更新包，请先下载并校验更新")
			return
		}
		if !a.maintenance.refreshStageExpiry(id, "update") {
			a.onlineUpdate.mu.Lock()
			a.onlineUpdate.preparedID, a.onlineUpdate.preparedDigest = "", ""
			a.onlineUpdate.mu.Unlock()
			const expiredMsg = "已暂存的更新包已失效，请重新下载在线更新"
			a.onlineUpdate.setPhase("error", expiredMsg)
			apiError(w, 409, expiredMsg)
			return
		}
		state := a.store.Snapshot()
		if err := checkBackupCapacity(a.store.paths, state); err != nil {
			apiError(w, 400, err.Error())
			return
		}
		if err := checkRestartPorts(a.ports, state.Config); err != nil {
			apiError(w, 409, err.Error())
			return
		}
		if err := a.maintenance.schedule(id, "update"); err != nil {
			apiError(w, 400, err.Error())
			return
		}
		a.onlineUpdate.setPhase("restarting", "")
		if a.logs != nil {
			a.logs.Add(LogEntry{Category: "admin", Action: "在线更新", Target: status.Version, OK: true, Message: "用户确认立即重启，正在应用已校验的更新包"})
		}
		jsonResponse(w, 202, map[string]any{
			"message": "正在重启并应用更新，请稍后重新登录",
			"phase":   "restarting",
			"version": status.Version,
		})
		_ = http.NewResponseController(w).Flush()
		a.maintenance.requestRestart()
	}))
}

func (a *Admin) runOnlineUpdate(state State, version string, channel updateChannel) error {
	if err := checkBackupCapacity(a.store.paths, state); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	client := onlineUpdateClient(state)
	defer closeClient(client)
	release, err := a.releaseCache.latest(ctx, client, state, channel)
	if err != nil {
		return err
	}
	if release.Version != version || !release.UpdateAvailable {
		return errors.New("所选渠道的最新版本已变化，请重新检查版本后更新")
	}
	id := a.onlineUpdate.preparedStage(a.maintenance, release)
	if id == "" {
		a.onlineUpdate.mu.Lock()
		a.onlineUpdate.status.Phase, a.onlineUpdate.status.Total = "downloading", release.Size
		a.onlineUpdate.mu.Unlock()
		data, err := downloadOnlineReleaseProgress(ctx, client, release, state.GitHubToken, func(downloaded int64) {
			a.onlineUpdate.mu.Lock()
			a.onlineUpdate.status.Downloaded = downloaded
			a.onlineUpdate.mu.Unlock()
		})
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return errors.New("更新下载超时，请检查网络或出站代理后重试")
		}
		a.onlineUpdate.setPhase("verifying", "")
		result, err := a.maintenance.inspectUpdateVersion(data, release.Version)
		if err != nil {
			return err
		}
		id = result["id"].(string)
		a.onlineUpdate.mu.Lock()
		a.onlineUpdate.preparedID, a.onlineUpdate.preparedDigest = id, release.digest
		a.onlineUpdate.mu.Unlock()
	}
	a.onlineUpdate.setPhase("verifying", "")
	if err := checkRestartPorts(a.ports, state.Config); err != nil {
		return err
	}
	a.onlineUpdate.mu.Lock()
	a.onlineUpdate.status.Phase = "ready_to_restart"
	a.onlineUpdate.status.Error = ""
	a.onlineUpdate.status.RetryAt = nil
	if a.onlineUpdate.status.Total > 0 {
		a.onlineUpdate.status.Downloaded = a.onlineUpdate.status.Total
	}
	a.onlineUpdate.mu.Unlock()
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "在线更新", Target: release.Version, OK: true, Message: "更新包已下载并校验完成，等待手动重启生效"})
	}
	return nil
}
