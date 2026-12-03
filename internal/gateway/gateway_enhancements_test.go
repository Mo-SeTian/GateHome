package gateway

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"strings"
	"testing"
	"time"
)

func TestGatewayEnhancementsProxyCapabilities(t *testing.T) {
	var seenHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHost = r.Host
		w.Header().Set("X-Frame-Options", "DENY")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("proxied"))
	}))
	defer upstream.Close()

	cfg := DefaultConfig()
	route := Route{
		ID:                           "r-enhanced",
		GroupID:                      "default",
		Name:                         "Enhanced App",
		Host:                         "app.example.com",
		Upstream:                     upstream.URL,
		UpstreamHost:                 "backend.internal:9000",
		RedirectHTTPS:                true,
		StreamingMode:                true,
		ResponseHeaderTimeoutSeconds: 180,
		AllowIframe:                  true,
		Enabled:                      true,
		TLS:                          true,
	}
	cfg.Routes = []Route{route}
	if err := Validate(cfg); err != nil {
		t.Fatalf("valid enhanced route failed validation: %v", err)
	}

	p := NewProxy(cfg, nil)

	// 1. Plain HTTP request on a TLS+RedirectHTTPS route gets 308 redirect to configured HTTPS port.
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "http://app.example.com/chat?stream=1", nil))
	if rec.Code != http.StatusPermanentRedirect {
		t.Fatalf("expected 308 redirect, got HTTP %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "https://app.example.com:18443/chat?stream=1" {
		t.Fatalf("unexpected redirect Location: %q", got)
	}

	// 2. HTTPS request strips X-Frame-Options, sets custom UpstreamHost, configures FlushInterval & timeout.
	routes, _ := p.routes.Load().(map[string]proxyRoute)
	entry := routes["default/app.example.com"]
	rp := entry.handler.(*httputil.ReverseProxy)
	if rp.FlushInterval != -1 {
		t.Fatalf("expected FlushInterval=-1 in streaming mode, got %v", rp.FlushInterval)
	}
	if tr := rp.Transport.(*http.Transport); tr.ResponseHeaderTimeout != 180*time.Second {
		t.Fatalf("expected ResponseHeaderTimeout=180s, got %v", tr.ResponseHeaderTimeout)
	}

	httpsReq := httptest.NewRequest("GET", "https://app.example.com/chat", nil)
	httpsReq.TLS = &tls.ConnectionState{}
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, httpsReq)
	if rec.Code != http.StatusOK || rec.Body.String() != "proxied" {
		t.Fatalf("expected 200 proxied response, got HTTP %d %q", rec.Code, rec.Body.String())
	}
	if seenHost != "backend.internal:9000" {
		t.Fatalf("expected custom upstream Host, got %q", seenHost)
	}
	if xfo := rec.Header().Get("X-Frame-Options"); xfo != "" {
		t.Fatalf("expected X-Frame-Options stripped, got %q", xfo)
	}

	// 3. Invalid timeout / host / MAC rejected in Validate.
	bad := route
	bad.ResponseHeaderTimeoutSeconds = 2
	cfg.Routes = []Route{bad}
	if err := Validate(cfg); err == nil {
		t.Fatal("expected error for timeout < 5s")
	}
	bad = route
	bad.WOLMAC = "not-a-mac"
	cfg.Routes = []Route{bad}
	if err := Validate(cfg); err == nil {
		t.Fatal("expected error for invalid WOL MAC")
	}
	for _, invalidBroadcast := range []string{"8.8.8.8", "wake.example.com:9", "192.168.1.255:99999"} {
		bad = route
		bad.WOLBroadcast = invalidBroadcast
		cfg.Routes = []Route{bad}
		if err := Validate(cfg); err == nil {
			t.Fatalf("expected error for invalid WOL broadcast %q", invalidBroadcast)
		}
	}
}

