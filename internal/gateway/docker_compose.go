package gateway

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var (
	composeFilenames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}
	validProjectName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
)

type DockerComposeStack struct {
	Project     string   `json:"project"`
	FilePath    string   `json:"file_path"`
	Dir         string   `json:"dir"`
	Editable    bool     `json:"editable"`
	HasEnvFile  bool     `json:"has_env_file"`
	Running     int      `json:"running"`
	Total       int      `json:"total"`
	Services    []string `json:"services"`
}

type DockerComposeFilePayload struct {
	Project string `json:"project"`
	Path    string `json:"path"`
	YAML    string `json:"yaml"`
	Env     string `json:"env"`
}

type DockerComposeSaveReq struct {
	Project string `json:"project"`
	Root    string `json:"root,omitempty"`
	Path    string `json:"path,omitempty"`
	YAML    string `json:"yaml"`
	Env     string `json:"env"`
	Deploy  bool   `json:"deploy"`
}

type DockerComposeActionReq struct {
	Project string `json:"project"`
	Path    string `json:"path,omitempty"`
	Action  string `json:"action"` // "up" | "stop" | "restart" | "pull_up" | "logs"
	Tail    int    `json:"tail,omitempty"`
}

type DockerComposeActionRes struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Output  string `json:"output,omitempty"`
}

type composeDocument struct {
	Name     string                           `yaml:"name"`
	Services map[string]composeServiceSection `yaml:"services"`
}

type composeServiceSection struct {
	ContainerName string            `yaml:"container_name"`
	Image         string            `yaml:"image"`
	Restart       string            `yaml:"restart"`
	NetworkMode   string            `yaml:"network_mode"`
	Ports         []any             `yaml:"ports"`
	Volumes       []any             `yaml:"volumes"`
	Environment   any               `yaml:"environment"`
	Command       any               `yaml:"command"`
	Labels        map[string]string `yaml:"labels"`
}

func isAllowedComposeFilename(name string) bool {
	if name == ".env" {
		return true
	}
	for _, f := range composeFilenames {
		if name == f {
			return true
		}
	}
	return false
}

