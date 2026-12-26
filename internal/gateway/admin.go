package gateway

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

//go:embed web/*
var webFiles embed.FS

type Admin struct {
	remoteHome            remoteHome
	mihomo                *mihomoManager
	docker                *dockerManager
	mihomoRestoreOutbound func()
	webDAV                remoteBackupRuntime
	sunPanel              *SunPanel
	store                 *Store
	proxy                 *Proxy
	forwarder             *PortForwarder
	certs                 *Certificates
	jobs                  *Jobs
	started               time.Time
	ports                 Config
	adminPort             int
	updateMu              sync.Mutex
	mu                    sync.Mutex
	topologyMu            sync.RWMutex
	authMu                sync.RWMutex
	sessions              map[[32]byte]adminSession
	passkeyFlows          map[string]passkeyFlow
	adminAddress          string
	httpAddresses         map[int]string
	attempts              map[string]routeAttempts
	activeLogins          int
	logs                  *Logs
	maintenance           *Maintenance
	onlineUpdate          onlineUpdateJob
	releaseCache          onlineReleaseCache
	dashboard             dashboardCache
	telemetry             telemetryCollector
	domainDNS             *domainDNS
	discovery             serviceDiscovery
	health                serviceHealthCache
	icons                 iconLibrary
	hostMonitor           *hostMonitorStore
	agentDownloadMu       sync.Mutex
	incidentCooldown      map[string]time.Time
	ddnsFailCounts        map[string]int
}

const ddnsAlertFailureThreshold = 3

func NewAdmin(store *Store, proxy *Proxy, certs *Certificates, jobs *Jobs, adminPort int) *Admin {
	proxy.adminPort = adminPort
	proxy.defense = newIPDefense(store)
	proxy.ConfigureState(store.Snapshot())
	a := &Admin{
		store:            store,
		proxy:            proxy,
		certs:            certs,
		jobs:             jobs,
		mihomo:           newMihomoManager(store.paths, store, adminPort),
		docker:           newDockerManager(store.paths),
		started:          time.Now(),
		ports:            store.Snapshot().Config,
		adminPort:        adminPort,
		sessions:         map[[32]byte]adminSession{},
		passkeyFlows:     map[string]passkeyFlow{},
		attempts:         map[string]routeAttempts{},
		domainDNS:        newDomainDNS(store),
		hostMonitor:      newHostMonitorStore(store),
		incidentCooldown: map[string]time.Time{},
		ddnsFailCounts:   map[string]int{},
	}
	proxy.defense.onFreeze = func(b IPBlock) {
		a.emitIncidentAlert("ip-freeze:"+b.Rule+"|"+b.IP, "security", b.IP, "反代「"+b.RuleName+"」触发自动冻结："+b.Reason, b.StartedAt)
	}
	if jobs != nil {
		jobs.onDDNSResult = a.observeDDNSResult
	}
	if a.mihomo != nil {
		a.mihomo.mu.Lock()
		a.mihomo.onAlert = a.observeAlert
		a.mihomo.onClearAlerts = a.clearAlerts
		a.mihomo.mu.Unlock()
		if a.docker != nil {
			a.docker.setMihomoProxyProvider(a.mihomo.LocalProxyURL)
		}
	}
	return a
}

func (a *Admin) StartMihomo() {
	if a.mihomo == nil {
		return
	}
	a.mihomoRestoreOutbound = SetMihomoOutboundResolver(a.mihomo.OutboundProxyURL)
	a.mihomo.StartIfEnabled()
}

func (a *Admin) CloseMihomo() {
	if a.mihomo != nil {
		_ = a.mihomo.Stop()
	}
	if a.mihomoRestoreOutbound != nil {
		a.mihomoRestoreOutbound()
		a.mihomoRestoreOutbound = nil
	}
}