func TestGatewayEnhancementsWOLAndDiagnose(t *testing.T) {
	packet, err := buildWOLMagicPacket("aa:bb:cc:dd:ee:ff")
	if err != nil || len(packet) != 102 {
		t.Fatalf("expected 102-byte magic packet, err=%v len=%d", err, len(packet))
	}
	for i := 0; i < 6; i++ {
		if packet[i] != 0xFF {
			t.Fatalf("expected 0xFF header at byte %d", i)
		}
	}
	wantMAC := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}
	for rep := 0; rep < 16; rep++ {
		offset := 6 + rep*6
		for b := 0; b < 6; b++ {
			if packet[offset+b] != wantMAC[b] {
				t.Fatalf("magic packet mismatch at repetition %d byte %d", rep, b)
			}
		}
	}

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("udp listen failed: %v", err)
	}
	defer pc.Close()

	selfSigned := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer selfSigned.Close()

	a, h := testAdmin(t)
	cookie := loginForTest(t, h)

	cfg := DefaultConfig()
	cfg.Routes = []Route{
		{
			ID:           "pve-node",
			GroupID:      "default",
			Name:         "PVE",
			Host:         "pve.example.com",
			Upstream:     selfSigned.URL,
			Enabled:      true,
			TLS:          true,
			WOLMAC:       "AA:BB:CC:DD:EE:FF",
			WOLBroadcast: pc.LocalAddr().String(),
		},
	}
	if err := a.store.Update(cfg, nil, a.store.Snapshot().Revision); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	// WOL endpoint sends magic packet to configured broadcast UDP address.
	received := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 256)
		_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := pc.ReadFrom(buf)
		if err == nil {
			received <- append([]byte{}, buf[:n]...)
		}
	}()

	wolResp := adminRequest(h, "POST", "/api/routes/pve-node/wol", nil, cookie, "")
	if wolResp.Code != 200 {
		t.Fatalf("expected 200 from WOL endpoint, got %d %s", wolResp.Code, wolResp.Body.String())
	}
	select {
	case got := <-received:
		if len(got) != 102 {
			t.Fatalf("expected 102 bytes delivered over UDP, got %d", len(got))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for UDP WOL magic packet")
	}

	// Diagnose endpoint returns 4 steps and suggests enabling insecure_skip_verify on self-signed HTTPS upstream.
	diagResp := adminRequest(h, "POST", "/api/routes/pve-node/diagnose", nil, cookie, "")
	if diagResp.Code != 200 {
		t.Fatalf("expected 200 from diagnose endpoint, got %d %s", diagResp.Code, diagResp.Body.String())
	}
	var diag routeDiagnoseResult
	if err := json.Unmarshal(diagResp.Body.Bytes(), &diag); err != nil {
		t.Fatalf("decode diagnose result: %v", err)
	}
	if len(diag.Steps) != 4 {
		t.Fatalf("expected 4 diagnostic steps, got %d", len(diag.Steps))
	}
	var upstreamStep routeDiagnoseStep
	for _, st := range diag.Steps {
		if st.ID == "upstream" {
			upstreamStep = st
		}
	}
	if upstreamStep.Status != "error" || !strings.Contains(upstreamStep.Suggestion, "忽略上游自签证书") {
		t.Fatalf("expected self-signed cert suggestion in upstream step, got %+v", upstreamStep)
	}
}

