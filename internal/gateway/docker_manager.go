package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultDockerEndpoint = "unix:///var/run/docker.sock"
	dockerAPIVersion      = "v1.43"
	defaultDockerNoProxy  = "localhost,127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
	dockerProxyDropInPath = "/etc/systemd/system/docker.service.d/gatehome-proxy.conf"
)

type DockerConfig struct {
	Endpoint     string   `json:"endpoint"`
	ComposeRoots []string `json:"compose_roots"`
	ReadOnly     bool     `json:"read_only"`
	HTTPProxy    string   `json:"http_proxy,omitempty"`
	HTTPSProxy   string   `json:"https_proxy,omitempty"`
	NoProxy      string   `json:"no_proxy,omitempty"`
	PullProxy    string   `json:"pull_proxy,omitempty"`
}

type DockerProxyApplyReq struct {
	HTTPProxy  string `json:"http_proxy"`
	HTTPSProxy string `json:"https_proxy"`
	NoProxy    string `json:"no_proxy"`
}

type DockerProxyApplyResult struct {
	OK        bool         `json:"ok"`
	Applied   bool         `json:"applied"`
	Message   string       `json:"message"`
	ManualCmd string       `json:"manual_cmd,omitempty"`
	Status    DockerStatus `json:"status"`
}

type DockerProxyTestResult struct {
	OK         bool   `json:"ok"`
	ProxyURL   string `json:"proxy_url"`
	StatusCode int    `json:"status_code,omitempty"`
	LatencyMS  int64  `json:"latency_ms"`
	Message    string `json:"message"`
}

type DockerHostInfo struct {
	OS               string `json:"os"`
	Arch             string `json:"arch"`
	Distro           string `json:"distro"`
	InContainer      bool   `json:"in_container"`
	IsLinuxHost      bool   `json:"is_linux_host"`
	HasSystemd       bool   `json:"has_systemd"`
	PackageManager   string `json:"package_manager"`
	CanInstallDocker bool   `json:"can_install_docker"`
	InstallReason    string `json:"install_reason,omitempty"`
	HasComposeCLI    bool   `json:"has_compose_cli"`
	ManualInstallCmd string `json:"manual_install_cmd"`
}

type DockerStatus struct {
	Connected       bool           `json:"connected"`
	Error           string         `json:"error,omitempty"`
	Mode            string         `json:"mode"` // "linux-host" | "docker-mount" | "remote" | "other"
	Endpoint            string         `json:"endpoint"`
	ReadOnly            bool           `json:"read_only"`
	PullProxy           string         `json:"pull_proxy,omitempty"`
	DaemonHTTPProxy     string         `json:"daemon_http_proxy,omitempty"`
	DaemonHTTPSProxy    string         `json:"daemon_https_proxy,omitempty"`
	DaemonNoProxy       string         `json:"daemon_no_proxy,omitempty"`
	MihomoProxyURL      string         `json:"mihomo_proxy_url,omitempty"`
	MihomoRunning       bool           `json:"mihomo_running"`
	CanApplyDaemonProxy bool           `json:"can_apply_daemon_proxy"`
	EngineVersion       string         `json:"engine_version,omitempty"`
	APIVersion      string         `json:"api_version,omitempty"`
	ContainersTotal int            `json:"containers_total"`
	ContainersRun   int            `json:"containers_running"`
	ContainersStop  int            `json:"containers_stopped"`
	ImagesCount     int            `json:"images_count"`
	MemTotal        int64          `json:"mem_total"`
	NCPU            int            `json:"ncpu"`
	ComposeRoots    []string       `json:"compose_roots"`
	Host            DockerHostInfo `json:"host"`
}

type DockerPortMapping struct {
	IP          string `json:"ip,omitempty"`
	PrivatePort int    `json:"private_port"`
	PublicPort  int    `json:"public_port,omitempty"`
	Type        string `json:"type"`
}

type DockerContainerSummary struct {
	ID             string              `json:"id"`
	ShortID        string              `json:"short_id"`
	Name           string              `json:"name"`
	Image          string              `json:"image"`
	State          string              `json:"state"`
	Status         string              `json:"status"`
	Created        int64               `json:"created"`
	Ports          []DockerPortMapping `json:"ports"`
	PortStrings    []string            `json:"port_strings"`
	NetworkMode    string              `json:"network_mode"`
	ComposeProject string              `json:"compose_project,omitempty"`
	ComposeService string              `json:"compose_service,omitempty"`
	ComposeFile    string              `json:"compose_file,omitempty"`
	Labels         map[string]string   `json:"labels,omitempty"`
}

type DockerContainerDetail struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	State         string            `json:"state"`
	Status        string            `json:"status"`
	RestartPolicy string            `json:"restart_policy"`
	NetworkMode   string            `json:"network_mode"`
	Env           []string          `json:"env"`
	Ports         []string          `json:"ports"`
	Binds         []string          `json:"binds"`
	Cmd           []string          `json:"cmd,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
}

type DockerContainerCreateReq struct {
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	RestartPolicy string            `json:"restart_policy"`
	NetworkMode   string            `json:"network_mode"`
	Ports         []string          `json:"ports"` // e.g. "8080:80/tcp" or "127.0.0.1:8080:80/tcp"
	Env           []string          `json:"env"`   // e.g. "TZ=Asia/Shanghai"
	Binds         []string          `json:"binds"` // e.g. "/host:/container:rw"
	Cmd           []string          `json:"cmd,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
	PullImage     bool              `json:"pull_image"`
	Start         *bool             `json:"start,omitempty"`
}

type DockerImageSummary struct {
	ID          string   `json:"id"`
	ShortID     string   `json:"short_id"`
	RepoTags    []string `json:"repo_tags"`
	Size        int64    `json:"size"`
	Created     int64    `json:"created"`
	Containers  int64    `json:"containers"`
	Dangling    bool     `json:"dangling"`
}

type DockerNetworkSummary struct {
	ID         string `json:"id"`
	ShortID    string `json:"short_id"`
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Scope      string `json:"scope"`
	Subnet     string `json:"subnet,omitempty"`
	Containers int    `json:"containers"`
	Internal   bool   `json:"internal"`
}

type DockerVolumeSummary struct {
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Mountpoint string `json:"mountpoint"`
	CreatedAt  string `json:"created_at,omitempty"`
}

type DockerContainerStat struct {
	ID         string  `json:"id"`
	CPUPercent float64 `json:"cpu_percent"`
	MemUsage   uint64  `json:"mem_usage"`
	MemLimit   uint64  `json:"mem_limit"`
	MemPercent float64 `json:"mem_percent"`
}

type DockerImageInspect struct {
	Image        string   `json:"image"`
	ExposedPorts []string `json:"exposed_ports"`
	Volumes      []string `json:"volumes"`
}

type dockerManager struct {
	mu                  sync.RWMutex
	configPath          string
	cfg                 DockerConfig
	mihomoProxyProvider func() (string, bool)

	installMu  sync.Mutex
	installJob DockerInstallStatus

	execMu       sync.Mutex
	execSessions map[string]*dockerExecSession
}

func (m *dockerManager) setMihomoProxyProvider(fn func() (string, bool)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mihomoProxyProvider = fn
}

func newDockerManager(paths StoragePaths) *dockerManager {
	cfgPath := ""
	if paths.Data != "" {
		cfgPath = filepath.Join(paths.Data, "docker_config.json")
	}
	m := &dockerManager{
		configPath:   cfgPath,
		execSessions: make(map[string]*dockerExecSession),
		cfg: DockerConfig{
			Endpoint:     defaultDockerEndpoint,
			ComposeRoots: []string{"/opt/stacks"},
			ReadOnly:     false,
		},
	}
	m.loadConfig()
	return m
}

func (m *dockerManager) loadConfig() {
	if m.configPath == "" {
		return
	}
	data, err := os.ReadFile(m.configPath)
	if err != nil {
		return
	}
	var cfg DockerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = normalizeDockerConfig(cfg)
}