func (a *Admin) observeDDNSResult(g DDNSGroup, ok bool, message string, now time.Time) {
	if a == nil {
		return
	}
	key := "ddns/" + g.ID
	a.mu.Lock()
	if ok {
		delete(a.ddnsFailCounts, key)
		a.mu.Unlock()
		a.observeAlert(key, "ddns", g.Name, false, "", "DDNS 同步已恢复", now)
		return
	}
	if a.ddnsFailCounts == nil {
		a.ddnsFailCounts = map[string]int{}
	}
	a.ddnsFailCounts[key]++
	count := a.ddnsFailCounts[key]
	a.mu.Unlock()
	if count < ddnsAlertFailureThreshold {
		return
	}
	a.observeAlert(key, "ddns", g.Name, true, "DDNS 连续 "+strconv.Itoa(count)+" 次同步失败 · "+message, "DDNS 同步已恢复", now)
}

// SetPortForwarder connects the running listeners before the admin server starts.
func (a *Admin) SetPortForwarder(forwarder *PortForwarder) { a.forwarder = forwarder }

func jsonResponse(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func apiError(w http.ResponseWriter, code int, message string) {
	if logged, ok := w.(*loggedResponseWriter); ok {
		logged.errorMessage = message
	}
	jsonResponse(w, code, map[string]string{"error": message})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	timeout := 15 * time.Second
	if r.URL.Path == "/api/login" {
		timeout = 3 * time.Second
	}
	controller := http.NewResponseController(w)
	if controller.SetReadDeadline(time.Now().Add(timeout)) == nil {
		defer controller.SetReadDeadline(time.Time{})
	}
	limit := int64(128 << 10)
	if r.URL.Path == "/api/config" || r.URL.Path == "/api/editor/config" || r.URL.Path == "/api/topology" || r.URL.Path == "/api/topology/ai" {
		limit = 1 << 20
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(v) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		apiError(w, 400, "请求 JSON 格式错误或内容过大")
		return false
	}
	return true
}

func (a *Admin) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /console/", consoleHandler())
	mux.HandleFunc("GET /china-outline.svg", serveFrontendDistFile("china-outline.svg", "image/svg+xml"))
	mux.HandleFunc("GET /favicon.svg", serveFrontendDistFile("favicon.svg", "image/svg+xml"))
	mux.HandleFunc("GET /favicon.ico", serveFrontendDistFile("favicon.svg", "image/svg+xml"))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, 200, map[string]any{"ok": true, "version": Version})
	})
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.requireAuth(a.logout))
	a.accountRoutes(mux)
	a.adminSessionRoutes(mux)
	a.passkeyRoutes(mux)
	a.remoteHomeRoutes(mux)
	a.mihomoRoutes(mux)
	mux.HandleFunc("GET /api/exposure", a.requireAuth(a.exposureOverview))
	a.credentialRoutes(mux)
	mux.HandleFunc("GET /api/sunpanel/admin-setup", a.requireAuth(a.sunPanelAdminSetup))
	mux.HandleFunc("POST /api/sunpanel/admin-setup", a.requireAuth(a.sunPanelAdminSetup))
	mux.HandleFunc("GET /api/config", a.requireAuth(a.getConfig))
	mux.HandleFunc("PUT /api/config", a.requireAuth(a.putConfig))
	mux.HandleFunc("GET /api/config/snapshots", a.requireAuth(a.listConfigSnapshots))
	mux.HandleFunc("GET /api/config/snapshots/{id}/diff", a.requireAuth(a.diffConfigSnapshot))
	mux.HandleFunc("POST /api/config/snapshots/{id}/rollback", a.requireAuth(a.rollbackConfigSnapshot))
	mux.HandleFunc("POST /api/routes/{id}/wol", a.requireAuth(a.wakeRoute))
	mux.HandleFunc("POST /api/routes/{id}/diagnose", a.requireAuth(a.diagnoseRoute))
	mux.HandleFunc("GET /api/wol/devices", a.requireAuth(a.listWOLDevices))
	mux.HandleFunc("POST /api/wol/devices", a.requireAuth(a.createWOLDevice))
	mux.HandleFunc("PUT /api/wol/devices/{id}", a.requireAuth(a.updateWOLDevice))
	mux.HandleFunc("DELETE /api/wol/devices/{id}", a.requireAuth(a.deleteWOLDevice))
	mux.HandleFunc("POST /api/wol/devices/{id}/wake", a.requireAuth(a.wakeWOLDevice))
	mux.HandleFunc("GET /api/wol/status", a.requireAuth(a.wolDeviceStatuses))
	mux.HandleFunc("GET /api/wol/arp", a.requireAuth(a.listARPNeighbors))
	mux.HandleFunc("GET /api/wol/hosts/telemetry", a.requireAuth(a.wolHostsTelemetry))
	mux.HandleFunc("GET /api/wol/hosts/{id}/history", a.requireAuth(a.wolHostHistory))
	mux.HandleFunc("GET /api/wol/hosts/{id}/history/export", a.requireAuth(a.wolHostHistoryExport))
	mux.HandleFunc("POST /api/wol/devices/{id}/agent-token", a.requireAuth(a.rotateWOLAgentToken))
	mux.HandleFunc("GET /api/wol/devices/{id}/agent-install.ps1", a.requireAuth(a.wolAgentInstallScript))
	mux.HandleFunc("GET /api/wol/agent/download", a.requireAuth(a.downloadWOLAgentBinary))
	mux.HandleFunc("POST /api/agent/report", a.agentReport)
	mux.HandleFunc("GET /api/agent/download", a.agentTokenDownloadBinary)
	mux.HandleFunc("GET /api/agent/install.ps1", a.agentTokenInstallScript)
	mux.HandleFunc("GET /api/status", a.requireAuth(a.status))
	a.maintenanceRoutes(mux)
	a.webDAVBackupRoutes(mux)
	mux.HandleFunc("GET /api/sunpanel/routes", a.requireAuth(a.sunPanelRoutes))
	mux.HandleFunc("GET /api/sunpanel/routes/{id}/image", a.requireAuth(a.sunPanelRouteImage))
	mux.HandleFunc("POST /api/sunpanel/connection", a.sunPanelConnectionInfo)
	mux.HandleFunc("POST /api/sunpanel/connect", a.requireAuth(a.sunPanelConnect))
	a.onlineUpdateRoutes(mux)
	a.dashboardRoutes(mux)
	a.networkRoutes(mux)
	a.domainDNSRoutes(mux)
	a.statisticsRoutes(mux)
	a.ipBlockRoutes(mux)
	a.serviceDiscoveryRoutes(mux)
	a.serviceHealthRoutes(mux)
	a.webhookRoutes(mux)
	a.wxPusherRoutes(mux)
	mux.HandleFunc("GET /api/runtime", a.requireAuth(a.runtimeStatus))
	a.routeImageRoutes(mux)
	a.iconRoutes(mux)
	a.topologyRoutes(mux)
	a.assistantRoutes(mux)
	a.dockerRoutes(mux)
	mcpHandler := a.mcpRoutes(mux)
	mux.HandleFunc("GET /api/logs", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		category, result := r.URL.Query().Get("category"), r.URL.Query().Get("result")
		scope, rule := r.URL.Query().Get("scope"), r.URL.Query().Get("rule")
		if scope == "" {
			scope = "project"
		}
		if (scope != "project" && scope != "access" && scope != "firewall" && scope != "security") || len(rule) > 320 {
			apiError(w, 400, "无效的日志范围或规则")
			return
		}
		if category != "" && category != "access" && category != "admin" && category != "ddns" && category != "subscriptions" && category != "certificates" && category != "forward" {
			apiError(w, 400, "无效的日志分类")
			return
		}
		if result != "" && result != "success" && result != "error" {
			apiError(w, 400, "无效的日志结果")
			return
		}
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		filter := LogFilter{Scope: scope, Category: category, Result: result, Rule: rule, Search: strings.TrimSpace(r.URL.Query().Get("search")), Method: r.URL.Query().Get("method")}
		filter.Firewall, filter.Engine, filter.Decision = r.URL.Query().Get("firewall"), r.URL.Query().Get("engine"), r.URL.Query().Get("decision")
		if len(filter.Firewall) > 100 || (filter.Decision != "" && filter.Decision != "block" && filter.Decision != "detect") {
			apiError(w, 400, "无效的防火墙、检测引擎或处理结果")
			return
		}
		switch filter.Engine {
		case "", "ip", "waf", "custom", "rate", "system", "auth", "freeze":
		default:
			apiError(w, 400, "无效的检测引擎")
			return
		}
		if raw := strings.TrimSpace(r.URL.Query().Get("ip")); raw != "" {
			ip, err := netip.ParseAddr(raw)
			if err != nil || ip.Zone() != "" {
				apiError(w, 400, "请输入有效的来源 IPv4 / IPv6 地址")
				return
			}
			filter.IP = ip.Unmap().String()
		}
		if raw := r.URL.Query().Get("rule_id"); raw != "" {
			id, err := strconv.Atoi(raw)
			if err != nil || id < 1 || id > 999999999 {
				apiError(w, 400, "检测规则编号须为 1–999999999")
				return
			}
			filter.RuleID = id
		}
		if len(filter.Search) > 200 {
			apiError(w, 400, "日志关键词过长")
			return
		}
		if raw := r.URL.Query().Get("status"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 100 || value > 599 {
				apiError(w, 400, "无效的 HTTP 状态码")
				return
			}
			filter.Status = value
		}
		if filter.Method != "" && !strings.Contains("|GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|CONNECT|", "|"+filter.Method+"|") {
			apiError(w, 400, "无效的请求方法")
			return
		}
		for _, item := range []struct {
			raw    string
			target *time.Time
		}{{r.URL.Query().Get("from"), &filter.From}, {r.URL.Query().Get("to"), &filter.To}} {
			if item.raw != "" {
				value, err := time.Parse(time.RFC3339, item.raw)
				if err != nil {
					apiError(w, 400, "无效的日志时间")
					return
				}
				*item.target = value
			}
		}
		if !filter.From.IsZero() && !filter.To.IsZero() && filter.From.After(filter.To) {
			apiError(w, 400, "开始时间不能晚于结束时间")
			return
		}
		limit := 50
		if r.URL.Query().Has("page") {
			page, err := strconv.Atoi(r.URL.Query().Get("page"))
			size, sizeErr := strconv.Atoi(r.URL.Query().Get("size"))
			var through int64
			var throughErr error
			if raw := r.URL.Query().Get("through"); raw != "" {
				through, throughErr = strconv.ParseInt(raw, 10, 64)
			}
			if err != nil || sizeErr != nil || throughErr != nil || page < 1 || page > maxLogEntries || (size != 20 && size != 50 && size != 100 && size != 200) || through < 0 {
				apiError(w, 400, "无效的页码、每页条数或日志快照")
				return
			}
			result := LogPage{Entries: []LogEntry{}, Page: 1, Size: size, Pages: 1}
			if a.logs != nil {
				result = a.logs.Page(filter, page, size, through)
			}
			enrichLogRegions(result.Entries)
			jsonResponse(w, 200, result)
			return
		}
		rows := []LogEntry{}
		next := int64(0)
		writeError := false
		if a.logs != nil {
			rows, next, writeError = a.logs.Query(filter, before, limit)
		}
		enrichLogRegions(rows)
		jsonResponse(w, 200, map[string]any{"entries": rows, "next_before": next, "write_error": writeError})
	}))
	mux.HandleFunc("POST /api/ddns/{id}/run", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		for _, g := range a.store.Snapshot().Config.DDNS.Groups {
			if g.ID == r.PathValue("id") {
				if !g.Enabled {
					apiError(w, 400, "请先启用此 DDNS 组")
					return
				}
				if !a.jobs.TriggerDDNS(g.ID) {
					apiError(w, 409, "DDNS 队列已满")
					return
				}
				jsonResponse(w, 202, map[string]string{"message": "DDNS 组已加入同步队列"})
				return
			}
		}
		apiError(w, 404, "DDNS 组不存在")
	}))
	mux.HandleFunc("POST /api/subscriptions/{id}/refresh", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		for _, definition := range a.store.Snapshot().Config.Subscriptions {
			if definition.ID != id {
				continue
			}
			if !definition.Enabled {
				apiError(w, 400, "请先启用此订阅")
				return
			}
			if a.proxy.subscriptions == nil || !a.proxy.subscriptions.Trigger(id) {
				apiError(w, 409, "订阅更新队列已满，请稍后重试")
				return
			}
			jsonResponse(w, 202, map[string]string{"message": "订阅更新已加入队列"})
			return
		}
		apiError(w, 404, "订阅不存在")
	}))
	mux.HandleFunc("POST /api/jobs/{kind}", a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		kind := r.PathValue("kind")
		if kind != "ddns" && kind != "acme" {
			apiError(w, 404, "任务不存在")
			return
		}
		c := a.store.Snapshot().Config
		if (kind == "ddns" && !c.DDNSEnabled()) || (kind == "acme" && !c.ACME.Enabled) {
			apiError(w, 400, "请先配置并启用此功能")
			return
		}
		a.jobs.Trigger(kind)
		jsonResponse(w, 202, map[string]string{"message": "任务已加入队列"})
	}))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/console/", http.StatusTemporaryRedirect)
			return
		}
		http.NotFound(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var trusted []netip.Prefix
		if a.proxy != nil {
			trusted, _ = a.proxy.trustedProxies.Load().([]netip.Prefix)
		}
		if len(trusted) == 0 {
			trusted, _ = parseTrustedProxies(a.store.Snapshot().Config.TrustedProxies)
		}
		r = proxySourceRequest(r, trusted)
		w.Header().Set("X-GateHome-Version", Version)
		if r.URL.Path == "/mcp" {
			mcpHandler.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/status" && r.URL.Path != "/api/dashboard" && r.URL.Path != "/api/service-health" && r.URL.Path != "/api/agent/report" && r.URL.Path != "/api/wol/hosts/telemetry" && !(r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/wol/hosts/")) && !(r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/backups/")) && r.URL.Path != "/api/logs" && r.URL.Path != "/api/statistics" && r.URL.Path != "/api/ddns/records" && r.URL.Path != "/api/maintenance/online-update-status" && !(r.Method == "GET" && (r.URL.Path == "/api/ip-blocks" || r.URL.Path == "/api/runtime" || r.URL.Path == "/api/remote-home" || r.URL.Path == "/api/account/sessions" || r.URL.Path == "/api/mihomo/logs" || strings.HasPrefix(r.URL.Path, "/api/service-health/") || strings.HasPrefix(r.URL.Path, "/api/service-discovery/") || strings.HasPrefix(r.URL.Path, "/api/route-images/") || r.URL.Path == "/api/icons" || strings.HasPrefix(r.URL.Path, "/api/icons/"))) && r.URL.Path != "/api/mihomo/ctrl" && !strings.HasPrefix(r.URL.Path, "/api/mihomo/ctrl/") {
			started := time.Now()
			logged := &loggedResponseWriter{ResponseWriter: w}
			w = logged
			defer func() {
				status := logged.status
				if status == 0 {
					status = 200
				}
				message := "管理接口调用"
				if logged.errorMessage != "" {
					message = logged.errorMessage
				}
				a.logs.Add(LogEntry{Category: "admin", Action: "管理 API", Method: r.Method, Path: r.URL.Path, Remote: remoteIP(r.RemoteAddr), Status: status, OK: status < 400, DurationMS: time.Since(started).Milliseconds(), Message: message})
			}()
		}
		if r.URL.Path == "/zashboard" && a.mihomo != nil {
			a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/zashboard/", http.StatusFound)
			})(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/zashboard/") && a.mihomo != nil {
			a.requireAuth(a.handleZashboardUI)(w, r)
			return
		}
		if (r.URL.Path == "/api/mihomo/ctrl" || strings.HasPrefix(r.URL.Path, "/api/mihomo/ctrl/")) && a.mihomo != nil {
			a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
				isWS := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
				if (r.Method != "GET" && r.Method != "HEAD") || isWS {
					fetchSite := r.Header.Get("Sec-Fetch-Site")
					if fetchSite == "cross-site" || fetchSite == "same-site" || !a.requestOriginAllowed(r) {
						apiError(w, 403, "请求来源未获允许")
						return
					}
				}
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Referrer-Policy", "no-referrer")
				a.handleMihomoControllerProxy(w, r)
			})(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/sunpanel/") && a.sunPanel != nil {
			a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" && r.Method != "HEAD" && !a.requestOriginAllowed(r) {
					apiError(w, 403, "请求来源未获允许")
					return
				}
				if r.Method == "POST" && r.URL.Path == "/sunpanel/api/file/importImg" {
					a.sunPanelImageImport(w, r)
				} else if r.Method == "POST" && r.URL.Path == "/sunpanel/api/site/health" {
					a.sunPanelSiteHealth(w, r)
				} else {
					a.sunPanel.Handler().ServeHTTP(w, r)
				}
			})(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/agent/") {
			mux.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			isUpload := r.URL.Path == "/api/maintenance/inspect-update" || r.URL.Path == "/api/maintenance/inspect-backup" || r.URL.Path == "/api/route-images/upload" || r.URL.Path == "/api/icons/upload" || r.URL.Path == "/api/mihomo/core/upload" || r.URL.Path == "/api/mihomo/geodata/upload"
			contentOK := strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || (isUpload && strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;"))
			if r.Header.Get("X-Gatehouse-Request") != "1" || !contentOK {
				apiError(w, 403, "请求来源验证失败")
				return
			}
			if !a.requestOriginAllowed(r) {
				apiError(w, 403, "请求来源未获允许；通过公网反代访问时，请先在设置中启用反代访问并添加当前公网地址")
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, iconFilePrefix) && !safeIconPath(strings.TrimPrefix(r.URL.Path, iconFilePrefix)) {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *Admin) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// This unexported context value can only be set by an authorized MCP tool.
		if r.Context().Value(mcpInternalKey{}) == true {
			next(w, r)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" || !a.requestOriginAllowed(r) {
			apiError(w, 403, "管理请求来源未获允许")
			return
		}
		if _, _, valid := a.managementSession(r, true); !valid {
			apiError(w, 401, "请先登录或重新登录")
			return
		}
		next(w, r)
	}
}