func TestGatewayEnhancementsQuietHoursDigestAndSnapshots(t *testing.T) {
	p := NotificationPolicy{
		QuietHoursEnabled: true,
		QuietStart:        "23:00",
		QuietEnd:          "08:00",
	}
	if !p.inQuietHours(time.Date(2026, 12, 3, 23, 30, 0, 0, time.Local)) {
		t.Fatal("expected 23:30 inside overnight quiet hours 23:00-08:00")
	}
	if !p.inQuietHours(time.Date(2026, 12, 4, 7, 59, 0, 0, time.Local)) {
		t.Fatal("expected 07:59 inside overnight quiet hours 23:00-08:00")
	}
	if p.inQuietHours(time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)) {
		t.Fatal("expected 12:00 outside quiet hours 23:00-08:00")
	}

	a, h := testAdmin(t)
	cookie := loginForTest(t, h)

	var webhookHits int
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits++
		w.WriteHeader(200)
	}))
	defer receiver.Close()

	// Configure Webhook + set quiet hours covering the full 24h range except 1 minute so now is inside quiet hours.
	rev := a.store.Snapshot().Revision
	if res := adminRequest(h, "PUT", "/api/notifications/webhook", map[string]any{
		"enabled":  true,
		"url":      receiver.URL,
		"events":   []string{"upstream"},
		"revision": rev,
	}, cookie, ""); res.Code != 200 {
		t.Fatalf("enable webhook: %d %s", res.Code, res.Body.String())
	}

	now := time.Now()
	outsideMin := now.Add(2 * time.Minute)
	startMin := now.Add(-10 * time.Minute).Format("15:04")
	endMin := outsideMin.Format("15:04")
	if res := adminRequest(h, "PUT", "/api/notifications/policy", map[string]any{
		"quiet_hours_enabled": true,
		"quiet_start":         startMin,
		"quiet_end":           endMin,
		"digest_enabled":      true,
		"digest_frequency":    "daily",
		"digest_time":         "09:00",
	}, cookie, ""); res.Code != 200 {
		t.Fatalf("save notification policy: %d %s", res.Code, res.Body.String())
	}

	// Regular alert queued during quiet hours must wait in Pending instead of delivering.
	a.observeAlert("route/demo", "upstream", "demo.example.com", true, "down", "up", now)
	if delivered := a.deliverWebhook(context.Background()); delivered || webhookHits != 0 || len(a.store.Snapshot().Alerts.Pending) != 1 {
		t.Fatalf("expected fault alert deferred during quiet hours, hits=%d pending=%d", webhookHits, len(a.store.Snapshot().Alerts.Pending))
	}

	// Manual digest send bypasses quiet hours even when queued behind a deferred fault alert.
	if res := adminRequest(h, "POST", "/api/notifications/digest/send", nil, cookie, ""); res.Code != 200 {
		t.Fatalf("manual digest failed: %d %s", res.Code, res.Body.String())
	}
	if failed := a.deliverWebhook(context.Background()); failed || webhookHits != 1 {
		t.Fatalf("expected digest delivered immediately during quiet hours despite head fault alert, failed=%v hits=%d", failed, webhookHits)
	}
	if pending := a.store.Snapshot().Alerts.Pending; len(pending) != 1 || pending[0].Type != "upstream" {
		t.Fatalf("expected deferred fault alert to remain pending during quiet hours, got %+v", pending)
	}
	if res := adminRequest(h, "PUT", "/api/notifications/policy", map[string]any{
		"quiet_hours_enabled": false,
		"quiet_start":         startMin,
		"quiet_end":           endMin,
		"digest_enabled":      true,
		"digest_frequency":    "daily",
		"digest_time":         "09:00",
	}, cookie, ""); res.Code != 200 {
		t.Fatalf("disable quiet hours failed: %d %s", res.Code, res.Body.String())
	}
	// Flush deferred fault alert now that quiet hours ended.
	for i := 0; i < 4 && len(a.store.Snapshot().Alerts.Pending) > 0; i++ {
		_ = a.deliverWebhook(context.Background())
	}
	if webhookHits != 2 || len(a.store.Snapshot().Alerts.Pending) != 0 {
		t.Fatalf("expected deferred fault alert flushed after quiet hours, hits=%d pending=%d", webhookHits, len(a.store.Snapshot().Alerts.Pending))
	}

	// Config snapshots: PUT /api/config saves snapshot, diff reports delta, rollback restores original route without wiping CloudflareToken.
	_ = a.store.UpdateAllCredentials(DefaultConfig(), nil, nil, nil, nil, newPtr("cf-secret-keep"), nil, nil, nil, a.store.Snapshot().Revision)
	cfg1 := a.store.Snapshot().Config
	authRoute := testRoute("first.example.com", "http://127.0.0.1:8080")
	authRoute.Auth = RouteAuthConfig{Enabled: true, Username: "alice", FailureLimit: 5, FreezeSeconds: 3600}
	cfg1.Routes = []Route{authRoute}
	if res := adminRequest(h, "PUT", "/api/config", map[string]any{
		"config":          cfg1,
		"route_passwords": map[string]string{routeKey(authRoute): "very-strong-password-123"},
		"revision":        a.store.Snapshot().Revision,
	}, cookie, ""); res.Code != 200 {
		t.Fatalf("first config save failed: %d %s", res.Code, res.Body.String())
	}
	cfg2 := a.store.Snapshot().Config
	cfg2.Routes = []Route{testRoute("second.example.com", "http://127.0.0.1:9090")}
	if res := adminRequest(h, "PUT", "/api/config", map[string]any{"config": cfg2, "revision": a.store.Snapshot().Revision}, cookie, ""); res.Code != 200 {
		t.Fatalf("second config save failed: %d %s", res.Code, res.Body.String())
	}

	snapResp := adminRequest(h, "GET", "/api/config/snapshots", nil, cookie, "")
	if snapResp.Code != 200 {
		t.Fatalf("list snapshots failed: %d %s", snapResp.Code, snapResp.Body.String())
	}
	var snaps []configSnapshotMeta
	if err := json.Unmarshal(snapResp.Body.Bytes(), &snaps); err != nil || len(snaps) < 2 {
		t.Fatalf("expected >=2 snapshots, err=%v snaps=%+v", err, snaps)
	}
	targetSnap := snaps[0] // State right before cfg2 (has first.example.com)

	diffResp := adminRequest(h, "GET", "/api/config/snapshots/"+targetSnap.ID+"/diff", nil, cookie, "")
	if diffResp.Code != 200 || !strings.Contains(diffResp.Body.String(), "first.example.com") {
		t.Fatalf("expected diff mentioning first.example.com, got %d %s", diffResp.Code, diffResp.Body.String())
	}

	rbResp := adminRequest(h, "POST", "/api/config/snapshots/"+targetSnap.ID+"/rollback", nil, cookie, "")
	if rbResp.Code != 200 {
		t.Fatalf("rollback failed: %d %s", rbResp.Code, rbResp.Body.String())
	}
	var rbBody struct {
		OK                    bool     `json:"ok"`
		MissingRoutePasswords []string `json:"missing_route_passwords"`
	}
	if err := json.Unmarshal(rbResp.Body.Bytes(), &rbBody); err != nil || !rbBody.OK || len(rbBody.MissingRoutePasswords) != 1 {
		t.Fatalf("expected missing_route_passwords warning for restored auth route, got %s", rbResp.Body.String())
	}
	restored := a.store.Snapshot()
	if len(restored.Config.Routes) != 1 || restored.Config.Routes[0].Host != "first.example.com" || restored.Config.Routes[0].Auth.Enabled {
		t.Fatalf("expected restored route first.example.com with auth paused when hash missing, got %+v", restored.Config.Routes)
	}
	if restored.CloudflareToken != "cf-secret-keep" {
		t.Fatalf("rollback must preserve existing credentials, got %q", restored.CloudflareToken)
	}
}

