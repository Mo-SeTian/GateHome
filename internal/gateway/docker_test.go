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