func normalizeDockerNetworkProxy(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, " \t\r\n\"'`$;|&<>\\") {
		return "", errors.New("代理地址包含非法字符")
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", errors.New("网络代理地址格式无效，请填写如 http://127.0.0.1:7890 或 socks5://127.0.0.1:7890")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", errors.New("网络代理仅支持 http://、https://、socks5:// 或 socks5h:// 协议")
	}
	return strings.TrimRight(s, "/"), nil
}

func normalizeDockerNoProxy(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.NewReplacer("\r", "", "\n", ",", " ", "", "\"", "", "'", "", "`", "", "$", "", ";", "").Replace(s)
	parts := strings.Split(s, ",")
	seen := map[string]struct{}{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return strings.Join(out, ",")
}

func normalizeDockerPullProxy(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, " \t\r\n@#?") {
		return "", errors.New("镜像拉取代理地址包含非法字符")
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", errors.New("镜像拉取代理地址格式无效，请填写如 https://docker.1ms.run 或 docker.1ms.run")
		}
		s = u.Host + strings.TrimRight(u.Path, "/")
	} else {
		s = strings.TrimRight(strings.TrimLeft(s, "/"), "/")
	}
	host := s
	if idx := strings.Index(host, "/"); idx > 0 {
		host = host[:idx]
	}
	if host == "" || (!strings.Contains(host, ".") && !strings.Contains(host, ":") && host != "localhost") {
		return "", errors.New("镜像拉取代理地址格式无效，请填写域名或主机地址（如 docker.1ms.run）")
	}
	return s, nil
}

func normalizeDockerConfig(cfg DockerConfig) DockerConfig {
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if cfg.Endpoint == "" {
		cfg.Endpoint = defaultDockerEndpoint
	}
	if proxy, err := normalizeDockerPullProxy(cfg.PullProxy); err == nil {
		cfg.PullProxy = proxy
	} else {
		cfg.PullProxy = strings.TrimSpace(cfg.PullProxy)
	}
	if hp, err := normalizeDockerNetworkProxy(cfg.HTTPProxy); err == nil {
		cfg.HTTPProxy = hp
	} else {
		cfg.HTTPProxy = strings.TrimSpace(cfg.HTTPProxy)
	}
	if hsp, err := normalizeDockerNetworkProxy(cfg.HTTPSProxy); err == nil {
		cfg.HTTPSProxy = hsp
	} else {
		cfg.HTTPSProxy = strings.TrimSpace(cfg.HTTPSProxy)
	}
	cfg.NoProxy = normalizeDockerNoProxy(cfg.NoProxy)
	seen := map[string]struct{}{}
	roots := make([]string, 0, len(cfg.ComposeRoots))
	for _, r := range cfg.ComposeRoots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		cleaned := filepath.Clean(r)
		if !filepath.IsAbs(cleaned) {
			continue
		}
		if _, ok := seen[cleaned]; ok {
			continue
		}
		seen[cleaned] = struct{}{}
		roots = append(roots, cleaned)
	}
	if len(roots) == 0 {
		roots = []string{"/opt/stacks"}
	}
	cfg.ComposeRoots = roots
	return cfg
}

func (m *dockerManager) GetConfig() DockerConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := m.cfg
	cp.ComposeRoots = append([]string(nil), m.cfg.ComposeRoots...)
	return cp
}

func (m *dockerManager) SaveConfig(cfg DockerConfig) (DockerConfig, error) {
	proxy, err := normalizeDockerPullProxy(cfg.PullProxy)
	if err != nil {
		return DockerConfig{}, err
	}
	httpProxy, err := normalizeDockerNetworkProxy(cfg.HTTPProxy)
	if err != nil {
		return DockerConfig{}, fmt.Errorf("HTTP 代理无效：%w", err)
	}
	httpsProxy, err := normalizeDockerNetworkProxy(cfg.HTTPSProxy)
	if err != nil {
		return DockerConfig{}, fmt.Errorf("HTTPS 代理无效：%w", err)
	}
	cfg.PullProxy = proxy
	cfg.HTTPProxy = httpProxy
	cfg.HTTPSProxy = httpsProxy
	cfg.NoProxy = normalizeDockerNoProxy(cfg.NoProxy)
	cfg = normalizeDockerConfig(cfg)
	if !strings.HasPrefix(cfg.Endpoint, "unix://") && !strings.HasPrefix(cfg.Endpoint, "http://") && !strings.HasPrefix(cfg.Endpoint, "https://") {
		return DockerConfig{}, errors.New("Docker 接入地址必须以 unix://、http:// 或 https:// 开头")
	}
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
	if m.configPath != "" {
		if err := os.MkdirAll(filepath.Dir(m.configPath), 0o755); err != nil {
			return DockerConfig{}, err
		}
		raw, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return DockerConfig{}, err
		}
		if err := os.WriteFile(m.configPath, raw, 0o600); err != nil {
			return DockerConfig{}, err
		}
	}
	return cfg, nil
}

func (m *dockerManager) httpClient(endpoint string, timeout time.Duration) (*http.Client, string, error) {
	if endpoint == "" {
		endpoint = m.GetConfig().Endpoint
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if strings.HasPrefix(endpoint, "unix://") {
		sockPath := strings.TrimPrefix(endpoint, "unix://")
		if sockPath == "" {
			sockPath = "/var/run/docker.sock"
		}
		tr := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sockPath)
			},
		}
		return &http.Client{Transport: tr, Timeout: timeout}, "http://docker/" + dockerAPIVersion, nil
	}
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		base := strings.TrimRight(endpoint, "/")
		return &http.Client{Timeout: timeout}, base + "/" + dockerAPIVersion, nil
	}
	return nil, "", fmt.Errorf("不支持的 Docker 接入地址: %s", endpoint)
}

func (m *dockerManager) doJSON(ctx context.Context, method, path string, body any, out any) error {
	return m.doJSONWithEndpoint(ctx, "", method, path, body, out, 20*time.Second)
}

func (m *dockerManager) doJSONWithEndpoint(ctx context.Context, endpoint, method, path string, body any, out any, timeout time.Duration) error {
	client, base, err := m.httpClient(endpoint, timeout)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var derr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(respBytes, &derr) == nil && derr.Message != "" {
			return fmt.Errorf("Docker API (%d): %s", resp.StatusCode, derr.Message)
		}
		msg := strings.TrimSpace(string(respBytes))
		if msg == "" {
			msg = resp.Status
		}
		return fmt.Errorf("Docker API (%d): %s", resp.StatusCode, msg)
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

func detectInContainer() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	if raw, err := os.ReadFile("/proc/1/cgroup"); err == nil {
		s := string(raw)
		if strings.Contains(s, "docker") || strings.Contains(s, "containerd") || strings.Contains(s, "kubepods") {
			return true
		}
	}
	return false
}

func detectLinuxDistro() string {
	raw, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			val := strings.TrimPrefix(line, "PRETTY_NAME=")
			return strings.Trim(val, `"'`)
		}
	}
	return runtime.GOOS
}

func detectPackageManager() string {
	for _, pm := range []string{"apt-get", "dnf", "yum", "apk", "pacman"} {
		if _, err := exec.LookPath(pm); err == nil {
			return pm
		}
	}
	return ""
}

func detectHostInfo() DockerHostInfo {
	inContainer := detectInContainer()
	isLinux := runtime.GOOS == "linux" && !inContainer
	info := DockerHostInfo{
		OS:               runtime.GOOS,
		Arch:             runtime.GOARCH,
		Distro:           detectLinuxDistro(),
		InContainer:      inContainer,
		IsLinuxHost:      isLinux,
		ManualInstallCmd: "curl -fsSL https://get.docker.com | sh && sudo systemctl enable --now docker",
	}
	if _, err := exec.LookPath("systemctl"); err == nil {
		info.HasSystemd = true
	}
	info.PackageManager = detectPackageManager()
	if cmd := exec.Command("docker", "compose", "version"); cmd.Run() == nil {
		info.HasComposeCLI = true
	}
	if !isLinux {
		if inContainer {
			info.InstallReason = "当前 GateHome 运行在 Docker 容器内，请在宿主机安装 Docker 并挂载 /var/run/docker.sock"
		} else {
			info.InstallReason = fmt.Sprintf("一键安装仅支持 Linux 宿主机（当前系统：%s）", runtime.GOOS)
		}
		return info
	}
	if os.Geteuid() == 0 {
		info.CanInstallDocker = true
		return info
	}
	if exec.Command("sudo", "-n", "true").Run() == nil {
		info.CanInstallDocker = true
		return info
	}
	info.InstallReason = "当前进程非 root 且无免密 sudo 权限，请使用下方手动安装命令在 SSH 终端安装"
	return info
}

