package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMihomoAnalyticsDeltaAndMultiHopChainFlow(t *testing.T) {
	dir := t.TempDir()
	paths := legacyStorage(dir)
	m := newMihomoManager(paths, nil, 9090)

	now := time.Now().Truncate(time.Minute)
	snap1 := MihomoConnectionsSnapshot{
		Running: true,
		Connections: []MihomoConnectionItem{
			{
				ID:          "conn-yt-1",
				Upload:      1000,
				Download:    10000,
				Rule:        "GEOSITE",
				RulePayload: "youtube",
				Chains:      []string{"香港 IEPL 01", "香港自动测速组", "媒体分流"},
				Metadata: MihomoConnectionMetadata{
					Host:          "rr3.googlevideo.com",
					SourceIP:      "192.168.10.21",
					DestinationIP: "142.250.199.78",
				},
			},
			{
				ID:          "conn-cn-1",
				Upload:      500,
				Download:    4000,
				Rule:        "GEOIP",
				RulePayload: "CN",
				Chains:      []string{"DIRECT"},
				Metadata: MihomoConnectionMetadata{
					Host:          "upos-sz.bilivideo.com",
					SourceIP:      "192.168.10.88",
					DestinationIP: "119.147.22.84",
				},
			},
		},
	}
	m.analytics.recordSnapshot(snap1, now)

	// Second snapshot 2s later: conn-yt-1 grows, conn-cn-1 closed, new conn-ai-1 opens.
	snap2 := MihomoConnectionsSnapshot{
		Running: true,
		Connections: []MihomoConnectionItem{
			{
				ID:          "conn-yt-1",
				Upload:      1500,
				Download:    30000,
				Rule:        "GEOSITE",
				RulePayload: "youtube",
				Chains:      []string{"香港 IEPL 01", "香港自动测速组", "媒体分流"},
				Metadata: MihomoConnectionMetadata{
					Host:          "rr3.googlevideo.com",
					SourceIP:      "192.168.10.21",
					DestinationIP: "142.250.199.78",
				},
			},
			{
				ID:          "conn-ai-1",
				Upload:      2000,
				Download:    6000,
				Rule:        "DOMAIN-SUFFIX",
				RulePayload: "openai.com",
				Chains:      []string{"新加坡狮城 02", "AI 专线"},
				Metadata: MihomoConnectionMetadata{
					Host:          "api.openai.com",
					SourceIP:      "192.168.10.21",
					DestinationIP: "104.18.7.192",
				},
			},
		},
	}
	m.analytics.recordSnapshot(snap2, now.Add(2*time.Second))

	res := m.queryAnalyticsAt("24h", "", false, now.Add(2*time.Second))
	if res.Summary.UploadTotal != 4000 {
		t.Fatalf("unexpected UploadTotal: got %d want 4000", res.Summary.UploadTotal)
	}
	if res.Summary.DownloadTotal != 40000 {
		t.Fatalf("unexpected DownloadTotal: got %d want 40000", res.Summary.DownloadTotal)
	}
	if res.Summary.Connections != 3 {
		t.Fatalf("unexpected Connections count: got %d want 3", res.Summary.Connections)
	}
	if res.Summary.DirectBytes != 4500 || res.Summary.ProxyBytes != 39500 {
		t.Fatalf("unexpected split: proxy=%d direct=%d", res.Summary.ProxyBytes, res.Summary.DirectBytes)
	}
	if res.Summary.PeakRxRate <= 0 {
		t.Fatalf("expected positive PeakRxRate, got %d", res.Summary.PeakRxRate)
	}
	if res.ChainFlow.MaxLayer != 3 {
		t.Fatalf("expected 3-hop chain flow MaxLayer=3, got %d", res.ChainFlow.MaxLayer)
	}
	if len(res.ChainFlow.Rules) != 3 {
		t.Fatalf("expected 3 chain rules, got %d", len(res.ChainFlow.Rules))
	}

	// Verify GEOSITE,youtube path reversed properly: Rule -> 媒体分流 -> 香港自动测速组 -> 香港 IEPL 01
	var ytPath string
	for _, rm := range res.ChainFlow.Rules {
		if rm.Key == "GEOSITE,youtube" {
			ytPath = rm.PathText
			break
		}
	}
	if want := "GEOSITE,youtube → 媒体分流 → 香港自动测速组 → 香港 IEPL 01"; ytPath != want {
		t.Fatalf("unexpected youtube chain path: got %q want %q", ytPath, want)
	}

	// Verify ruleFilter narrows domains and regions while preserving full ChainFlow
	filtered := m.queryAnalyticsAt("24h", "DOMAIN-SUFFIX,openai.com", false, now.Add(2*time.Second))
	if len(filtered.Domains) != 1 || filtered.Domains[0].Name != "api.openai.com" {
		t.Fatalf("unexpected filtered domains: %+v", filtered.Domains)
	}
	if len(filtered.ChainFlow.Rules) != 3 {
		t.Fatalf("expected full chain flow rules even under filter, got %d", len(filtered.ChainFlow.Rules))
	}
	if len(filtered.Regions) == 0 {
		t.Fatalf("expected non-empty IP region summary")
	}

	// Verify gzip persistence & reload + retention pruning
	oldTime := now.Add(-8 * 24 * time.Hour)
	m.analytics.mu.Lock()
	m.analytics.slots[oldTime.Unix()/900] = &mihomoAnalyticsBucket{Upload: 99999, Download: 99999, Connections: 10}
	m.analytics.dirty = true
	m.analytics.mu.Unlock()

	if err := m.analytics.saveIfDirty(true); err != nil {
		t.Fatalf("saveIfDirty failed: %v", err)
	}

	reloaded := newMihomoManager(paths, nil, 9090)
	after := reloaded.queryAnalyticsAt("7d", "", false, now.Add(2*time.Second))
	if after.Summary.DownloadTotal != 40000 {
		t.Fatalf("reloaded DownloadTotal mismatch (or expired slot wasn't pruned): got %d want 40000", after.Summary.DownloadTotal)
	}
}

