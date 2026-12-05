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