func (m *dockerManager) Status(ctx context.Context, overrideEndpoint string) DockerStatus {
	cfg := m.GetConfig()
	ep := cfg.Endpoint
	if strings.TrimSpace(overrideEndpoint) != "" {
		ep = strings.TrimSpace(overrideEndpoint)
	}
	host := detectHostInfo()
	mode := "other"
	if strings.HasPrefix(ep, "http://") || strings.HasPrefix(ep, "https://") {
		mode = "remote"
	} else if host.InContainer {
		mode = "docker-mount"
	} else if runtime.GOOS == "linux" {
		mode = "linux-host"
	}

	m.mu.RLock()
	mihomoProvider := m.mihomoProxyProvider
	m.mu.RUnlock()
	var mihomoURL string
	var mihomoRunning bool
	if mihomoProvider != nil {
		mihomoURL, mihomoRunning = mihomoProvider()
	}

	st := DockerStatus{
		Mode:                mode,
		Endpoint:            ep,
		ReadOnly:            cfg.ReadOnly,
		PullProxy:           cfg.PullProxy,
		MihomoProxyURL:      mihomoURL,
		MihomoRunning:       mihomoRunning,
		CanApplyDaemonProxy: host.IsLinuxHost && host.HasSystemd && host.CanInstallDocker,
		ComposeRoots:        cfg.ComposeRoots,
		Host:                host,
	}

	var ver struct {
		Version    string `json:"Version"`
		ApiVersion string `json:"ApiVersion"`
	}
	if err := m.doJSONWithEndpoint(ctx, ep, "GET", "/version", nil, &ver, 4*time.Second); err != nil {
		st.Error = err.Error()
		return st
	}
	st.Connected = true
	st.EngineVersion = ver.Version
	st.APIVersion = ver.ApiVersion

	var info struct {
		Containers        int    `json:"Containers"`
		ContainersRunning int    `json:"ContainersRunning"`
		ContainersStopped int    `json:"ContainersStopped"`
		Images            int    `json:"Images"`
		MemTotal          int64  `json:"MemTotal"`
		NCPU              int    `json:"NCPU"`
		HttpProxy         string `json:"HttpProxy"`
		HttpsProxy        string `json:"HttpsProxy"`
		NoProxy           string `json:"NoProxy"`
	}
	if err := m.doJSONWithEndpoint(ctx, ep, "GET", "/info", nil, &info, 4*time.Second); err == nil {
		st.ContainersTotal = info.Containers
		st.ContainersRun = info.ContainersRunning
		st.ContainersStop = info.ContainersStopped
		st.ImagesCount = info.Images
		st.MemTotal = info.MemTotal
		st.NCPU = info.NCPU
		st.DaemonHTTPProxy = strings.TrimSpace(info.HttpProxy)
		st.DaemonHTTPSProxy = strings.TrimSpace(info.HttpsProxy)
		st.DaemonNoProxy = strings.TrimSpace(info.NoProxy)
	}
	return st
}

