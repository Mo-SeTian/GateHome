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
	todayKey := t3.Add(5*time.Second).Local().Format("2006-01-02")
	if ds, ok := v.Daily[todayKey]; !ok || ds.BootCount != 2 || ds.OnlineSeconds < 45 {
		t.Fatalf("expected daily history for %s in view.Daily, got %+v", todayKey, v.Daily)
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

func TestHostMonitorFastStartupAndGracefulOffline(t *testing.T) {
	a, h := testAdmin(t)
	cookie := loginForTest(t, h)

	createResp := adminRequest(h, "POST", "/api/wol/devices", map[string]any{
		"name":            "书房主机",
		"icon":            "desktop",
		"mac":             "AA:BB:CC:DD:EE:77",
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
	dev := created.Device

	baseBoot := time.Date(2026, 12, 4, 12, 21, 0, 0, time.UTC) // 20:21 UTC+8
	tOffline := baseBoot.Add(2*time.Hour + 51*time.Minute)       // 23:12 UTC+8 (171 min = 10260s)
	tResume := tOffline.Add(2 * time.Minute)                     // 23:14 UTC+8 (uptime 10380s)
	tTick := tResume.Add(30 * time.Second)                       // 23:14:30 UTC+8 (uptime 10410s)

	// Session 1 starts at baseBoot
	rep1 := HostAgentReport{
		Hostname:      "DESKTOP-WIN",
		OS:            "Windows 11 专业版",
		BootTime:      baseBoot.Format(time.RFC3339),
		UptimeSeconds: 60,
		CPU:           HostCPUStats{Usage: 12},
		RAM:           HostRAMStats{UsedGB: 8, TotalGB: 32, Usage: 25},
	}
	if changed, online := a.hostMonitor.RecordAgentReport(dev, rep1, baseBoot.Add(time.Minute)); !changed || !online {
		t.Fatalf("expected initial online transition, got changed=%v online=%v", changed, online)
	}

	// Steady heartbeat just before shutdown
	repBeforeOff := rep1
	repBeforeOff.UptimeSeconds = int64(tOffline.Sub(baseBoot).Seconds())
	a.hostMonitor.RecordAgentReport(dev, repBeforeOff, tOffline)

	// Graceful offline event via HTTP endpoint transitions host offline immediately
	offBody, _ := json.Marshal(HostAgentReport{Event: "offline", AgentVersion: "v1.2.1-beta.19"})
	offReq := httptest.NewRequest(http.MethodPost, "/api/agent/report", bytes.NewReader(offBody))
	offReq.Header.Set("Content-Type", "application/json")
	offReq.Header.Set("Authorization", "Bearer "+dev.AgentToken)
	offRec := httptest.NewRecorder()
	h.ServeHTTP(offRec, offReq)
	if offRec.Code != 200 {
		t.Fatalf("expected 200 on offline event, got %d %s", offRec.Code, offRec.Body.String())
	}

	// Verify closed session via direct RecordAgentOffline on a controlled timestamp as well
	viewsOff, _ := a.hostMonitor.BuildTelemetry([]WOLDevice{dev}, time.Now().UTC())
	if viewsOff[dev.ID].Online || viewsOff[dev.ID].State != "offline" {
		t.Fatalf("expected host offline after offline event, got %+v", viewsOff[dev.ID])
	}

	// Test deterministic timeline for Fast Startup resume on a fresh record
	dev2 := dev
	dev2.ID = "win-fast-startup"
	for ts := baseBoot.Add(time.Minute); !ts.After(tOffline); ts = ts.Add(time.Minute) {
		rep := rep1
		rep.UptimeSeconds = int64(ts.Sub(baseBoot).Seconds())
		a.hostMonitor.RecordAgentReport(dev2, rep, ts)
	}
	if offChanged := a.hostMonitor.RecordAgentOffline(dev2, tOffline); !offChanged {
		t.Fatalf("expected RecordAgentOffline to report change")
	}

	// PC wakes up via Windows Fast Startup at 23:14 still reporting old GetTickCount64 BootTime (20:21)
	repResume := rep1
	repResume.UptimeSeconds = int64(tResume.Sub(baseBoot).Seconds()) // 10380s (2h 53m)
	changed, becameOnline := a.hostMonitor.RecordAgentReport(dev2, repResume, tResume)
	if !changed || !becameOnline {
		t.Fatalf("expected wake transition online, got changed=%v becameOnline=%v", changed, becameOnline)
	}

	viewsResume, _ := a.hostMonitor.BuildTelemetry([]WOLDevice{dev2}, tTick)
	v := viewsResume[dev2.ID]
	if v.BootTime != tResume.Format(time.RFC3339) {
		t.Fatalf("expected BootTime=%s (session start), got %s", tResume.Format(time.RFC3339), v.BootTime)
	}
	if v.UptimeSeconds != 30 {
		t.Fatalf("expected UptimeSeconds=30 (since resume), got %d", v.UptimeSeconds)
	}
	if len(v.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d: %+v", len(v.Sessions), v.Sessions)
	}
	if !v.Sessions[0].Running || !v.Sessions[0].StartedAt.Equal(tResume) || v.Sessions[0].DurationSec != 30 {
		t.Fatalf("expected session[0] started at %s with duration 30s, got %+v", tResume, v.Sessions[0])
	}
	if v.Sessions[1].Running || !v.Sessions[1].EndedAt.Equal(tOffline) {
		t.Fatalf("expected closed session[1] ended at %s, got %+v", tOffline, v.Sessions[1])
	}

	// Next heartbeat at 23:14:30 with same stale Fast Startup BootTime must NOT create a 3rd session or jump uptime to 10410s
	repTick := rep1
	repTick.UptimeSeconds = int64(tTick.Sub(baseBoot).Seconds()) // 10410s
	changedTick, _ := a.hostMonitor.RecordAgentReport(dev2, repTick, tTick)
	if changedTick {
		t.Fatalf("did not expect power transition on next Fast Startup heartbeat")
	}
	viewsTick, _ := a.hostMonitor.BuildTelemetry([]WOLDevice{dev2}, tTick)
	vt := viewsTick[dev2.ID]
	if len(vt.Sessions) != 2 || vt.UptimeSeconds != 30 || vt.Sessions[0].DurationSec != 30 {
		t.Fatalf("expected steady session after heartbeat, got sessions=%d uptime=%d dur=%d", len(vt.Sessions), vt.UptimeSeconds, vt.Sessions[0].DurationSec)
	}
}

func TestHostMonitorHistoryRollupsQueryAndExport(t *testing.T) {
	a, h := testAdmin(t)
	cookie := loginForTest(t, h)

	createResp := adminRequest(h, "POST", "/api/wol/devices", map[string]any{
		"name":            "书房主机 History",
		"icon":            "desktop",
		"mac":             "AA:BB:CC:DD:EE:66",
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
	dev := created.Device

	now := time.Now().UTC().Truncate(time.Minute)
	yesterday := now.Add(-24 * time.Hour)
	// Simulate cross-day session starting yesterday night and continuing into today
	dayStartLocal := time.Date(now.Local().Year(), now.Local().Month(), now.Local().Day(), 0, 0, 0, 0, now.Local().Location())
	crossStart := dayStartLocal.Add(-90 * time.Minute).UTC()
	crossEnd := dayStartLocal.Add(45 * time.Minute).UTC()

	dev.LastWokenAt = crossStart.Add(-30 * time.Second).Format(time.RFC3339)
	a.hostMonitor.RecordAgentReport(dev, HostAgentReport{
		Hostname:      "HIST-PC",
		OS:            "Windows 11 Pro",
		BootTime:      crossStart.Format(time.RFC3339),
		UptimeSeconds: 60,
		CPU:           HostCPUStats{Usage: 20, TempC: 52},
		GPU:           HostGPUStats{Usage: 40, TempC: 48, PowerW: 110},
		RAM:           HostRAMStats{UsedGB: 16, TotalGB: 32, Usage: 50},
		Net:           HostNetStats{RxMBps: 12.5, TxMBps: 2.0},
	}, crossStart.Add(time.Minute))

	// Same 5-minute bucket higher spike to verify bucket max tracking
	a.hostMonitor.RecordAgentReport(dev, HostAgentReport{
		Hostname:      "HIST-PC",
		OS:            "Windows 11 Pro",
		BootTime:      crossStart.Format(time.RFC3339),
		UptimeSeconds: 120,
		CPU:           HostCPUStats{Usage: 80, TempC: 72},
		GPU:           HostGPUStats{Usage: 90, TempC: 66, PowerW: 230},
		RAM:           HostRAMStats{UsedGB: 20, TotalGB: 32, Usage: 62.5},
		Net:           HostNetStats{RxMBps: 24.0, TxMBps: 4.0},
	}, crossStart.Add(2*time.Minute))

	a.hostMonitor.RecordAgentOffline(dev, crossEnd)

	// Start a second session today (agent auto-start, not WOL)
	dev.LastWokenAt = ""
	todaySessStart := dayStartLocal.Add(3 * time.Hour).UTC()
	a.hostMonitor.RecordAgentReport(dev, HostAgentReport{
		Hostname:      "HIST-PC",
		OS:            "Windows 11 Pro",
		BootTime:      todaySessStart.Format(time.RFC3339),
		UptimeSeconds: 30,
		CPU:           HostCPUStats{Usage: 35, TempC: 55},
		GPU:           HostGPUStats{Usage: 25, TempC: 44, PowerW: 85},
		RAM:           HostRAMStats{UsedGB: 14, TotalGB: 32, Usage: 43.8},
		Net:           HostNetStats{RxMBps: 5.0, TxMBps: 1.0},
	}, todaySessStart.Add(30*time.Second))

	// Seed previous-period daily stat so comparison triggers
	a.hostMonitor.mu.Lock()
	rec := a.hostMonitor.records[dev.ID]
	prevKey := yesterday.Local().AddDate(0, 0, -10).Format("2006-01-02")
	rec.Daily[prevKey] = HostDailyStat{Date: prevKey, OnlineSeconds: 3600, BootCount: 1, WOLBoots: 1}
	a.hostMonitor.mu.Unlock()

	todayKey := now.Local().Format("2006-01-02")

	// Query 7d history with single-day drilldown on today -> should clip cross-day session at 00:00
	histResp := adminRequest(h, "GET", "/api/wol/hosts/"+dev.ID+"/history?range=7d&date="+todayKey+"&page=1&page_size=1", nil, cookie, "")
	if histResp.Code != 200 {
		t.Fatalf("history query failed: %d %s", histResp.Code, histResp.Body.String())
	}
	var hist HostHistoryResponse
	if err := json.Unmarshal(histResp.Body.Bytes(), &hist); err != nil {
		t.Fatal(err)
	}
	if len(hist.Daily) != 7 {
		t.Fatalf("expected 7 daily entries, got %d", len(hist.Daily))
	}
	if hist.Sessions.Total != 2 || len(hist.Sessions.Items) != 1 {
		t.Fatalf("expected total=2 page_size=1, got total=%d items=%d", hist.Sessions.Total, len(hist.Sessions.Items))
	}
	if len(hist.DaySegments) < 2 {
		t.Fatalf("expected >=2 day segments on %s, got %+v", todayKey, hist.DaySegments)
	}
	if !hist.DaySegments[0].ClippedStart || hist.DaySegments[0].StartMin != 0 {
		t.Fatalf("expected first segment clipped at 00:00, got %+v", hist.DaySegments[0])
	}

	// Source filter: wol only
	wolResp := adminRequest(h, "GET", "/api/wol/hosts/"+dev.ID+"/history?range=30d&source=wol", nil, cookie, "")
	if wolResp.Code != 200 {
		t.Fatalf("wol filter failed: %d", wolResp.Code)
	}
	var wolHist HostHistoryResponse
	if err := json.Unmarshal(wolResp.Body.Bytes(), &wolHist); err != nil {
		t.Fatal(err)
	}
	if wolHist.Sessions.Total != 1 || wolHist.Sessions.Items[0].Source != "wol" {
		t.Fatalf("expected 1 wol session, got %+v", wolHist.Sessions)
	}
	if wolHist.Sessions.Items[0].MaxCPU < 80 || wolHist.Sessions.Items[0].MaxGPU < 90 {
		t.Fatalf("expected session peak metrics recorded, got %+v", wolHist.Sessions.Items[0])
	}

	// Year range returns 12 monthly items
	yearResp := adminRequest(h, "GET", "/api/wol/hosts/"+dev.ID+"/history?range=year", nil, cookie, "")
	if yearResp.Code != 200 {
		t.Fatalf("year query failed: %d", yearResp.Code)
	}
	var yearHist HostHistoryResponse
	if err := json.Unmarshal(yearResp.Body.Bytes(), &yearHist); err != nil {
		t.Fatal(err)
	}
	if len(yearHist.Monthly) != 12 {
		t.Fatalf("expected 12 monthly items, got %d", len(yearHist.Monthly))
	}

	// CSV export
	csvResp := adminRequest(h, "GET", "/api/wol/hosts/"+dev.ID+"/history/export?range=7d", nil, cookie, "")
	if csvResp.Code != 200 || !strings.Contains(csvResp.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("unexpected csv export response: %d ct=%s", csvResp.Code, csvResp.Header().Get("Content-Type"))
	}
	if !strings.Contains(csvResp.Body.String(), "每日汇总") || !strings.Contains(csvResp.Body.String(), "开关机记录") {
		t.Fatalf("expected csv sections in export, got %q", csvResp.Body.String())
	}

	// Unknown host returns 404
	if notFound := adminRequest(h, "GET", "/api/wol/hosts/nonexistent/history", nil, cookie, ""); notFound.Code != 404 {
		t.Fatalf("expected 404 for unknown host, got %d", notFound.Code)
	}
}
