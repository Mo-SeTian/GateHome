package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHostMonitorStoreTransitionsAndPersistence(t *testing.T) {
	a, _ := testAdmin(t)
	now := time.Now().UTC().Truncate(time.Second)

	dev := WOLDevice{
		ID:             "win-main",
		Name:           "书房主力 PC",
		MAC:            "AA:BB:CC:DD:EE:88",
		MonitorMode:    "agent",
		ReportInterval: 30,
		LastWokenAt:    now.Add(-2 * time.Minute).Format(time.RFC3339),
	}

	// First heartbeat right after WOL wake -> online, boot attributed to WOL
	rep1 := HostAgentReport{
		Hostname:      "STUDY-PC",
		OS:            "Windows 11 Pro",
		AgentVersion:  "gatehome-agent v1.0.0",
		BootTime:      now.Add(-45 * time.Second).Format(time.RFC3339),
		UptimeSeconds: 45,
		CPU:           HostCPUStats{Model: "Ryzen 7 7800X3D", Cores: 8, Threads: 16, Usage: 22.5, FreqGHz: 4.65},
		GPU:           HostGPUStats{Model: "RTX 4080 SUPER", Usage: 35, VRAMUsedGB: 5.2, VRAMTotalGB: 16, TempC: 48, PowerW: 112},
		RAM:           HostRAMStats{UsedGB: 16, TotalGB: 32, Usage: 50},
		Disks:         []HostDiskStats{{Label: "系统盘 C:", Mount: "C:", UsedGB: 180, TotalGB: 270, Usage: 66.7}},
		Net:           HostNetStats{RxMBps: 4.5, TxMBps: 1.1},
	}

	changed, becameOnline := a.hostMonitor.RecordAgentReport(dev, rep1, now)
	if !changed || !becameOnline {
		t.Fatalf("expected initial transition online, got changed=%v becameOnline=%v", changed, becameOnline)
	}

	// Second heartbeat 30s later -> accumulates online seconds without incrementing boot count
	t2 := now.Add(30 * time.Second)
	rep2 := rep1
	rep2.UptimeSeconds = 75
	changed2, _ := a.hostMonitor.RecordAgentReport(dev, rep2, t2)
	if changed2 {
		t.Fatalf("did not expect power transition on steady heartbeat")
	}

	// Reboot (boot time shifts > 90s) -> increments boot count and starts new session
	t3 := now.Add(65 * time.Second)
	rep3 := rep1
	rep3.BootTime = t3.Add(-15 * time.Second).Format(time.RFC3339)
	rep3.UptimeSeconds = 15
	dev.LastWokenAt = "" // second boot was manual/local
	a.hostMonitor.RecordAgentReport(dev, rep3, t3)

	views, _ := a.hostMonitor.BuildTelemetry([]WOLDevice{dev}, t3.Add(5*time.Second))
	v := views[dev.ID]
	if !v.Online || v.State != "online" || v.TodayBoots != 2 {
		t.Fatalf("unexpected telemetry view: online=%v state=%s boots=%d", v.Online, v.State, v.TodayBoots)
	}
	if v.TodayOnlineSec < 45 {
		t.Fatalf("expected accumulated today_online_sec >= 45, got %d", v.TodayOnlineSec)
	}
	if len(v.Sessions) != 2 || v.Sessions[1].Via != "经 GateHome WOL 唤醒开机" || v.Sessions[0].Via != "Windows 小软件 · 开机自动汇报" {
		t.Fatalf("unexpected sessions attribution: %+v", v.Sessions)
	}
	if len(v.Bars7d) != 7 || len(v.Bars30d) != 30 || len(v.Samples) != 3 {
		t.Fatalf("unexpected chart lengths: 7d=%d 30d=%d samples=%d", len(v.Bars7d), len(v.Bars30d), len(v.Samples))
	}

	// Timeout transitions host offline
	tTimeout := t3.Add(3 * time.Minute)
	viewsAfter, transitions := a.hostMonitor.BuildTelemetry([]WOLDevice{dev}, tTimeout)
	if viewsAfter[dev.ID].Online || viewsAfter[dev.ID].State != "offline" || len(transitions) != 1 || transitions[0].Online {
		t.Fatalf("expected timeout transition offline: view=%+v transitions=%+v", viewsAfter[dev.ID], transitions)
	}

	// Reload persisted history from disk in fresh store instance
	reloaded := newHostMonitorStore(a.store)
	viewsReloaded, _ := reloaded.BuildTelemetry([]WOLDevice{dev}, tTimeout)
	if viewsReloaded[dev.ID].TodayBoots != 2 || len(viewsReloaded[dev.ID].Sessions) != 2 {
		t.Fatalf("expected persisted boot count/sessions across reload, got %+v", viewsReloaded[dev.ID])
	}
}