func (m *dockerManager) ListContainers(ctx context.Context) ([]DockerContainerSummary, error) {
	var raw []struct {
		ID      string   `json:"Id"`
		Names   []string `json:"Names"`
		Image   string   `json:"Image"`
		State   string   `json:"State"`
		Status  string   `json:"Status"`
		Created int64    `json:"Created"`
		Ports   []struct {
			IP          string `json:"IP"`
			PrivatePort int    `json:"PrivatePort"`
			PublicPort  int    `json:"PublicPort"`
			Type        string `json:"Type"`
		} `json:"Ports"`
		Labels     map[string]string `json:"Labels"`
		HostConfig struct {
			NetworkMode string `json:"NetworkMode"`
		} `json:"HostConfig"`
	}
	if err := m.doJSON(ctx, "GET", "/containers/json?all=1", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]DockerContainerSummary, 0, len(raw))
	for _, c := range raw {
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		shortID := c.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		ports := make([]DockerPortMapping, 0, len(c.Ports))
		portStrs := make([]string, 0, len(c.Ports))
		seenPort := map[string]struct{}{}
		for _, p := range c.Ports {
			ports = append(ports, DockerPortMapping{
				IP:          p.IP,
				PrivatePort: p.PrivatePort,
				PublicPort:  p.PublicPort,
				Type:        p.Type,
			})
			var s string
			if p.PublicPort > 0 {
				s = fmt.Sprintf("%d:%d/%s", p.PublicPort, p.PrivatePort, p.Type)
			} else {
				s = fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
			}
			if _, ok := seenPort[s]; !ok {
				seenPort[s] = struct{}{}
				portStrs = append(portStrs, s)
			}
		}
		sort.Strings(portStrs)
		out = append(out, DockerContainerSummary{
			ID:             c.ID,
			ShortID:        shortID,
			Name:           name,
			Image:          c.Image,
			State:          c.State,
			Status:         c.Status,
			Created:        c.Created,
			Ports:          ports,
			PortStrings:    portStrs,
			NetworkMode:    c.HostConfig.NetworkMode,
			ComposeProject: c.Labels["com.docker.compose.project"],
			ComposeService: c.Labels["com.docker.compose.service"],
			ComposeFile:    c.Labels["com.docker.compose.project.config_files"],
			Labels:         c.Labels,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].State == "running") != (out[j].State == "running") {
			return out[i].State == "running"
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *dockerManager) InspectContainer(ctx context.Context, id string) (DockerContainerDetail, error) {
	var raw struct {
		ID    string `json:"Id"`
		Name  string `json:"Name"`
		State struct {
			Status string `json:"Status"`
		} `json:"State"`
		Config struct {
			Image  string            `json:"Image"`
			Env    []string          `json:"Env"`
			Cmd    []string          `json:"Cmd"`
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		HostConfig struct {
			Binds         []string `json:"Binds"`
			NetworkMode   string   `json:"NetworkMode"`
			RestartPolicy struct {
				Name string `json:"Name"`
			} `json:"RestartPolicy"`
			PortBindings map[string][]struct {
				HostIP   string `json:"HostIp"`
				HostPort string `json:"HostPort"`
			} `json:"PortBindings"`
		} `json:"HostConfig"`
	}
	if err := m.doJSON(ctx, "GET", "/containers/"+url.PathEscape(id)+"/json", nil, &raw); err != nil {
		return DockerContainerDetail{}, err
	}
	ports := make([]string, 0)
	for containerPort, bindings := range raw.HostConfig.PortBindings {
		if len(bindings) == 0 {
			ports = append(ports, containerPort)
			continue
		}
		for _, b := range bindings {
			if b.HostIP != "" && b.HostIP != "0.0.0.0" {
				ports = append(ports, fmt.Sprintf("%s:%s:%s", b.HostIP, b.HostPort, containerPort))
			} else if b.HostPort != "" {
				ports = append(ports, fmt.Sprintf("%s:%s", b.HostPort, containerPort))
			} else {
				ports = append(ports, containerPort)
			}
		}
	}
	sort.Strings(ports)
	rp := raw.HostConfig.RestartPolicy.Name
	if rp == "" {
		rp = "no"
	}
	return DockerContainerDetail{
		ID:            raw.ID,
		Name:          strings.TrimPrefix(raw.Name, "/"),
		Image:         raw.Config.Image,
		State:         raw.State.Status,
		Status:        raw.State.Status,
		RestartPolicy: rp,
		NetworkMode:   raw.HostConfig.NetworkMode,
		Env:           raw.Config.Env,
		Ports:         ports,
		Binds:         raw.HostConfig.Binds,
		Cmd:           raw.Config.Cmd,
		Labels:        raw.Config.Labels,
	}, nil
}

func (m *dockerManager) ContainerAction(ctx context.Context, id, action string) error {
	if m.GetConfig().ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止执行修改操作")
	}
	escaped := url.PathEscape(id)
	switch action {
	case "start", "stop", "restart":
		return m.doJSON(ctx, "POST", "/containers/"+escaped+"/"+action, nil, nil)
	case "remove":
		return m.doJSON(ctx, "DELETE", "/containers/"+escaped+"?force=1", nil, nil)
	default:
		return fmt.Errorf("不支持的容器操作: %s", action)
	}
}

func (m *dockerManager) ContainerLogs(ctx context.Context, id string, tail int) (string, error) {
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	client, base, err := m.httpClient("", 15*time.Second)
	if err != nil {
		return "", err
	}
	reqURL := fmt.Sprintf("%s/containers/%s/logs?stdout=1&stderr=1&timestamps=1&tail=%d", base, url.PathEscape(id), tail)
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("读取日志失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return demuxDockerStream(raw), nil
}

// demuxDockerStream strips Docker's 8-byte multiplexed frame headers when present.
func demuxDockerStream(raw []byte) string {
	if len(raw) < 8 {
		return string(raw)
	}
	// Check if first frame looks like Docker stream header: stream type 1 (stdout) or 2 (stderr), bytes 1..3 == 0.
	if (raw[0] != 1 && raw[0] != 2 && raw[0] != 0) || raw[1] != 0 || raw[2] != 0 || raw[3] != 0 {
		return string(raw)
	}
	var out bytes.Buffer
	pos := 0
	for pos+8 <= len(raw) {
		if (raw[pos] > 2) || raw[pos+1] != 0 || raw[pos+2] != 0 || raw[pos+3] != 0 {
			return string(raw)
		}
		size := int(binary.BigEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if size < 0 || pos+size > len(raw) {
			return string(raw)
		}
		out.Write(raw[pos : pos+size])
		pos += size
	}
	return out.String()
}

// splitImageRef separates an image reference into (fromImage, tag).
// If no explicit tag or digest is provided, defaults tag to "latest" so
// Docker Engine pulls only the latest tag instead of all repository tags.
func splitImageRef(image string) (fromImage, tag string) {
	image = strings.TrimSpace(image)
	if image == "" {
		return "", ""
	}
	if strings.Contains(image, "@") {
		return image, ""
	}
	lastSlash := strings.LastIndex(image, "/")
	lastColon := strings.LastIndex(image, ":")
	if lastColon > lastSlash {
		return image[:lastColon], image[lastColon+1:]
	}
	return image, "latest"
}

type DockerPullLayerProgress struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Current int64  `json:"current,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Percent int    `json:"percent"`
}

type DockerPullProgress struct {
	Image           string                    `json:"image"`
	UsedProxy       string                    `json:"used_proxy,omitempty"`
	Phase           string                    `json:"phase"`
	Message         string                    `json:"message"`
	Percent         int                       `json:"percent"`
	DownloadedBytes int64                     `json:"downloaded_bytes"`
	TotalBytes      int64                     `json:"total_bytes"`
	LayersDone      int                       `json:"layers_done"`
	LayersTotal     int                       `json:"layers_total"`
	Layers          []DockerPullLayerProgress `json:"layers,omitempty"`
	Done            bool                      `json:"done,omitempty"`
}

// applyPullProxy rewrites Docker Hub image references to go through the configured pull proxy.
// Non-Docker-Hub registries (e.g. ghcr.io, quay.io, localhost:5000) are left untouched.
func applyPullProxy(fromImage, pullProxy string) (proxiedFrom, usedProxy string) {
	fromImage = strings.TrimSpace(fromImage)
	pullProxy = strings.TrimSpace(pullProxy)
	if fromImage == "" || pullProxy == "" {
		return fromImage, ""
	}
	if strings.HasPrefix(fromImage, pullProxy+"/") {
		return fromImage, pullProxy
	}
	slashIdx := strings.Index(fromImage, "/")
	if slashIdx < 0 {
		// Official Docker Hub image without namespace, e.g. "nginx"
		return pullProxy + "/library/" + fromImage, pullProxy
	}
	firstSeg := fromImage[:slashIdx]
	rest := fromImage[slashIdx+1:]
	switch firstSeg {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		if !strings.Contains(rest, "/") {
			return pullProxy + "/library/" + rest, pullProxy
		}
		return pullProxy + "/" + rest, pullProxy
	}
	if strings.Contains(firstSeg, ".") || strings.Contains(firstSeg, ":") || firstSeg == "localhost" {
		// Explicit third-party or private registry; do not rewrite.
		return fromImage, ""
	}
	// Docker Hub namespaced image, e.g. "gitea/gitea"
	return pullProxy + "/" + fromImage, pullProxy
}

type pullLayerState struct {
	id         string
	status     string
	dlCurrent  int64
	dlTotal    int64
	exCurrent  int64
	exTotal    int64
	completed  bool
	alreadyHad bool
	order      int
}

type dockerPullTracker struct {
	image      string
	usedProxy  string
	layers     map[string]*pullLayerState
	nextOrder  int
	lastStatus string
}

func newDockerPullTracker(image, usedProxy string) *dockerPullTracker {
	return &dockerPullTracker{
		image:     image,
		usedProxy: usedProxy,
		layers:    make(map[string]*pullLayerState),
	}
}

func (t *dockerPullTracker) update(id, status string, current, total int64) (statusChanged bool) {
	status = strings.TrimSpace(status)
	id = strings.TrimSpace(id)
	if status != "" {
		t.lastStatus = status
	}
	if id == "" || strings.HasPrefix(status, "Pulling from ") {
		return status != ""
	}
	layer, ok := t.layers[id]
	if !ok {
		layer = &pullLayerState{id: id, order: t.nextOrder}
		t.nextOrder++
		t.layers[id] = layer
		statusChanged = true
	}
	if layer.status != status {
		layer.status = status
		statusChanged = true
	}
	switch status {
	case "Downloading":
		if total > 0 {
			layer.dlTotal = total
		}
		if current >= 0 {
			layer.dlCurrent = current
			if layer.dlTotal > 0 && layer.dlCurrent > layer.dlTotal {
				layer.dlCurrent = layer.dlTotal
			}
		}
	case "Verifying Checksum", "Download complete":
		if layer.dlTotal > 0 {
			layer.dlCurrent = layer.dlTotal
		}
	case "Extracting":
		if layer.dlTotal > 0 {
			layer.dlCurrent = layer.dlTotal
		}
		if total > 0 {
			layer.exTotal = total
		}
		if current >= 0 {
			layer.exCurrent = current
			if layer.exTotal > 0 && layer.exCurrent > layer.exTotal {
				layer.exCurrent = layer.exTotal
			}
		}
	case "Pull complete":
		layer.completed = true
		if layer.dlTotal > 0 {
			layer.dlCurrent = layer.dlTotal
		}
		if layer.exTotal > 0 {
			layer.exCurrent = layer.exTotal
		}
	case "Already exists":
		layer.completed = true
		layer.alreadyHad = true
	}
	return statusChanged
}

func (t *dockerPullTracker) snapshot() DockerPullProgress {
	var dlCurrent, dlTotal, exCurrent, exTotal int64
	layersTotal := len(t.layers)
	layersDone := 0
	downloadingCount := 0
	extractingCount := 0

	ordered := make([]*pullLayerState, 0, len(t.layers))
	for _, l := range t.layers {
		ordered = append(ordered, l)
		if l.completed {
			layersDone++
		}
		if l.status == "Downloading" {
			downloadingCount++
		} else if l.status == "Extracting" {
			extractingCount++
		}
		dlCurrent += l.dlCurrent
		dlTotal += l.dlTotal
		if l.exTotal > 0 {
			exCurrent += l.exCurrent
			exTotal += l.exTotal
		} else if l.completed && l.dlTotal > 0 {
			exCurrent += l.dlTotal
			exTotal += l.dlTotal
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].order < ordered[j].order })

	percent := 0
	if layersTotal > 0 && layersDone == layersTotal {
		percent = 99
	} else if dlTotal > 0 {
		dlRatio := float64(dlCurrent) / float64(dlTotal)
		if dlRatio > 1 {
			dlRatio = 1
		}
		exRatio := 0.0
		if exTotal > 0 {
			exRatio = float64(exCurrent) / float64(exTotal)
			if exRatio > 1 {
				exRatio = 1
			}
		}
		// Weight: 75% download, 25% extract, capped at 99 until engine finishes.
		p := int(dlRatio*75.0 + exRatio*24.0)
		if p > 99 {
			p = 99
		}
		if p < 1 && dlCurrent > 0 {
			p = 1
		}
		percent = p
	} else if layersTotal > 0 {
		percent = int(float64(layersDone) / float64(layersTotal) * 95.0)
	}

	phase := "pulling"
	msg := t.lastStatus
	switch {
	case downloadingCount > 0:
		phase = "downloading"
		msg = fmt.Sprintf("正在下载镜像层 (%d/%d 层已完成)", layersDone, layersTotal)
	case extractingCount > 0:
		phase = "extracting"
		msg = fmt.Sprintf("正在解压镜像层 (%d/%d 层已完成)", layersDone, layersTotal)
	case layersTotal > 0 && layersDone == layersTotal:
		phase = "verifying"
		msg = "镜像层已就绪，正在校验与完成…"
	case layersTotal > 0:
		msg = fmt.Sprintf("正在准备镜像层 (%d/%d)", layersDone, layersTotal)
	case msg == "":
		phase = "resolving"
		msg = "正在连接镜像仓库并解析清单…"
	}

	layerItems := make([]DockerPullLayerProgress, 0, len(ordered))
	for _, l := range ordered {
		lp := DockerPullLayerProgress{
			ID:     l.id,
			Status: translatePullLayerStatus(l.status),
		}
		switch l.status {
		case "Downloading":
			lp.Current = l.dlCurrent
			lp.Total = l.dlTotal
			if l.dlTotal > 0 {
				lp.Percent = int(float64(l.dlCurrent) / float64(l.dlTotal) * 100.0)
			}
		case "Extracting":
			lp.Current = l.exCurrent
			lp.Total = l.exTotal
			if l.exTotal > 0 {
				lp.Percent = int(float64(l.exCurrent) / float64(l.exTotal) * 100.0)
			}
		case "Pull complete", "Already exists":
			lp.Percent = 100
		case "Verifying Checksum", "Download complete":
			lp.Current = l.dlTotal
			lp.Total = l.dlTotal
			lp.Percent = 100
		}
		layerItems = append(layerItems, lp)
	}

	return DockerPullProgress{
		Image:           t.image,
		UsedProxy:       t.usedProxy,
		Phase:           phase,
		Message:         msg,
		Percent:         percent,
		DownloadedBytes: dlCurrent,
		TotalBytes:      dlTotal,
		LayersDone:      layersDone,
		LayersTotal:     layersTotal,
		Layers:          layerItems,
	}
}

func translatePullLayerStatus(status string) string {
	switch status {
	case "Pulling fs layer":
		return "准备中"
	case "Waiting":
		return "等待中"
	case "Downloading":
		return "下载中"
	case "Verifying Checksum":
		return "校验中"
	case "Download complete":
		return "已下载"
	case "Extracting":
		return "解压中"
	case "Pull complete":
		return "已完成"
	case "Already exists":
		return "已存在"
	default:
		return status
	}
}

func (m *dockerManager) PullImage(ctx context.Context, image string) error {
	return m.PullImageWithProgress(ctx, image, nil)
}

func (m *dockerManager) PullImageWithProgress(ctx context.Context, image string, onProgress func(DockerPullProgress)) error {
	cfg := m.GetConfig()
	if cfg.ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止拉取镜像")
	}
	origFrom, origTag := splitImageRef(image)
	if origFrom == "" {
		return errors.New("镜像名称不能为空")
	}
	displayImage := origFrom
	if origTag != "" {
		displayImage = origFrom + ":" + origTag
	}
	pullFrom, usedProxy := applyPullProxy(origFrom, cfg.PullProxy)
	displayProxy := usedProxy
	if displayProxy == "" {
		// Check if Docker daemon has an active HTTP/HTTPS proxy (e.g., Mihomo).
		var info struct {
			HttpProxy  string `json:"HttpProxy"`
			HttpsProxy string `json:"HttpsProxy"`
		}
		if err := m.doJSONWithEndpoint(ctx, "", "GET", "/info", nil, &info, 2*time.Second); err == nil {
			if p := strings.TrimSpace(info.HttpsProxy); p != "" {
				displayProxy = p
			} else if p := strings.TrimSpace(info.HttpProxy); p != "" {
				displayProxy = p
			}
		}
	}

	emit := func(p DockerPullProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	initMsg := "正在连接镜像仓库并解析清单…"
	if displayProxy != "" {
		initMsg = fmt.Sprintf("正在经由代理 %s 解析镜像清单…", displayProxy)
	}
	emit(DockerPullProgress{
		Image:     displayImage,
		UsedProxy: displayProxy,
		Phase:     "resolving",
		Message:   initMsg,
		Percent:   0,
	})

	client, base, err := m.httpClient("", 10*time.Minute)
	if err != nil {
		return err
	}
	q := url.Values{}
	q.Set("fromImage", pullFrom)
	if origTag != "" {
		q.Set("tag", origTag)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/images/create?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("连接 Docker 引擎拉取镜像失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var derr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(b, &derr) == nil && derr.Message != "" {
			return fmt.Errorf("拉取镜像失败 (%d): %s", resp.StatusCode, derr.Message)
		}
		return fmt.Errorf("拉取镜像失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	tracker := newDockerPullTracker(displayImage, displayProxy)
	lastEmit := time.Time{}

	// Drain streaming JSON progress until EOF; emit progress & check for error event.
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var evt struct {
			ID             string `json:"id"`
			Status         string `json:"status"`
			ProgressDetail struct {
				Current int64 `json:"current"`
				Total   int64 `json:"total"`
			} `json:"progressDetail"`
			Error       string `json:"error"`
			ErrorDetail struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if json.Unmarshal(sc.Bytes(), &evt) == nil {
			if evt.Error != "" {
				return errors.New(evt.Error)
			}
			if evt.ErrorDetail.Message != "" {
				return errors.New(evt.ErrorDetail.Message)
			}
			changed := tracker.update(evt.ID, evt.Status, evt.ProgressDetail.Current, evt.ProgressDetail.Total)
			if onProgress != nil && (changed || time.Since(lastEmit) >= 120*time.Millisecond) {
				emit(tracker.snapshot())
				lastEmit = time.Now()
			}
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("拉取镜像流中断: %w", err)
	}

	// When pulled via proxy mirror, tag back to the original image reference and remove the mirror alias.
	if usedProxy != "" && pullFrom != origFrom && !strings.Contains(origFrom, "@") {
		proxiedRef := pullFrom
		if origTag != "" {
			proxiedRef = pullFrom + ":" + origTag
		}
		snap := tracker.snapshot()
		snap.Phase = "tagging"
		snap.Message = "正在标记为原始镜像名称…"
		snap.Percent = 99
		emit(snap)

		tagQ := url.Values{}
		tagQ.Set("repo", origFrom)
		if origTag != "" {
			tagQ.Set("tag", origTag)
		}
		if err := m.doJSON(ctx, "POST", "/images/"+url.PathEscape(proxiedRef)+"/tag?"+tagQ.Encode(), nil, nil); err != nil {
			return fmt.Errorf("镜像已通过代理拉取，但打标回原镜像名失败: %w", err)
		}
		// Remove extra proxy repo tag without pruning layers (best effort).
		_ = m.doJSON(ctx, "DELETE", "/images/"+url.PathEscape(proxiedRef)+"?noprune=1", nil, nil)
	}

	finalSnap := tracker.snapshot()
	finalSnap.Phase = "done"
	finalSnap.Message = "镜像拉取完成"
	finalSnap.Percent = 100
	finalSnap.Done = true
	emit(finalSnap)
	return nil
}

func parsePortSpec(spec string) (containerPort string, hostIP string, hostPort string, ok bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", "", "", false
	}
	proto := "tcp"
	if idx := strings.LastIndex(spec, "/"); idx > 0 {
		proto = strings.ToLower(strings.TrimSpace(spec[idx+1:]))
		spec = spec[:idx]
	}
	parts := strings.Split(spec, ":")
	switch len(parts) {
	case 1:
		p := strings.TrimSpace(parts[0])
		if _, err := strconv.Atoi(p); err != nil {
			return "", "", "", false
		}
		return p + "/" + proto, "", "", true
	case 2:
		hp, cp := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		if _, err := strconv.Atoi(cp); err != nil {
			return "", "", "", false
		}
		return cp + "/" + proto, "", hp, true
	case 3:
		ip, hp, cp := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		if _, err := strconv.Atoi(cp); err != nil {
			return "", "", "", false
		}
		return cp + "/" + proto, ip, hp, true
	default:
		return "", "", "", false
	}
}

func buildDockerCreatePayload(req DockerContainerCreateReq) map[string]any {
	exposed := map[string]struct{}{}
	portBindings := map[string][]map[string]string{}
	for _, spec := range req.Ports {
		cp, hip, hp, ok := parsePortSpec(spec)
		if !ok {
			continue
		}
		exposed[cp] = struct{}{}
		if hp != "" {
			binding := map[string]string{"HostPort": hp}
			if hip != "" {
				binding["HostIp"] = hip
			}
			portBindings[cp] = append(portBindings[cp], binding)
		}
	}
	binds := make([]string, 0, len(req.Binds))
	for _, b := range req.Binds {
		b = strings.TrimSpace(b)
		if b != "" {
			binds = append(binds, b)
		}
	}
	envs := make([]string, 0, len(req.Env))
	for _, e := range req.Env {
		e = strings.TrimSpace(e)
		if e != "" {
			envs = append(envs, e)
		}
	}
	rp := strings.TrimSpace(req.RestartPolicy)
	if rp == "" {
		rp = "unless-stopped"
	}
	netMode := strings.TrimSpace(req.NetworkMode)
	if netMode == "" {
		netMode = "bridge"
	}
	hostCfg := map[string]any{
		"Binds":        binds,
		"PortBindings": portBindings,
		"NetworkMode":  netMode,
		"RestartPolicy": map[string]any{
			"Name": rp,
		},
	}
	payload := map[string]any{
		"Image":        strings.TrimSpace(req.Image),
		"Env":          envs,
		"ExposedPorts": exposed,
		"HostConfig":   hostCfg,
	}
	if len(req.Cmd) > 0 {
		payload["Cmd"] = req.Cmd
	}
	if len(req.Labels) > 0 {
		payload["Labels"] = req.Labels
	}
	return payload
}

func (m *dockerManager) CreateContainer(ctx context.Context, req DockerContainerCreateReq) (string, error) {
	if m.GetConfig().ReadOnly {
		return "", errors.New("当前 Docker 管理处于只读模式，禁止创建容器")
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Image = strings.TrimSpace(req.Image)
	if req.Image == "" {
		return "", errors.New("请填写镜像名称")
	}
	if req.PullImage {
		if err := m.PullImage(ctx, req.Image); err != nil {
			return "", err
		}
	}
	payload := buildDockerCreatePayload(req)
	path := "/containers/create"
	if req.Name != "" {
		path += "?name=" + url.QueryEscape(req.Name)
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := m.doJSON(ctx, "POST", path, payload, &created); err != nil {
		if !req.PullImage && strings.Contains(strings.ToLower(err.Error()), "no such image") {
			return "", fmt.Errorf("镜像「%s」尚未下载到本地，请先拉取镜像后再新建容器", req.Image)
		}
		return "", err
	}
	shouldStart := true
	if req.Start != nil {
		shouldStart = *req.Start
	}
	if shouldStart {
		if err := m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(created.ID)+"/start", nil, nil); err != nil {
			return created.ID, fmt.Errorf("容器已创建但启动失败: %w", err)
		}
	}
	return created.ID, nil
}

func (m *dockerManager) RecreateContainer(ctx context.Context, id string, req DockerContainerCreateReq) (string, error) {
	if m.GetConfig().ReadOnly {
		return "", errors.New("当前 Docker 管理处于只读模式，禁止重建容器")
	}
	old, err := m.InspectContainer(ctx, id)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = old.Name
	}
	if strings.TrimSpace(req.Image) == "" {
		req.Image = old.Image
	}
	if len(req.Labels) == 0 && len(old.Labels) > 0 {
		req.Labels = old.Labels
	}
	if req.PullImage {
		if err := m.PullImage(ctx, req.Image); err != nil {
			return "", err
		}
	}
	wasRunning := old.State == "running"
	backupName := fmt.Sprintf("%s-ghbak-%d", old.Name, time.Now().Unix())
	if wasRunning {
		_ = m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/stop?t=10", nil, nil)
	}
	if err := m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/rename?name="+url.QueryEscape(backupName), nil, nil); err != nil {
		if wasRunning {
			_ = m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/start", nil, nil)
		}
		return "", fmt.Errorf("重命名旧容器失败: %w", err)
	}

	req.PullImage = false
	startFlag := wasRunning
	if req.Start != nil {
		startFlag = *req.Start
	}
	req.Start = &startFlag
	newID, err := m.CreateContainer(ctx, req)
	if err != nil {
		// Rollback old container on failure
		if newID != "" {
			_ = m.doJSON(ctx, "DELETE", "/containers/"+url.PathEscape(newID)+"?force=1", nil, nil)
		}
		_ = m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/rename?name="+url.QueryEscape(old.Name), nil, nil)
		if wasRunning {
			_ = m.doJSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/start", nil, nil)
		}
		return "", fmt.Errorf("重建失败，已自动回滚原容器: %w", err)
	}
	_ = m.doJSON(ctx, "DELETE", "/containers/"+url.PathEscape(id)+"?force=1", nil, nil)
	return newID, nil
}

func (m *dockerManager) ListImages(ctx context.Context) ([]DockerImageSummary, error) {
	var raw []struct {
		ID         string   `json:"Id"`
		RepoTags   []string `json:"RepoTags"`
		Size       int64    `json:"Size"`
		Created    int64    `json:"Created"`
		Containers int64    `json:"Containers"`
	}
	if err := m.doJSON(ctx, "GET", "/images/json", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]DockerImageSummary, 0, len(raw))
	for _, img := range raw {
		shortID := strings.TrimPrefix(img.ID, "sha256:")
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		tags := img.RepoTags
		dangling := len(tags) == 0 || (len(tags) == 1 && tags[0] == "<none>:<none>")
		if len(tags) == 0 {
			tags = []string{"<none>:<none>"}
		}
		out = append(out, DockerImageSummary{
			ID:         img.ID,
			ShortID:    shortID,
			RepoTags:   tags,
			Size:       img.Size,
			Created:    img.Created,
			Containers: img.Containers,
			Dangling:   dangling,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out, nil
}

func (m *dockerManager) InspectImage(ctx context.Context, image string) (DockerImageInspect, error) {
	image = strings.TrimSpace(image)
	if image == "" {
		return DockerImageInspect{}, errors.New("镜像名称不能为空")
	}
	var raw struct {
		Config struct {
			ExposedPorts map[string]any `json:"ExposedPorts"`
			Volumes      map[string]any `json:"Volumes"`
		} `json:"Config"`
	}
	if err := m.doJSON(ctx, "GET", "/images/"+url.PathEscape(image)+"/json", nil, &raw); err != nil {
		return DockerImageInspect{}, err
	}
	ports := make([]string, 0, len(raw.Config.ExposedPorts))
	for p := range raw.Config.ExposedPorts {
		p = strings.TrimSpace(p)
		if p != "" {
			ports = append(ports, p)
		}
	}
	sort.Strings(ports)
	vols := make([]string, 0, len(raw.Config.Volumes))
	for v := range raw.Config.Volumes {
		v = strings.TrimSpace(v)
		if v != "" {
			vols = append(vols, v)
		}
	}
	sort.Strings(vols)
	return DockerImageInspect{
		Image:        image,
		ExposedPorts: ports,
		Volumes:      vols,
	}, nil
}

func (m *dockerManager) InspectImageExposedPorts(ctx context.Context, image string) ([]string, error) {
	info, err := m.InspectImage(ctx, image)
	if err != nil {
		return nil, err
	}
	return info.ExposedPorts, nil
}

func (m *dockerManager) ContainersStats(ctx context.Context) (map[string]DockerContainerStat, error) {
	list, err := m.ListContainers(ctx)
	if err != nil {
		return nil, err
	}
	running := make([]DockerContainerSummary, 0, len(list))
	for _, c := range list {
		if c.State == "running" {
			running = append(running, c)
		}
	}
	res := make(map[string]DockerContainerStat, len(running))
	if len(running) == 0 {
		return res, nil
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)

	for _, c := range running {
		c := c
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()

			statCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			stat, err := m.containerStatOnce(statCtx, c.ID)
			if err != nil {
				return
			}
			mu.Lock()
			res[c.ID] = stat
			mu.Unlock()
		}()
	}
	wg.Wait()
	return res, nil
}

func (m *dockerManager) containerStatOnce(ctx context.Context, id string) (DockerContainerStat, error) {
	var raw struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage  uint64   `json:"total_usage"`
				PercpuUsage []uint64 `json:"percpu_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
			OnlineCPUs     uint32 `json:"online_cpus"`
		} `json:"cpu_stats"`
		PreCPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
		} `json:"precpu_stats"`
		MemoryStats struct {
			Usage uint64            `json:"usage"`
			Limit uint64            `json:"limit"`
			Stats map[string]uint64 `json:"stats"`
		} `json:"memory_stats"`
	}
	if err := m.doJSONWithEndpoint(ctx, "", "GET", "/containers/"+url.PathEscape(id)+"/stats?stream=0", nil, &raw, 4*time.Second); err != nil {
		return DockerContainerStat{}, err
	}

	cpuPct := 0.0
	if raw.CPUStats.CPUUsage.TotalUsage >= raw.PreCPUStats.CPUUsage.TotalUsage &&
		raw.CPUStats.SystemCPUUsage > raw.PreCPUStats.SystemCPUUsage {
		cpuDelta := float64(raw.CPUStats.CPUUsage.TotalUsage - raw.PreCPUStats.CPUUsage.TotalUsage)
		sysDelta := float64(raw.CPUStats.SystemCPUUsage - raw.PreCPUStats.SystemCPUUsage)
		cpus := float64(raw.CPUStats.OnlineCPUs)
		if cpus == 0 {
			cpus = float64(len(raw.CPUStats.CPUUsage.PercpuUsage))
		}
		if cpus == 0 {
			cpus = 1
		}
		cpuPct = (cpuDelta / sysDelta) * cpus * 100.0
		if cpuPct < 0 {
			cpuPct = 0
		}
	}

	memUsage := raw.MemoryStats.Usage
	if cache := raw.MemoryStats.Stats["inactive_file"]; cache > 0 && memUsage > cache {
		memUsage -= cache
	} else if cache := raw.MemoryStats.Stats["cache"]; cache > 0 && memUsage > cache {
		memUsage -= cache
	}
	memLimit := raw.MemoryStats.Limit
	memPct := 0.0
	if memLimit > 0 {
		memPct = float64(memUsage) / float64(memLimit) * 100.0
	}

	return DockerContainerStat{
		ID:         id,
		CPUPercent: cpuPct,
		MemUsage:   memUsage,
		MemLimit:   memLimit,
		MemPercent: memPct,
	}, nil
}

