package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestParseNvidiaSMIOutput(t *testing.T) {
	raw := "NVIDIA GeForce RTX 4080 SUPER, 38, 5529, 16376, 49, 118.42\n"
	gpu, ok := parseNvidiaSMIOutput(raw)
	if !ok {
		t.Fatal("expected parseNvidiaSMIOutput to succeed")
	}
	if gpu.Model != "NVIDIA GeForce RTX 4080 SUPER" {
		t.Fatalf("unexpected model: %q", gpu.Model)
	}
	if gpu.Usage != 38 || gpu.VRAMUsedGB != 5.4 || gpu.VRAMTotalGB != 16 || gpu.TempC != 49 || gpu.PowerW != 118.4 {
		t.Fatalf("unexpected gpu metrics: %+v", gpu)
	}

	// Graceful N/A handling
	gpu2, ok := parseNvidiaSMIOutput("NVIDIA GeForce GTX 1060, [N/A], 1024, 6144, 42, [Not Supported]")
	if !ok || gpu2.VRAMUsedGB != 1 || gpu2.VRAMTotalGB != 6 || gpu2.PowerW != 0 {
		t.Fatalf("unexpected N/A fallback: ok=%v %+v", ok, gpu2)
	}
}

func TestResolveConfigAndSendReport(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "agent.json")
	if err := os.WriteFile(cfgPath, []byte(`{"server":"https://gate.local:18443/","token":"tok-123","interval_seconds":20}`), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, _, err := resolveConfig(cfgPath, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "https://gate.local:18443" || cfg.Token != "tok-123" || cfg.IntervalSeconds != 20 {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	var gotAuth string
	var gotPayload agentReport
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agent/report" {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"ok":true,"host_id":"win-1","interval":45}`))
	}))
	defer srv.Close()

	cfg.Server = srv.URL
	rep := newHostCollector().Collect(context.Background())
	nextInterval, err := sendReport(context.Background(), srv.Client(), cfg, rep)
	if err != nil {
		t.Fatalf("sendReport failed: %v", err)
	}
	if gotAuth != "Bearer tok-123" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	if nextInterval != 45 || gotPayload.AgentVersion == "" {
		t.Fatalf("unexpected response/payload: next=%d payload=%+v", nextInterval, gotPayload)
	}
}