func (m *dockerManager) isPathWithinComposeRoots(target string) bool {
	cleanTarget := filepath.Clean(target)
	if !filepath.IsAbs(cleanTarget) {
		return false
	}
	// Resolve symlinks on nearest existing ancestor to prevent symlink escape.
	resolved := resolveWithExistingParent(cleanTarget)
	for _, root := range m.GetConfig().ComposeRoots {
		cleanRoot := resolveWithExistingParent(filepath.Clean(root))
		if resolved == cleanRoot || strings.HasPrefix(resolved, cleanRoot+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func resolveWithExistingParent(p string) string {
	cur := filepath.Clean(p)
	var suffix []string
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				real = filepath.Join(real, suffix[i])
			}
			return real
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p)
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

func ValidateComposeYAML(content string) (composeDocument, error) {
	if strings.TrimSpace(content) == "" {
		return composeDocument{}, errors.New("Compose YAML 内容不能为空")
	}
	var doc composeDocument
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return composeDocument{}, fmt.Errorf("YAML 语法错误: %w", err)
	}
	if len(doc.Services) == 0 {
		return composeDocument{}, errors.New("Compose 文件中未定义任何 services 服务")
	}
	for svcName, svc := range doc.Services {
		if strings.TrimSpace(svc.Image) == "" {
			return composeDocument{}, fmt.Errorf("服务 %q 未指定 image 镜像", svcName)
		}
	}
	return doc, nil
}

func (m *dockerManager) ListComposeStacks(ctx context.Context) ([]DockerComposeStack, error) {
	byPath := map[string]*DockerComposeStack{}
	byProject := map[string]*DockerComposeStack{}

	// 1. Scan whitelisted ComposeRoots (up to 2 levels deep)
	for _, root := range m.GetConfig().ComposeRoots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		// Check root itself
		for _, fn := range composeFilenames {
			fp := filepath.Join(root, fn)
			if st, err := os.Stat(fp); err == nil && !st.IsDir() {
				addScannedStack(byPath, byProject, fp, filepath.Base(root), true)
				break
			}
		}
		// Check 1st-level subdirs
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			dir := filepath.Join(root, e.Name())
			for _, fn := range composeFilenames {
				fp := filepath.Join(dir, fn)
				if st, err := os.Stat(fp); err == nil && !st.IsDir() {
					addScannedStack(byPath, byProject, fp, e.Name(), true)
					break
				}
			}
		}
	}

	// 2. Merge live container status from Docker Engine
	if containers, err := m.ListContainers(ctx); err == nil {
		for _, c := range containers {
			if c.ComposeProject == "" {
				continue
			}
			var st *DockerComposeStack
			if c.ComposeFile != "" {
				firstFile := strings.TrimSpace(strings.Split(c.ComposeFile, ",")[0])
				if s, ok := byPath[filepath.Clean(firstFile)]; ok {
					st = s
				}
			}
			if st == nil {
				if s, ok := byProject[c.ComposeProject]; ok {
					st = s
				}
			}
			if st == nil {
				fp := strings.TrimSpace(strings.Split(c.ComposeFile, ",")[0])
				editable := fp != "" && m.isPathWithinComposeRoots(fp)
				dir := ""
				if fp != "" {
					dir = filepath.Dir(fp)
				}
				st = &DockerComposeStack{
					Project:  c.ComposeProject,
					FilePath: fp,
					Dir:      dir,
					Editable: editable,
				}
				if fp != "" {
					byPath[filepath.Clean(fp)] = st
				}
				byProject[c.ComposeProject] = st
			}
			st.Total++
			if c.State == "running" {
				st.Running++
			}
			if c.ComposeService != "" && !containsString(st.Services, c.ComposeService) {
				st.Services = append(st.Services, c.ComposeService)
			}
		}
	}

	out := make([]DockerComposeStack, 0, len(byProject))
	seen := map[*DockerComposeStack]struct{}{}
	for _, st := range byProject {
		if _, ok := seen[st]; ok {
			continue
		}
		seen[st] = struct{}{}
		sort.Strings(st.Services)
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Project < out[j].Project })
	return out, nil
}

func addScannedStack(byPath, byProject map[string]*DockerComposeStack, fp, fallbackProject string, editable bool) {
	cleanFP := filepath.Clean(fp)
	dir := filepath.Dir(cleanFP)
	project := fallbackProject
	var services []string
	if raw, err := os.ReadFile(cleanFP); err == nil {
		var doc composeDocument
		if yaml.Unmarshal(raw, &doc) == nil {
			if strings.TrimSpace(doc.Name) != "" {
				project = strings.TrimSpace(doc.Name)
			}
			for svc := range doc.Services {
				services = append(services, svc)
			}
		}
	}
	_, envErr := os.Stat(filepath.Join(dir, ".env"))
	st := &DockerComposeStack{
		Project:    project,
		FilePath:   cleanFP,
		Dir:        dir,
		Editable:   editable,
		HasEnvFile: envErr == nil,
		Services:   services,
	}
	byPath[cleanFP] = st
	byProject[project] = st
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func (m *dockerManager) ReadComposeFile(path string) (DockerComposeFilePayload, error) {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if !isAllowedComposeFilename(filepath.Base(cleanPath)) || filepath.Base(cleanPath) == ".env" {
		return DockerComposeFilePayload{}, errors.New("仅允许读取标准 Compose 文件（compose.yaml / docker-compose.yml）")
	}
	if !m.isPathWithinComposeRoots(cleanPath) {
		return DockerComposeFilePayload{}, errors.New("目标文件不在允许的 Compose 编排白名单根目录内")
	}
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		return DockerComposeFilePayload{}, err
	}
	envRaw, _ := os.ReadFile(filepath.Join(filepath.Dir(cleanPath), ".env"))
	project := filepath.Base(filepath.Dir(cleanPath))
	var doc composeDocument
	if yaml.Unmarshal(raw, &doc) == nil && strings.TrimSpace(doc.Name) != "" {
		project = strings.TrimSpace(doc.Name)
	}
	return DockerComposeFilePayload{
		Project: project,
		Path:    cleanPath,
		YAML:    string(raw),
		Env:     string(envRaw),
	}, nil
}