func (m *dockerManager) UpgradeContainerWithProgress(ctx context.Context, id string, onProgress func(DockerPullProgress)) (string, error) {
	if m.GetConfig().ReadOnly {
		return "", errors.New("当前 Docker 管理处于只读模式，禁止更新容器")
	}
	old, err := m.InspectContainer(ctx, id)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(old.Image) == "" {
		return "", errors.New("无法识别容器镜像名称")
	}
	if err := m.PullImageWithProgress(ctx, old.Image, func(p DockerPullProgress) {
		if onProgress != nil {
			// Cap pull phase at 90% so recreate step gets 90% -> 100%
			if p.Done {
				p.Done = false
				p.Percent = 90
				p.Phase = "recreating"
				p.Message = fmt.Sprintf("镜像已拉取完成，正在平滑重建容器 %s…", old.Name)
			} else if p.Percent > 90 {
				p.Percent = 90
			}
			onProgress(p)
		}
	}); err != nil {
		return "", err
	}

	newID, err := m.RecreateContainer(ctx, id, DockerContainerCreateReq{
		Name:          old.Name,
		Image:         old.Image,
		RestartPolicy: old.RestartPolicy,
		NetworkMode:   old.NetworkMode,
		Ports:         old.Ports,
		Env:           old.Env,
		Binds:         old.Binds,
		Cmd:           old.Cmd,
		Labels:        old.Labels,
		PullImage:     false,
	})
	if err != nil {
		return "", err
	}
	if onProgress != nil {
		onProgress(DockerPullProgress{
			Image:   old.Image,
			Phase:   "done",
			Message: fmt.Sprintf("容器 %s 已升级并重建完成", old.Name),
			Percent: 100,
			Done:    true,
		})
	}
	return newID, nil
}

