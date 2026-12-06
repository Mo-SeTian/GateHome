package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerManagerMockEngine(t *testing.T) {
	createdNames := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1.43/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Version": "27.3.1", "ApiVersion": "1.47"})
	})
	mux.HandleFunc("/v1.43/info", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Containers": 2, "ContainersRunning": 1, "ContainersStopped": 1, "Images": 3, "NCPU": 4, "MemTotal": 8589934592})
	})
	mux.HandleFunc("/v1.43/containers/json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"Id": "abc1234567890000", "Names": []string{"/nginx-web"}, "Image": "nginx:alpine",
				"State": "running", "Status": "Up 2 hours", "Created": 1700000000,
				"Ports":      []map[string]any{{"PublicPort": 8080, "PrivatePort": 80, "Type": "tcp"}},
				"Labels":     map[string]string{"com.docker.compose.project": "demo", "com.docker.compose.service": "web"},
				"HostConfig": map[string]any{"NetworkMode": "bridge"},
			},
		})
	})
	mux.HandleFunc("/v1.43/containers/create", func(w http.ResponseWriter, r *http.Request) {
		createdNames = append(createdNames, r.URL.Query().Get("name"))
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "new123456789"})
	})
	mux.HandleFunc("/v1.43/containers/new123456789/start", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	})
	mux.HandleFunc("/v1.43/containers/abc1234567890000/logs", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("2026-12-05T00:00:00Z nginx ready\n"))
	})
	mux.HandleFunc("/v1.43/images/json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"Id": "sha256:1111222233334444", "RepoTags": []string{"nginx:alpine"}, "Size": 42000000, "Created": 1700000000},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tmp := t.TempDir()
	mgr := newDockerManager(StoragePaths{Data: tmp})
	stacksDir := filepath.Join(tmp, "stacks")
	if _, err := mgr.SaveConfig(DockerConfig{Endpoint: srv.URL, ComposeRoots: []string{stacksDir}}); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	ctx := context.Background()
	st := mgr.Status(ctx, "")
	if !st.Connected || st.EngineVersion != "27.3.1" || st.ContainersRun != 1 {
		t.Fatalf("unexpected status: %+v", st)
	}

	list, err := mgr.ListContainers(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "nginx-web" || list[0].ComposeProject != "demo" {
		t.Fatalf("unexpected containers: %+v, err=%v", list, err)
	}

	logs, err := mgr.ContainerLogs(ctx, "abc1234567890000", 50)
	if err != nil || !strings.Contains(logs, "nginx ready") {
		t.Fatalf("unexpected logs: %q, err=%v", logs, err)
	}

	// Create single container
	newID, err := mgr.CreateContainer(ctx, DockerContainerCreateReq{
		Name:  "redis-test",
		Image: "redis:7-alpine",
		Ports: []string{"6379:6379/tcp"},
		Env:   []string{"TZ=Asia/Shanghai"},
	})
	if err != nil || newID != "new123456789" {
		t.Fatalf("CreateContainer failed: id=%q err=%v", newID, err)
	}

	// Compose validation, save & path traversal guard
	yamlText := "name: demo-app\nservices:\n  web:\n    image: nginx:alpine\n    ports:\n      - \"8088:80\"\n"
	file, msg, err := mgr.SaveComposeStack(ctx, DockerComposeSaveReq{
		Project: "demo-app",
		Root:    stacksDir,
		YAML:    yamlText,
		Env:     "TZ=Asia/Shanghai\n",
		Deploy:  true,
	})
	if err != nil || file.Project != "demo-app" || msg == "" {
		t.Fatalf("SaveComposeStack failed: file=%+v msg=%q err=%v", file, msg, err)
	}
	if _, err := os.Stat(filepath.Join(stacksDir, "demo-app", "compose.yaml")); err != nil {
		t.Fatalf("compose.yaml not written: %v", err)
	}

	// Path traversal must be rejected
	if _, err := mgr.ReadComposeFile(filepath.Join(tmp, "outside", "compose.yaml")); err == nil {
		t.Fatalf("expected path outside compose_roots to be rejected")
	}

	// Read-only mode must block mutations
	if _, err := mgr.SaveConfig(DockerConfig{Endpoint: srv.URL, ComposeRoots: []string{stacksDir}, ReadOnly: true}); err != nil {
		t.Fatalf("SaveConfig readonly failed: %v", err)
	}
	if err := mgr.ContainerAction(ctx, "abc1234567890000", "stop"); err == nil {
		t.Fatalf("expected ContainerAction to fail in read-only mode")
	}
	if len(createdNames) < 2 {
		t.Fatalf("expected both single container and compose deploy to call create, got %v", createdNames)
	}
}

func TestSplitImageRef(t *testing.T) {
	cases := []struct {
		in, img, tag string
	}{
		{"gitea/gitea", "gitea/gitea", "latest"},
		{"nginx:alpine", "nginx", "alpine"},
		{"ghcr.io/org/app:v1.2", "ghcr.io/org/app", "v1.2"},
		{"localhost:5000/myimg", "localhost:5000/myimg", "latest"},
		{"localhost:5000/myimg:dev", "localhost:5000/myimg", "dev"},
		{"nginx@sha256:abcdef", "nginx@sha256:abcdef", ""},
	}
	for _, tc := range cases {
		img, tag := splitImageRef(tc.in)
		if img != tc.img || tag != tc.tag {
			t.Fatalf("splitImageRef(%q) = (%q, %q), want (%q, %q)", tc.in, img, tag, tc.img, tc.tag)
		}
	}
}

func TestNormalizeAndApplyPullProxy(t *testing.T) {
	p, err := normalizeDockerPullProxy("https://docker.1ms.run/")
	if err != nil || p != "docker.1ms.run" {
		t.Fatalf("normalizeDockerPullProxy got (%q, %v), want (docker.1ms.run, nil)", p, err)
	}
	p2, err := normalizeDockerPullProxy("mirror.local:5000/proxy/")
	if err != nil || p2 != "mirror.local:5000/proxy" {
		t.Fatalf("normalizeDockerPullProxy got (%q, %v)", p2, err)
	}
	if _, err := normalizeDockerPullProxy("bad proxy"); err == nil {
		t.Fatalf("expected invalid proxy with spaces to fail")
	}

	cases := []struct {
		in, proxy, wantFrom, wantUsed string
	}{
		{"nginx", "docker.1ms.run", "docker.1ms.run/library/nginx", "docker.1ms.run"},
		{"gitea/gitea", "docker.1ms.run", "docker.1ms.run/gitea/gitea", "docker.1ms.run"},
		{"docker.io/library/redis", "docker.1ms.run", "docker.1ms.run/library/redis", "docker.1ms.run"},
		{"docker.io/redis", "docker.1ms.run", "docker.1ms.run/library/redis", "docker.1ms.run"},
		{"ghcr.io/org/app", "docker.1ms.run", "ghcr.io/org/app", ""},
		{"localhost:5000/myimg", "docker.1ms.run", "localhost:5000/myimg", ""},
		{"docker.1ms.run/gitea/gitea", "docker.1ms.run", "docker.1ms.run/gitea/gitea", "docker.1ms.run"},
	}
	for _, tc := range cases {
		gotFrom, gotUsed := applyPullProxy(tc.in, tc.proxy)
		if gotFrom != tc.wantFrom || gotUsed != tc.wantUsed {
			t.Fatalf("applyPullProxy(%q, %q) = (%q, %q), want (%q, %q)", tc.in, tc.proxy, gotFrom, gotUsed, tc.wantFrom, tc.wantUsed)
		}
	}
}

func TestDockerPullImageWithProxyAndProgress(t *testing.T) {
	var pulledFrom, pulledTag, taggedRepo, taggedTag string
	deletedProxyAlias := false

	mux := http.NewServeMux()
	mux.HandleFunc("/v1.43/images/create", func(w http.ResponseWriter, r *http.Request) {
		pulledFrom = r.URL.Query().Get("fromImage")
		pulledTag = r.URL.Query().Get("tag")
		w.WriteHeader(200)
		lines := []string{
			`{"status":"Pulling from gitea/gitea","id":"latest"}`,
			`{"status":"Pulling fs layer","id":"aaa111"}`,
			`{"status":"Downloading","progressDetail":{"current":500,"total":1000},"id":"aaa111"}`,
			`{"status":"Download complete","id":"aaa111"}`,
			`{"status":"Extracting","progressDetail":{"current":500,"total":1000},"id":"aaa111"}`,
			`{"status":"Pull complete","id":"aaa111"}`,
		}
		_, _ = w.Write([]byte(strings.Join(lines, "\n") + "\n"))
	})
	mux.HandleFunc("/v1.43/images/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/tag") {
			taggedRepo = r.URL.Query().Get("repo")
			taggedTag = r.URL.Query().Get("tag")
			w.WriteHeader(201)
			return
		}
		if r.Method == "DELETE" {
			deletedProxyAlias = true
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`[]`))
			return
		}
		w.WriteHeader(404)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	mgr := newDockerManager(StoragePaths{Data: t.TempDir()})
	if _, err := mgr.SaveConfig(DockerConfig{
		Endpoint:  srv.URL,
		PullProxy: "https://docker.1ms.run/",
	}); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	var events []DockerPullProgress
	err := mgr.PullImageWithProgress(context.Background(), "gitea/gitea", func(p DockerPullProgress) {
		events = append(events, p)
	})
	if err != nil {
		t.Fatalf("PullImageWithProgress failed: %v", err)
	}
	if pulledFrom != "docker.1ms.run/gitea/gitea" || pulledTag != "latest" {
		t.Fatalf("unexpected pull params: fromImage=%q tag=%q", pulledFrom, pulledTag)
	}
	if taggedRepo != "gitea/gitea" || taggedTag != "latest" {
		t.Fatalf("expected retag to original repo: got repo=%q tag=%q", taggedRepo, taggedTag)
	}
	if !deletedProxyAlias {
		t.Fatalf("expected proxy alias tag to be cleaned up")
	}
	if len(events) < 3 {
		t.Fatalf("expected multiple progress events, got %d", len(events))
	}
	last := events[len(events)-1]
	if !last.Done || last.Percent != 100 || last.UsedProxy != "docker.1ms.run" {
		t.Fatalf("unexpected final progress event: %+v", last)
	}
	seenIntermediate := false
	for _, e := range events {
		if e.Percent > 0 && e.Percent < 100 && e.TotalBytes == 1000 {
			seenIntermediate = true
			break
		}
	}
	if !seenIntermediate {
		t.Fatalf("expected intermediate download percentage event, got %+v", events)
	}
}