func (m *dockerManager) SaveComposeStack(ctx context.Context, req DockerComposeSaveReq) (DockerComposeFilePayload, string, error) {
	if m.GetConfig().ReadOnly {
		return DockerComposeFilePayload{}, "", errors.New("当前 Docker 管理处于只读模式，禁止保存或部署 Compose 配置")
	}
	doc, err := ValidateComposeYAML(req.YAML)
	if err != nil {
		return DockerComposeFilePayload{}, "", err
	}

	targetPath := strings.TrimSpace(req.Path)
	project := strings.TrimSpace(req.Project)
	if targetPath == "" {
		if project == "" {
			project = strings.TrimSpace(doc.Name)
		}
		if !validProjectName.MatchString(project) {
			return DockerComposeFilePayload{}, "", errors.New("项目名称仅支持字母、数字、点、短横线与下划线")
		}
		root := strings.TrimSpace(req.Root)
		if root == "" {
			root = m.GetConfig().ComposeRoots[0]
		}
		targetPath = filepath.Join(filepath.Clean(root), project, "compose.yaml")
	}
	targetPath = filepath.Clean(targetPath)
	if !isAllowedComposeFilename(filepath.Base(targetPath)) || filepath.Base(targetPath) == ".env" {
		return DockerComposeFilePayload{}, "", errors.New("文件名必须为 compose.yaml / compose.yml / docker-compose.yaml / docker-compose.yml")
	}
	if !m.isPathWithinComposeRoots(targetPath) {
		return DockerComposeFilePayload{}, "", errors.New("保存路径不在 Compose 白名单根目录内，请先在「接入与 Sock 配置」中添加该目录")
	}
	if project == "" {
		project = strings.TrimSpace(doc.Name)
		if project == "" {
			project = filepath.Base(filepath.Dir(targetPath))
		}
	}
	if !validProjectName.MatchString(project) {
		return DockerComposeFilePayload{}, "", errors.New("项目名称仅支持字母、数字、点、短横线与下划线")
	}

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return DockerComposeFilePayload{}, "", fmt.Errorf("创建编排目录失败: %w", err)
	}
	// Backup existing file before overwriting
	if oldRaw, err := os.ReadFile(targetPath); err == nil {
		bakPath := fmt.Sprintf("%s.bak.%d", targetPath, time.Now().Unix())
		_ = os.WriteFile(bakPath, oldRaw, 0o600)
	}
	if err := os.WriteFile(targetPath, []byte(req.YAML), 0o644); err != nil {
		return DockerComposeFilePayload{}, "", fmt.Errorf("写入 Compose 文件失败: %w", err)
	}
	envPath := filepath.Join(dir, ".env")
	if strings.TrimSpace(req.Env) != "" {
		if err := os.WriteFile(envPath, []byte(req.Env), 0o600); err != nil {
			return DockerComposeFilePayload{}, "", fmt.Errorf("写入 .env 文件失败: %w", err)
		}
	}

	deployMsg := "配置已保存"
	if req.Deploy {
		msg, err := m.deployCompose(ctx, project, targetPath, doc, req.Env)
		if err != nil {
			return DockerComposeFilePayload{Project: project, Path: targetPath, YAML: req.YAML, Env: req.Env}, "", err
		}
		deployMsg = msg
	}
	return DockerComposeFilePayload{
		Project: project,
		Path:    targetPath,
		YAML:    req.YAML,
		Env:     req.Env,
	}, deployMsg, nil
}