func (m *dockerManager) RemoveImage(ctx context.Context, id string) error {
	if m.GetConfig().ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止删除镜像")
	}
	return m.doJSON(ctx, "DELETE", "/images/"+url.PathEscape(id)+"?force=0", nil, nil)
}

func (m *dockerManager) PruneImages(ctx context.Context) (int64, int, error) {
	if m.GetConfig().ReadOnly {
		return 0, 0, errors.New("当前 Docker 管理处于只读模式，禁止清理镜像")
	}
	var res struct {
		ImagesDeleted  []any `json:"ImagesDeleted"`
		SpaceReclaimed int64 `json:"SpaceReclaimed"`
	}
	if err := m.doJSON(ctx, "POST", "/images/prune", nil, &res); err != nil {
		return 0, 0, err
	}
	return res.SpaceReclaimed, len(res.ImagesDeleted), nil
}

func (m *dockerManager) ListNetworks(ctx context.Context) ([]DockerNetworkSummary, error) {
	var raw []struct {
		ID         string         `json:"Id"`
		Name       string         `json:"Name"`
		Driver     string         `json:"Driver"`
		Scope      string         `json:"Scope"`
		Internal   bool           `json:"Internal"`
		Containers map[string]any `json:"Containers"`
		IPAM       struct {
			Config []struct {
				Subnet string `json:"Subnet"`
			} `json:"Config"`
		} `json:"IPAM"`
	}
	if err := m.doJSON(ctx, "GET", "/networks", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]DockerNetworkSummary, 0, len(raw))
	for _, n := range raw {
		shortID := n.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		subnet := ""
		if len(n.IPAM.Config) > 0 {
			subnet = n.IPAM.Config[0].Subnet
		}
		out = append(out, DockerNetworkSummary{
			ID:         n.ID,
			ShortID:    shortID,
			Name:       n.Name,
			Driver:     n.Driver,
			Scope:      n.Scope,
			Subnet:     subnet,
			Containers: len(n.Containers),
			Internal:   n.Internal,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *dockerManager) CreateNetwork(ctx context.Context, name, driver string) error {
	if m.GetConfig().ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止创建网络")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("网络名称不能为空")
	}
	if strings.TrimSpace(driver) == "" {
		driver = "bridge"
	}
	return m.doJSON(ctx, "POST", "/networks/create", map[string]any{
		"Name":   name,
		"Driver": driver,
	}, nil)
}

func (m *dockerManager) RemoveNetwork(ctx context.Context, id string) error {
	if m.GetConfig().ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止删除网络")
	}
	return m.doJSON(ctx, "DELETE", "/networks/"+url.PathEscape(id), nil, nil)
}