func TestDockerNetworkProxyConfigAndDropIn(t *testing.T) {
	if got, err := normalizeDockerNetworkProxy("http://127.0.0.1:7890/"); err != nil || got != "http://127.0.0.1:7890" {
		t.Fatalf("normalizeDockerNetworkProxy http failed: (%q, %v)", got, err)
	}
	if got, err := normalizeDockerNetworkProxy("socks5://192.168.1.2:7891"); err != nil || got != "socks5://192.168.1.2:7891" {
		t.Fatalf("normalizeDockerNetworkProxy socks5 failed: (%q, %v)", got, err)
	}
	if _, err := normalizeDockerNetworkProxy("ftp://127.0.0.1:21"); err == nil {
		t.Fatalf("expected unsupported scheme to fail")
	}
	if _, err := normalizeDockerNetworkProxy("http://127.0.0.1:7890;rm -rf /"); err == nil {
		t.Fatalf("expected shell metacharacters to be rejected")
	}

	dropIn := buildDockerDaemonProxyDropIn("http://127.0.0.1:7890", "http://127.0.0.1:7890", "localhost,127.0.0.1")
	if !strings.Contains(dropIn, `Environment="HTTP_PROXY=http://127.0.0.1:7890"`) ||
		!strings.Contains(dropIn, `Environment="HTTPS_PROXY=http://127.0.0.1:7890"`) ||
		!strings.Contains(dropIn, `Environment="NO_PROXY=localhost,127.0.0.1"`) {
		t.Fatalf("unexpected systemd drop-in: %s", dropIn)
	}

	clearCmd := buildDockerProxyManualCmd("", "", "")
	if !strings.Contains(clearCmd, "rm -f "+dockerProxyDropInPath) {
		t.Fatalf("unexpected clear command: %s", clearCmd)
	}

	// Verify Status reads daemon HttpProxy/HttpsProxy from /info and Mihomo provider.
	mux := http.NewServeMux()
	mux.HandleFunc("/v1.43/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Version": "27.3.1", "ApiVersion": "1.47"})
	})
	mux.HandleFunc("/v1.43/info", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"HttpProxy":  "http://127.0.0.1:7890",
			"HttpsProxy": "http://127.0.0.1:7890",
			"NoProxy":    "localhost,127.0.0.1",
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	mgr := newDockerManager(StoragePaths{Data: t.TempDir()})
	mgr.setMihomoProxyProvider(func() (string, bool) { return "http://127.0.0.1:7890", true })
	if _, err := mgr.SaveConfig(DockerConfig{Endpoint: srv.URL, HTTPProxy: "http://127.0.0.1:7890", HTTPSProxy: "http://127.0.0.1:7890"}); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	st := mgr.Status(context.Background(), "")
	if st.DaemonHTTPSProxy != "http://127.0.0.1:7890" || st.MihomoProxyURL != "http://127.0.0.1:7890" || !st.MihomoRunning {
		t.Fatalf("unexpected proxy status: %+v", st)
	}
}