func TestMihomoAnalyticsZeroRulesAndHTTPEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/rules" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rules": []mihomoControllerRule{
					{Type: "GEOSITE", Payload: "youtube", Proxy: "媒体分流"},
					{Type: "DOMAIN-SUFFIX", Payload: "unused.example", Proxy: "节点选择"},
				},
			})
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()

	a, h := testAdmin(t)
	cookie := loginForTest(t, h)
	a.mihomo.mu.Lock()
	a.mihomo.running = true
	a.mihomo.ctrlBaseURL = srv.URL
	a.mihomo.ctrlSecret = "test"
	a.mihomo.mu.Unlock()

	a.mihomo.analytics.recordSnapshot(MihomoConnectionsSnapshot{
		Running: true,
		Connections: []MihomoConnectionItem{{
			ID: "c1", Upload: 100, Download: 500, Rule: "GEOSITE", RulePayload: "youtube",
			Chains: []string{"HK-01", "媒体分流"},
			Metadata: MihomoConnectionMetadata{Host: "youtube.com", SourceIP: "192.168.1.5", DestinationIP: "8.8.8.8"},
		}},
	}, time.Now())

	rec := adminRequest(h, "GET", "/api/mihomo/analytics?range=30m&include_zero=1", nil, cookie, "")
	if rec.Code != 200 {
		t.Fatalf("GET analytics failed: %d %s", rec.Code, rec.Body.String())
	}
	var payload mihomoAnalyticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode analytics: %v", err)
	}
	if len(payload.Trend) != 30 {
		t.Fatalf("expected 30 trend buckets for 30m, got %d", len(payload.Trend))
	}
	foundZero := false
	for _, r := range payload.ChainFlow.Rules {
		if r.Key == "DOMAIN-SUFFIX,unused.example" && r.IsZero {
			foundZero = true
			break
		}
	}
	if !foundZero {
		t.Fatalf("expected zero-traffic rule appended from /rules, got %+v", payload.ChainFlow.Rules)
	}

	delRec := adminRequest(h, "DELETE", "/api/mihomo/analytics", map[string]any{}, cookie, "")
	if delRec.Code != 200 {
		t.Fatalf("DELETE analytics failed: %d %s", delRec.Code, delRec.Body.String())
	}
	cleared := a.mihomo.QueryAnalytics("24h", "", false)
	if cleared.Summary.TotalBytes != 0 || cleared.Summary.Connections != 0 {
		t.Fatalf("expected cleared analytics, got %+v", cleared.Summary)
	}
}