func TestWOLDevicesCRUDWakeStatusAndARPParser(t *testing.T) {
	// 1. Parse Linux /proc/net/arp and macOS arp -an output
	procARP := `IP address       HW type     Flags       HW address            Mask     Device
192.168.2.60     0x1         0x2         aa:bb:cc:dd:ee:01     *        eth0
192.168.2.99     0x1         0x0         00:00:00:00:00:00     *        eth0
8.8.8.8          0x1         0x2         11:22:33:44:55:66     *        eth0
`
	linuxRows := parseProcNetARP(procARP)
	if len(linuxRows) != 1 || linuxRows[0].IP != "192.168.2.60" || linuxRows[0].MAC != "AA:BB:CC:DD:EE:01" || linuxRows[0].Interface != "eth0" {
		t.Fatalf("unexpected Linux ARP parse result: %+v", linuxRows)
	}
	darwinARP := `? (192.168.2.61) at 0:11:22:33:44:5 on en0 ifscope [ethernet]
? (224.0.0.251) at 1:0:5e:0:0:fb on en0 ifscope permanent [ethernet]
`
	macRows := parseARPCommandOutput(darwinARP)
	if len(macRows) != 1 || macRows[0].IP != "192.168.2.61" || macRows[0].MAC != "00:11:22:33:44:05" {
		t.Fatalf("unexpected macOS ARP parse result: %+v", macRows)
	}

	// 2. TCP probe target & UDP receiver for standalone WOL CRUD + Wake + Status
	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("tcp listen failed: %v", err)
	}
	defer tcpLn.Close()
	go func() {
		for {
			c, err := tcpLn.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	tcpPort := tcpLn.Addr().(*net.TCPAddr).Port

	udpPC, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("udp listen failed: %v", err)
	}
	defer udpPC.Close()

	a, h := testAdmin(t)
	cookie := loginForTest(t, h)

	// Create
	createResp := adminRequest(h, "POST", "/api/wol/devices", map[string]any{
		"name":       "主力 PVE",
		"icon":       "server",
		"mac":        "aa:bb:cc:dd:ee:10",
		"broadcast":  udpPC.LocalAddr().String(),
		"ip":         "127.0.0.1",
		"probe_port": tcpPort,
		"notes":      "测试设备",
	}, cookie, "")
	if createResp.Code != 200 {
		t.Fatalf("create WOL device failed: %d %s", createResp.Code, createResp.Body.String())
	}
	var created struct {
		Device  WOLDevice   `json:"device"`
		Devices []WOLDevice `json:"devices"`
	}
	if err := json.Unmarshal(createResp.Body.Bytes(), &created); err != nil || created.Device.ID == "" || len(created.Devices) != 1 || created.Device.MAC != "AA:BB:CC:DD:EE:10" {
		t.Fatalf("unexpected create WOL response: %s", createResp.Body.String())
	}
	devID := created.Device.ID

	// Status should report online
	statusResp := adminRequest(h, "GET", "/api/wol/status", nil, cookie, "")
	if statusResp.Code != 200 || !strings.Contains(statusResp.Body.String(), `"state":"online"`) {
		t.Fatalf("expected online status, got %d %s", statusResp.Code, statusResp.Body.String())
	}

	// Update
	updResp := adminRequest(h, "PUT", "/api/wol/devices/"+devID, map[string]any{
		"name":       "主力 PVE 已改名",
		"icon":       "nas",
		"mac":        "AA-BB-CC-DD-EE-20",
		"broadcast":  udpPC.LocalAddr().String(),
		"ip":         "127.0.0.1",
		"probe_port": tcpPort,
	}, cookie, "")
	if updResp.Code != 200 || !strings.Contains(updResp.Body.String(), "AA:BB:CC:DD:EE:20") {
		t.Fatalf("update WOL device failed: %d %s", updResp.Code, updResp.Body.String())
	}

	// Wake
	received := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 256)
		_ = udpPC.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := udpPC.ReadFrom(buf)
		if err == nil {
			received <- append([]byte{}, buf[:n]...)
		}
	}()
	wakeResp := adminRequest(h, "POST", "/api/wol/devices/"+devID+"/wake", nil, cookie, "")
	if wakeResp.Code != 200 || !strings.Contains(wakeResp.Body.String(), "last_woken_at") {
		t.Fatalf("wake WOL device failed: %d %s", wakeResp.Code, wakeResp.Body.String())
	}
	select {
	case pkt := <-received:
		if len(pkt) != 102 {
			t.Fatalf("expected 102 bytes WOL packet, got %d", len(pkt))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for standalone WOL packet")
	}

	// Delete
	delResp := adminRequest(h, "DELETE", "/api/wol/devices/"+devID, nil, cookie, "")
	if delResp.Code != 200 || len(a.store.Snapshot().Config.WOLDevices) != 0 {
		t.Fatalf("delete WOL device failed: %d %s", delResp.Code, delResp.Body.String())
	}
}

func newPtr(s string) *string { return &s }