func (m *dockerManager) deployCompose(ctx context.Context, project, filePath string, doc composeDocument, envContent string) (string, error) {
	// Prefer native `docker compose` CLI when available on Linux host and using default unix socket.
	cfg := m.GetConfig()
	if !detectInContainer() && strings.HasPrefix(cfg.Endpoint, "unix://") {
		if _, err := exec.LookPath("docker"); err == nil && exec.Command("docker", "compose", "version").Run() == nil {
			cmd := exec.CommandContext(ctx, "docker", "compose", "-f", filePath, "-p", project, "up", "-d", "--remove-orphans")
			cmd.Dir = filepath.Dir(filePath)
			cmd.Env = append(os.Environ(), "DOCKER_HOST="+cfg.Endpoint)
			out, err := cmd.CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("docker compose 部署失败: %s (%v)", strings.TrimSpace(string(out)), err)
			}
			return "已通过 docker compose 部署并启动服务", nil
		}
	}

	// Fallback: deploy directly via Docker Engine HTTP API (works inside Docker-mounted docker.sock without CLI!).
	envMap := parseDotEnv(envContent)
	baseDir := filepath.Dir(filePath)
	existing, _ := m.ListContainers(ctx)
	existingByName := map[string]DockerContainerSummary{}
	for _, c := range existing {
		existingByName[c.Name] = c
	}

	deployed := 0
	for svcName, svc := range doc.Services {
		cName := strings.TrimSpace(svc.ContainerName)
		if cName == "" {
			cName = fmt.Sprintf("%s-%s-1", project, svcName)
		}
		ports := parseComposeStringList(svc.Ports)
		vols := parseComposeVolumes(svc.Volumes, baseDir)
		envs := parseComposeEnv(svc.Environment, envMap)
		labels := map[string]string{
			"com.docker.compose.project":              project,
			"com.docker.compose.service":              svcName,
			"com.docker.compose.project.config_files": filePath,
			"com.docker.compose.project.working_dir":  baseDir,
		}
		for k, v := range svc.Labels {
			labels[k] = v
		}
		startTrue := true
		req := DockerContainerCreateReq{
			Name:          cName,
			Image:         strings.TrimSpace(svc.Image),
			RestartPolicy: strings.TrimSpace(svc.Restart),
			NetworkMode:   strings.TrimSpace(svc.NetworkMode),
			Ports:         ports,
			Binds:         vols,
			Env:           envs,
			Labels:        labels,
			Start:         &startTrue,
		}
		if old, ok := existingByName[cName]; ok {
			if _, err := m.RecreateContainer(ctx, old.ID, req); err != nil {
				return "", fmt.Errorf("重建服务 %s 失败: %w", svcName, err)
			}
		} else {
			if _, err := m.CreateContainer(ctx, req); err != nil {
				return "", fmt.Errorf("创建服务 %s 失败: %w", svcName, err)
			}
		}
		deployed++
	}
	return fmt.Sprintf("已通过 Docker Engine API 部署 %d 个编排服务", deployed), nil
}

func parseDotEnv(content string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out
}

func parseComposeStringList(items []any) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				out = append(out, s)
			}
		case int:
			out = append(out, fmt.Sprintf("%d", v))
		}
	}
	return out
}

func parseComposeVolumes(items []any, baseDir string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			continue
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		parts := strings.Split(s, ":")
		if len(parts) >= 2 && (strings.HasPrefix(parts[0], "./") || strings.HasPrefix(parts[0], "../") || parts[0] == ".") {
			parts[0] = filepath.Clean(filepath.Join(baseDir, parts[0]))
			s = strings.Join(parts, ":")
		}
		out = append(out, s)
	}
	return out
}

func parseComposeEnv(raw any, dotenv map[string]string) []string {
	merged := map[string]string{}
	for k, v := range dotenv {
		merged[k] = v
	}
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				if k, val, found := strings.Cut(strings.TrimSpace(s), "="); found {
					merged[strings.TrimSpace(k)] = val
				}
			}
		}
	case map[string]any:
		for k, val := range v {
			merged[strings.TrimSpace(k)] = fmt.Sprintf("%v", val)
		}
	}
	out := make([]string, 0, len(merged))
	for k, val := range merged {
		out = append(out, k+"="+val)
	}
	sort.Strings(out)
	return out
}