func TestAgentHTTPReportTokenRotateAndInstallScript(t *testing.T) {
	_, h := testAdmin(t)
	cookie := loginForTest(t, h)

	// Create Windows host
	createResp := adminRequest(h, "POST", "/api/wol/devices", map[string]any{
		"name":            "客厅 HTPC",
		"icon":            "desktop",
		"mac":             "AA:BB:CC:DD:EE:99",
		"monitor_mode":    "agent",
		"report_interval": 30,
		"notify_power":    true,
	}, cookie, "")
	if createResp.Code != 200 {
		t.Fatalf("create failed: %d %s", createResp.Code, createResp.Body.String())
	}
	var created struct {
		Device WOLDevice `json:"device"`
	}
	if err := json.Unmarshal(createResp.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Device.AgentToken, "gh_ag_") {
		t.Fatalf("expected generated agent token, got %q", created.Device.AgentToken)
	}

	postReport := func(token string, body HostAgentReport) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/agent/report", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	sampleRep := HostAgentReport{
		Hostname:      "HTPC-WIN",
		OS:            "Windows 11 Home",
		UptimeSeconds: 300,
		CPU:           HostCPUStats{Model: "Intel Core i5-13400", Cores: 10, Threads: 16, Usage: 18.4},
		RAM:           HostRAMStats{UsedGB: 10.2, TotalGB: 32, Usage: 31.9},
	}

	// Missing or invalid token -> 401
	if rec := postReport("", sampleRep); rec.Code != 401 {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
	if rec := postReport("wrong-token", sampleRep); rec.Code != 401 {
		t.Fatalf("expected 401 with wrong token, got %d", rec.Code)
	}

	// Valid token -> 200
	if rec := postReport(created.Device.AgentToken, sampleRep); rec.Code != 200 {
		t.Fatalf("expected 200 with valid token, got %d %s", rec.Code, rec.Body.String())
	}

	// Telemetry endpoint returns reported hardware & stats
	teleResp := adminRequest(h, "GET", "/api/wol/hosts/telemetry", nil, cookie, "")
	if teleResp.Code != 200 || !strings.Contains(teleResp.Body.String(), "Intel Core i5-13400") {
		t.Fatalf("expected CPU telemetry in response, got %d %s", teleResp.Code, teleResp.Body.String())
	}

	// Install script endpoints (admin cookie & token auth) + validation check
	psResp := adminRequest(h, "GET", "/api/wol/devices/"+created.Device.ID+"/agent-install.ps1?server=https://gate.example.com:18443", nil, cookie, "")
	if psResp.Code != 200 || !strings.Contains(psResp.Body.String(), created.Device.AgentToken) || !strings.Contains(psResp.Body.String(), "https://gate.example.com:18443") {
		t.Fatalf("unexpected ps1 response: %d %s", psResp.Code, psResp.Body.String())
	}
	badPsResp := adminRequest(h, "GET", "/api/wol/devices/"+created.Device.ID+"/agent-install.ps1?server=ftp://bad.example.com", nil, cookie, "")
	if badPsResp.Code != 400 {
		t.Fatalf("expected 400 for invalid server url, got %d", badPsResp.Code)
	}

	// Token rotation invalidates old token and activates new token
	rotResp := adminRequest(h, "POST", "/api/wol/devices/"+created.Device.ID+"/agent-token", nil, cookie, "")
	if rotResp.Code != 200 {
		t.Fatalf("rotate token failed: %d %s", rotResp.Code, rotResp.Body.String())
	}
	var rot struct {
		Token string `json:"agent_token"`
	}
	if err := json.Unmarshal(rotResp.Body.Bytes(), &rot); err != nil || rot.Token == "" || rot.Token == created.Device.AgentToken {
		t.Fatalf("expected new token on rotate, got %s", rotResp.Body.String())
	}
	if rec := postReport(created.Device.AgentToken, sampleRep); rec.Code != 401 {
		t.Fatalf("expected old token to be rejected after rotation, got %d", rec.Code)
	}
	if rec := postReport(rot.Token, sampleRep); rec.Code != 200 {
		t.Fatalf("expected rotated token to work, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAgentBinaryAutoFetchAndCache(t *testing.T) {
	a, h := testAdmin(t)
	cookie := loginForTest(t, h)

	fakePE := []byte("MZ\x90\x00FAKE_WINDOWS_AGENT_BINARY")
	var hits int
	relSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if !strings.HasSuffix(r.URL.Path, "/gatehome-agent-windows-amd64.exe") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fakePE)
	}))
	defer relSrv.Close()

	prevBase := windowsAgentReleaseBase
	windowsAgentReleaseBase = relSrv.URL
	defer func() { windowsAgentReleaseBase = prevBase }()

	// First request downloads from release server and caches locally in store data dir
	dlResp := adminRequest(h, "GET", "/api/wol/agent/download", nil, cookie, "")
	if dlResp.Code != 200 || dlResp.Body.String() != string(fakePE) {
		t.Fatalf("expected auto-fetched binary, got %d %q", dlResp.Code, dlResp.Body.String())
	}
	if hits != 1 {
		t.Fatalf("expected 1 remote download hit, got %d", hits)
	}

	// Second request serves from local cache without hitting remote again
	dlResp2 := adminRequest(h, "GET", "/api/wol/agent/download", nil, cookie, "")
	if dlResp2.Code != 200 || dlResp2.Body.String() != string(fakePE) {
		t.Fatalf("expected cached binary on second download, got %d", dlResp2.Code)
	}
	if hits != 1 {
		t.Fatalf("expected cache hit with no extra remote fetches, got %d", hits)
	}
	if p, ok := a.findWindowsAgentBinaryPath(); !ok || p == "" {
		t.Fatal("expected cached binary path in store")
	}
}