func (a *Admin) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	if !a.beginCredentialAttempt(r) {
		ip, ok := sourceIP(r.RemoteAddr)
		if !ok {
			ip = r.RemoteAddr
		}
		a.emitIncidentAlert("login-rate:"+ip, "security", ip, "管理员登录尝试过于频繁，已触发来源限流", time.Now())
		w.Header().Set("Retry-After", "60")
		apiError(w, 429, "登录尝试过于频繁，请一分钟后再试")
		return
	}
	defer a.endCredentialAttempt()
	a.authMu.RLock()
	defer a.authMu.RUnlock()
	state := a.store.Snapshot()
	if len(input.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(state.PasswordHash), []byte(input.Password)) != nil || input.Username != state.AdminUsername {
		apiError(w, 401, "管理员账号或密码不正确")
		return
	}
	a.issueAdminSession(w, r, "password")
}

func (a *Admin) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("gatehouse_session"); err == nil {
		a.mu.Lock()
		delete(a.sessions, sha256.Sum256([]byte(c.Value)))
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "gatehouse_session", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.secureSession(r), SameSite: http.SameSiteStrictMode})
	jsonResponse(w, 200, map[string]bool{"ok": true})
}

func (a *Admin) getConfig(w http.ResponseWriter, r *http.Request) {
	s := a.store.Snapshot()
	configured := map[string]bool{}
	dnsKeyConfigured := map[string]bool{}
	dnsTokenConfigured := map[string]bool{}
	for _, g := range s.Config.DDNS.Groups {
		cred := s.DNSCredentials[g.ID]
		configured[g.ID] = cred.ConfiguredFor(g.Provider)
		dnsKeyConfigured[g.ID] = cred.KeyID != ""
		dnsTokenConfigured[g.ID] = cred.Token != ""
	}
	certConfigured := map[string]bool{}
	certKeyConfigured := map[string]bool{}
	certTokenConfigured := map[string]bool{}
	for _, request := range s.Config.ACME.Requests {
		cred := s.CertificateCredentials[request.ID]
		certConfigured[request.ID] = cred.ConfiguredFor(request.Provider)
		certKeyConfigured[request.ID] = cred.KeyID != ""
		certTokenConfigured[request.ID] = cred.Token != ""
	}
	routeConfigured := map[string]bool{}
	for _, route := range s.Config.Routes {
		routeConfigured[routeKey(route)] = s.RoutePasswordHashes[routeKey(route)] != ""
	}
	jsonResponse(w, 200, struct {
		RoutePasswordsConfigured         map[string]bool `json:"route_passwords_configured"`
		Config                           Config          `json:"config"`
		TokenConfigured                  bool            `json:"token_configured"`
		Revision                         int             `json:"revision"`
		ProxyPasswordConfigured          bool            `json:"proxy_password_configured"`
		GitHubTokenConfigured            bool            `json:"github_token_configured"`
		DNSCredentialsConfigured         map[string]bool `json:"dns_credentials_configured"`
		DNSKeyConfigured                 map[string]bool `json:"dns_key_configured"`
		DNSTokenConfigured               map[string]bool `json:"dns_token_configured"`
		CertificateCredentialsConfigured map[string]bool `json:"certificate_credentials_configured"`
		CertificateKeyConfigured         map[string]bool `json:"certificate_key_configured"`
		CertificateTokenConfigured       map[string]bool `json:"certificate_token_configured"`
	}{routeConfigured, s.Config, s.CloudflareToken != "", s.Revision, s.ProxyPassword != "", s.GitHubToken != "", configured, dnsKeyConfigured, dnsTokenConfigured, certConfigured, certKeyConfigured, certTokenConfigured})
}