func (m *dockerManager) ComposeAction(ctx context.Context, req DockerComposeActionReq) (DockerComposeActionRes, error) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	project := strings.TrimSpace(req.Project)
	filePath := strings.TrimSpace(req.Path)
	if project == "" {
		return DockerComposeActionRes{}, errors.New("缺少 Compose 项目名称")
	}
	if !validProjectName.MatchString(project) {
		return DockerComposeActionRes{}, errors.New("项目名称仅支持字母、数字、点、短横线与下划线")
	}
	if filePath != "" {
		filePath = filepath.Clean(filePath)
		if !isAllowedComposeFilename(filepath.Base(filePath)) || filepath.Base(filePath) == ".env" {
			return DockerComposeActionRes{}, errors.New("文件名必须为 compose.yaml / compose.yml / docker-compose.yaml / docker-compose.yml")
		}
	}
	if action != "logs" && m.GetConfig().ReadOnly {
		return DockerComposeActionRes{}, errors.New("当前 Docker 管理处于只读模式，禁止执行编排操作")
	}
	switch action {
	case "up", "stop", "restart", "pull_up", "logs":
	default:
		return DockerComposeActionRes{}, fmt.Errorf("不支持的 Compose 操作: %s", action)
	}

	tail := req.Tail
	if tail <= 0 || tail > 1000 {
		tail = 150
	}

	// Prefer native `docker compose` CLI when file path is valid & within whitelist on Linux host.
	cfg := m.GetConfig()
	validComposeFile := filePath != "" && isAllowedComposeFilename(filepath.Base(filePath)) && filepath.Base(filePath) != ".env" && m.isPathWithinComposeRoots(filePath)
	canCLI := !detectInContainer() && strings.HasPrefix(cfg.Endpoint, "unix://") && validComposeFile
	if canCLI {
		if _, err := exec.LookPath("docker"); err == nil && exec.Command("docker", "compose", "version").Run() == nil {
			var cliArgs []string
			var okMsg string
			switch action {
			case "up":
				cliArgs = []string{"compose", "-f", filePath, "-p", project, "up", "-d", "--remove-orphans"}
				okMsg = fmt.Sprintf("编排 %s 已启动", project)
			case "stop":
				cliArgs = []string{"compose", "-f", filePath, "-p", project, "stop"}
				okMsg = fmt.Sprintf("编排 %s 已停止", project)
			case "restart":
				cliArgs = []string{"compose", "-f", filePath, "-p", project, "restart"}
				okMsg = fmt.Sprintf("编排 %s 已重启", project)
			case "pull_up":
				pullCmd := exec.CommandContext(ctx, "docker", "compose", "-f", filePath, "-p", project, "pull")
				pullCmd.Dir = filepath.Dir(filePath)
				pullCmd.Env = append(os.Environ(), "DOCKER_HOST="+cfg.Endpoint)
				pullOut, pullErr := pullCmd.CombinedOutput()
				if pullErr != nil {
					return DockerComposeActionRes{}, fmt.Errorf("拉取编排镜像失败: %s (%v)", strings.TrimSpace(string(pullOut)), pullErr)
				}
				upCmd := exec.CommandContext(ctx, "docker", "compose", "-f", filePath, "-p", project, "up", "-d", "--remove-orphans")
				upCmd.Dir = filepath.Dir(filePath)
				upCmd.Env = append(os.Environ(), "DOCKER_HOST="+cfg.Endpoint)
				upOut, upErr := upCmd.CombinedOutput()
				combined := strings.TrimSpace(string(pullOut) + "\n" + string(upOut))
				if upErr != nil {
					return DockerComposeActionRes{}, fmt.Errorf("编排重建失败: %s (%v)", combined, upErr)
				}
				return DockerComposeActionRes{
					OK:      true,
					Message: fmt.Sprintf("编排 %s 已拉取最新镜像并重建完成", project),
					Output:  combined,
				}, nil
			case "logs":
				cliArgs = []string{"compose", "-f", filePath, "-p", project, "logs", "--no-color", fmt.Sprintf("--tail=%d", tail)}
				okMsg = fmt.Sprintf("已获取编排 %s 日志", project)
			}
			cmd := exec.CommandContext(ctx, "docker", cliArgs...)
			cmd.Dir = filepath.Dir(filePath)
			cmd.Env = append(os.Environ(), "DOCKER_HOST="+cfg.Endpoint)
			out, err := cmd.CombinedOutput()
			text := strings.TrimSpace(string(out))
			if err != nil {
				return DockerComposeActionRes{}, fmt.Errorf("docker compose %s 失败: %s (%v)", action, text, err)
			}
			return DockerComposeActionRes{OK: true, Message: okMsg, Output: text}, nil
		}
	}

	// Fallback: operate project containers via Docker Engine API.
	containers, err := m.ListContainers(ctx)
	if err != nil {
		return DockerComposeActionRes{}, err
	}
	var targets []DockerContainerSummary
	for _, c := range containers {
		if c.ComposeProject == project {
			targets = append(targets, c)
		}
	}
	if len(targets) == 0 {
		if (action == "up" || action == "pull_up") && validComposeFile {
			f, err := m.ReadComposeFile(filePath)
			if err != nil {
				return DockerComposeActionRes{}, err
			}
			doc, err := ValidateComposeYAML(f.YAML)
			if err != nil {
				return DockerComposeActionRes{}, err
			}
			if action == "pull_up" {
				for _, svc := range doc.Services {
					if img := strings.TrimSpace(svc.Image); img != "" {
						if err := m.PullImage(ctx, img); err != nil {
							return DockerComposeActionRes{}, err
						}
					}
				}
			}
			msg, err := m.deployCompose(ctx, project, filePath, doc, f.Env)
			if err != nil {
				return DockerComposeActionRes{}, err
			}
			return DockerComposeActionRes{OK: true, Message: msg, Output: msg}, nil
		}
		return DockerComposeActionRes{}, fmt.Errorf("未找到编排项目 %s 关联的容器", project)
	}

	var logBuf strings.Builder
	for _, c := range targets {
		switch action {
		case "up":
			if c.State != "running" {
				if err := m.ContainerAction(ctx, c.ID, "start"); err != nil {
					return DockerComposeActionRes{}, fmt.Errorf("启动服务 %s 失败: %w", c.Name, err)
				}
				fmt.Fprintf(&logBuf, "[启动] %s\n", c.Name)
			} else {
				fmt.Fprintf(&logBuf, "[运行中] %s\n", c.Name)
			}
		case "stop":
			if c.State == "running" {
				if err := m.ContainerAction(ctx, c.ID, "stop"); err != nil {
					return DockerComposeActionRes{}, fmt.Errorf("停止服务 %s 失败: %w", c.Name, err)
				}
				fmt.Fprintf(&logBuf, "[已停止] %s\n", c.Name)
			} else {
				fmt.Fprintf(&logBuf, "[已处于停止] %s\n", c.Name)
			}
		case "restart":
			if err := m.ContainerAction(ctx, c.ID, "restart"); err != nil {
				return DockerComposeActionRes{}, fmt.Errorf("重启服务 %s 失败: %w", c.Name, err)
			}
			fmt.Fprintf(&logBuf, "[已重启] %s\n", c.Name)
		case "pull_up":
			if _, err := m.UpgradeContainerWithProgress(ctx, c.ID, nil); err != nil {
				return DockerComposeActionRes{}, fmt.Errorf("升级服务 %s 失败: %w", c.Name, err)
			}
			fmt.Fprintf(&logBuf, "[已拉取最新镜像并重建] %s (%s)\n", c.Name, c.Image)
		case "logs":
			logs, err := m.ContainerLogs(ctx, c.ID, tail)
			if err != nil {
				fmt.Fprintf(&logBuf, "=== %s (读取失败: %v) ===\n", c.Name, err)
			} else {
				fmt.Fprintf(&logBuf, "=== %s ===\n%s\n", c.Name, strings.TrimSpace(logs))
			}
		}
	}

	verbs := map[string]string{
		"up":      "已启动",
		"stop":    "已停止",
		"restart": "已重启",
		"pull_up": "已拉取最新镜像并重建",
		"logs":    "日志已加载",
	}
	return DockerComposeActionRes{
		OK:      true,
		Message: fmt.Sprintf("编排 %s %s（共 %d 个容器）", project, verbs[action], len(targets)),
		Output:  strings.TrimSpace(logBuf.String()),
	}, nil
}