func (m *dockerManager) ListVolumes(ctx context.Context) ([]DockerVolumeSummary, error) {
	var raw struct {
		Volumes []struct {
			Name       string `json:"Name"`
			Driver     string `json:"Driver"`
			Mountpoint string `json:"Mountpoint"`
			CreatedAt  string `json:"CreatedAt"`
		} `json:"Volumes"`
	}
	if err := m.doJSON(ctx, "GET", "/volumes", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]DockerVolumeSummary, 0, len(raw.Volumes))
	for _, v := range raw.Volumes {
		out = append(out, DockerVolumeSummary{
			Name:       v.Name,
			Driver:     v.Driver,
			Mountpoint: v.Mountpoint,
			CreatedAt:  v.CreatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *dockerManager) RemoveVolume(ctx context.Context, name string) error {
	if m.GetConfig().ReadOnly {
		return errors.New("当前 Docker 管理处于只读模式，禁止删除数据卷")
	}
	return m.doJSON(ctx, "DELETE", "/volumes/"+url.PathEscape(name), nil, nil)
}

func buildDockerDaemonProxyDropIn(httpProxy, httpsProxy, noProxy string) string {
	var b strings.Builder
	b.WriteString("[Service]\n")
	if httpProxy != "" {
		fmt.Fprintf(&b, "Environment=\"HTTP_PROXY=%s\"\n", httpProxy)
	}
	if httpsProxy != "" {
		fmt.Fprintf(&b, "Environment=\"HTTPS_PROXY=%s\"\n", httpsProxy)
	}
	if noProxy != "" {
		fmt.Fprintf(&b, "Environment=\"NO_PROXY=%s\"\n", noProxy)
	}
	return b.String()
}

func buildDockerProxyManualCmd(httpProxy, httpsProxy, noProxy string) string {
	if httpProxy == "" && httpsProxy == "" {
		return fmt.Sprintf("sudo rm -f %s && sudo systemctl daemon-reload && sudo systemctl restart docker", dockerProxyDropInPath)
	}
	content := buildDockerDaemonProxyDropIn(httpProxy, httpsProxy, noProxy)
	return fmt.Sprintf("sudo mkdir -p /etc/systemd/system/docker.service.d && sudo tee %s >/dev/null <<'EOF'\n%sEOF\nsudo systemctl daemon-reload && sudo systemctl restart docker", dockerProxyDropInPath, content)
}

func (m *dockerManager) TestNetworkProxy(ctx context.Context, proxyURL string) DockerProxyTestResult {
	norm, err := normalizeDockerNetworkProxy(proxyURL)
	if err != nil {
		return DockerProxyTestResult{OK: false, ProxyURL: proxyURL, Message: err.Error()}
	}
	if norm == "" {
		return DockerProxyTestResult{OK: false, Message: "请先填写代理地址（如 http://127.0.0.1:7890）"}
	}
	u, err := url.Parse(norm)
	if err != nil {
		return DockerProxyTestResult{OK: false, ProxyURL: norm, Message: "代理地址解析失败: " + err.Error()}
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(u),
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		DisableKeepAlives:     true,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "GET", "https://registry-1.docker.io/v2/", nil)
	if err != nil {
		return DockerProxyTestResult{OK: false, ProxyURL: norm, Message: err.Error()}
	}
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return DockerProxyTestResult{
			OK:        false,
			ProxyURL:  norm,
			LatencyMS: latency,
			Message:   fmt.Sprintf("经由代理连接 Docker Hub 失败：%v", err),
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	// Docker Hub /v2/ returns 401 Unauthorized (with Www-Authenticate) or 200 OK when reachable.
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusUnauthorized {
		return DockerProxyTestResult{
			OK:         true,
			ProxyURL:   norm,
			StatusCode: resp.StatusCode,
			LatencyMS:  latency,
			Message:    fmt.Sprintf("代理连通正常，访问 Docker Hub 耗时 %d ms", latency),
		}
	}
	return DockerProxyTestResult{
		OK:         false,
		ProxyURL:   norm,
		StatusCode: resp.StatusCode,
		LatencyMS:  latency,
		Message:    fmt.Sprintf("代理返回异常状态码 HTTP %d（耗时 %d ms）", resp.StatusCode, latency),
	}
}

func execPrivilegedCommand(ctx context.Context, shellCmd string) (string, error) {
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", shellCmd)
	} else {
		cmd = exec.CommandContext(ctx, "sudo", "-n", "/bin/sh", "-c", shellCmd)
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (m *dockerManager) ApplyDaemonProxy(ctx context.Context, req DockerProxyApplyReq) (DockerProxyApplyResult, error) {
	cfg := m.GetConfig()
	if cfg.ReadOnly {
		return DockerProxyApplyResult{}, errors.New("当前 Docker 管理处于只读模式，禁止修改 Docker 代理配置")
	}
	httpProxy, err := normalizeDockerNetworkProxy(req.HTTPProxy)
	if err != nil {
		return DockerProxyApplyResult{}, fmt.Errorf("HTTP 代理无效：%w", err)
	}
	httpsProxy, err := normalizeDockerNetworkProxy(req.HTTPSProxy)
	if err != nil {
		return DockerProxyApplyResult{}, fmt.Errorf("HTTPS 代理无效：%w", err)
	}
	if httpsProxy == "" && httpProxy != "" {
		httpsProxy = httpProxy
	}
	if httpProxy == "" && httpsProxy != "" {
		httpProxy = httpsProxy
	}
	noProxy := normalizeDockerNoProxy(req.NoProxy)
	if (httpProxy != "" || httpsProxy != "") && noProxy == "" {
		noProxy = defaultDockerNoProxy
	}

	cfg.HTTPProxy = httpProxy
	cfg.HTTPSProxy = httpsProxy
	cfg.NoProxy = noProxy
	if _, err := m.SaveConfig(cfg); err != nil {
		return DockerProxyApplyResult{}, err
	}

	manualCmd := buildDockerProxyManualCmd(httpProxy, httpsProxy, noProxy)
	host := detectHostInfo()
	canApply := host.IsLinuxHost && host.HasSystemd && host.CanInstallDocker
	if !canApply {
		st := m.Status(ctx, "")
		msg := "配置已保存。当前运行环境无法直接重启宿主机 Docker 服务，请复制下方命令在宿主机 SSH 终端执行以使代理生效。"
		return DockerProxyApplyResult{
			OK:        true,
			Applied:   false,
			Message:   msg,
			ManualCmd: manualCmd,
			Status:    st,
		}, nil
	}

	var shellCmd string
	if httpProxy == "" && httpsProxy == "" {
		shellCmd = fmt.Sprintf("rm -f %s && systemctl daemon-reload && systemctl restart docker", dockerProxyDropInPath)
	} else {
		dropIn := buildDockerDaemonProxyDropIn(httpProxy, httpsProxy, noProxy)
		shellCmd = fmt.Sprintf("mkdir -p /etc/systemd/system/docker.service.d && cat > %s <<'EOF'\n%sEOF\nsystemctl daemon-reload && systemctl restart docker", dockerProxyDropInPath, dropIn)
	}

	applyCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if out, err := execPrivilegedCommand(applyCtx, shellCmd); err != nil {
		detail := err.Error()
		if out != "" {
			detail += ": " + out
		}
		return DockerProxyApplyResult{}, fmt.Errorf("写入 systemd 代理配置或重启 Docker 失败: %s", detail)
	}

	// Wait briefly for dockerd to come back up and verify via /info.
	var st DockerStatus
	for i := 0; i < 12; i++ {
		st = m.Status(applyCtx, "")
		if st.Connected {
			break
		}
		time.Sleep(1 * time.Second)
	}

	msg := "Docker 守护进程代理已清除并重启生效"
	if httpProxy != "" || httpsProxy != "" {
		msg = fmt.Sprintf("Docker 守护进程已应用代理 %s 并重启生效", httpsProxy)
	}
	return DockerProxyApplyResult{
		OK:        true,
		Applied:   true,
		Message:   msg,
		ManualCmd: manualCmd,
		Status:    st,
	}, nil
}