func (a *Admin) putConfig(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Config                 Config                         `json:"config"`
		Revision               int                            `json:"revision"`
		ProxyPassword          *string                        `json:"proxy_password"`
		GitHubToken            *string                        `json:"github_token"`
		DNSTokens              map[string]*string             `json:"dns_tokens"`
		CertificateTokens      map[string]*string             `json:"certificate_tokens"`
		DNSCredentials         map[string]*DNSCredentialPatch `json:"dns_credentials"`
		CertificateCredentials map[string]*DNSCredentialPatch `json:"certificate_credentials"`
		RoutePasswords         map[string]*string             `json:"route_passwords"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	if input.Config.Zone != "" {
		apiError(w, 400, "全局 DNS 账户已迁移，请刷新后在组内配置")
		return
	}
	if err := validateAdminPort(input.Config, a.adminPort); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	for _, token := range input.DNSTokens {
		if token != nil && !validateDNSCredentialValue(*token) {
			apiError(w, 400, "DNS Token 格式无效")
			return
		}
	}
	for _, token := range input.CertificateTokens {
		if token != nil && !validateDNSCredentialValue(*token) {
			apiError(w, 400, "证书 Token 格式无效")
			return
		}
	}
	for _, patch := range input.DNSCredentials {
		if patch != nil && ((patch.KeyID != nil && !validateDNSCredentialValue(*patch.KeyID)) || (patch.Token != nil && !validateDNSCredentialValue(*patch.Token))) {
			apiError(w, 400, "DNS 凭据格式无效")
			return
		}
	}
	for _, patch := range input.CertificateCredentials {
		if patch != nil && ((patch.KeyID != nil && !validateDNSCredentialValue(*patch.KeyID)) || (patch.Token != nil && !validateDNSCredentialValue(*patch.Token))) {
			apiError(w, 400, "证书 DNS 凭据格式无效")
			return
		}
	}
	if input.ProxyPassword != nil && (len(*input.ProxyPassword) > 255 || strings.ContainsAny(*input.ProxyPassword, "\r\n")) {
		apiError(w, 400, "代理密码格式无效")
		return
	}
	if input.GitHubToken != nil {
		if err := validateGitHubToken(*input.GitHubToken); err != nil {
			apiError(w, 400, err.Error())
			return
		}
	}
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.maintenance.Busy() {
		apiError(w, 409, "维护操作执行中，请待重启完成后再修改配置")
		return
	}
	if err := Validate(input.Config); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	if wgPort := a.remoteHome.configuredPort(); wgPort > 0 {
		for _, f := range input.Config.Forwards {
			if f.Protocol != "tcp" && f.ListenPort == wgPort {
				apiError(w, 400, "UDP 转发端口不能与内置 WireGuard 端口相同")
				return
			}
		}
	}
	if a.mihomo != nil {
		a.mihomo.mu.Lock()
		mCfg := a.mihomo.cfg
		mActive := mCfg.Enabled || a.mihomo.running
		a.mihomo.mu.Unlock()
		if mActive {
			if err := validateMihomoSettings(mCfg, input.Config, a.adminPort); err != nil {
				apiError(w, 400, "与代理分流端口冲突: "+err.Error())
				return
			}
		}
	}
	beforeSnapshot := a.store.Snapshot()
	if input.Revision != beforeSnapshot.Revision {
		apiError(w, 400, "配置已被修改，请刷新页面后重试")
		return
	}
	prepared, err := a.proxy.prepareFirewalls(input.Config)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	if err := a.store.UpdateAllCredentials(input.Config, input.DNSTokens, input.CertificateTokens, input.DNSCredentials, input.CertificateCredentials, nil, input.ProxyPassword, input.RoutePasswords, input.GitHubToken, input.Revision); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	a.recordConfigSnapshot(beforeSnapshot.Config, beforeSnapshot.Revision, "配置变更前快照")
	if a.proxy.subscriptions != nil {
		a.proxy.subscriptions.Reload()
		a.proxy.subscriptions.Trigger("")
	}
	state := a.store.Snapshot()
	_ = a.logs.Cleanup(time.Now())
	a.proxy.configurePrepared(state.Config, state.RoutePasswordHashes, prepared)
	a.certs.Reload()
	a.jobs.Trigger("ddns")
	a.jobs.Trigger("acme")
	a.getConfig(w, r)
}

func (a *Admin) status(w http.ResponseWriter, r *http.Request) {
	c := a.store.Snapshot().Config
	jobs, events := a.jobs.Snapshot()
	subscriptions := []SubscriptionStatus{}
	if a.proxy.subscriptions != nil {
		subscriptions = a.proxy.subscriptions.Status()
	}
	jsonResponse(w, 200, map[string]any{
		"version": Version, "maintenance_available": a.maintenance != nil && a.maintenance.Available(), "maintenance_busy": a.maintenance.Busy(), "sunpanel_storage_supported": a.maintenance != nil && a.maintenance.SunPanelFilesSupported(),
		"update_history_available": a.maintenance.UpdateHistoryAvailable(),
		"dns_providers":            dnsProvidersCatalog(),
		"ip_query_defaults":        map[string][]string{"ipv4": defaultIPEndpoints("A"), "ipv6": defaultIPEndpoints("AAAA")},
		"uptime_seconds":           int(time.Since(a.started).Seconds()), "requests": a.proxy.Requests.Load(), "blocked": a.proxy.Blocked.Load(), "failures": a.proxy.Failures.Load(),
		"listeners":         a.ports.Groups,
		"forward_listeners": a.ports.Forwards,
		"forward_traffic":   a.forwarder.trafficStatus(),
		"proxy_traffic":     a.proxy.liveTraffic.status(),
		"restart_required":  listenerSignature(c) != listenerSignature(a.ports),
		"subscriptions":     subscriptions,
		"log_storage":       a.logs.StorageStatus(),
		"jobs":              jobs, "events": events, "certificates": a.certs.Status(),
	})
}

func HashPassword(password []byte) (string, error) {
	if len(password) < 12 || len(password) > 72 {
		return "", errors.New("密码长度须为 12–72 字节")
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	return string(hash), err
}

func (s *Admin) SetLogs(logs *Logs) {
	s.logs = logs
	if s.mihomo != nil {
		s.mihomo.mu.Lock()
		s.mihomo.adminLogs = logs
		s.mihomo.mu.Unlock()
	}
}

func (a *Admin) SetSunPanel(panel *SunPanel) { a.sunPanel = panel }
