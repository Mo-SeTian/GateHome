package gateway

import (
	"crypto/tls"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"
)

type proxyRoute struct {
	adminUpstream    bool
	homeAdminBlocked bool
	route            Route
	httpsPort        int
	trafficID        string
	handler          http.Handler
	firewall         *compiledFirewall
	groupName        string
	auth             *routeGate
}

type homeBridgeRelayKey struct {
	prefix netip.Prefix
	port   uint16
}

type Proxy struct {
	homeRelaySources   sync.Map // homeRelaySocket -> authenticated tunnel peer
	homeBridgeMu       sync.Mutex
	homeBridgeNonAdmin map[homeBridgeRelayKey]int
	routes             atomic.Value
	firewalls          atomic.Value
	trustedProxies     atomic.Value
	Requests           atomic.Uint64
	Blocked            atomic.Uint64
	Failures           atomic.Uint64
	subscriptions      *Subscriptions
	logs               *Logs
	traffic            *Traffic
	liveTraffic        proxyLiveTraffic
	defense            *IPDefense
	wafSlots           chan struct{}
	wafMemory          *semaphore.Weighted
	adminPort          int
}

func (p *Proxy) trackHomeBridgeRelay(localIP netip.Addr, port uint16, delta int) {
	if !localIP.Is4() || port == 0 || delta == 0 {
		return
	}
	key := homeBridgeRelayKey{prefix: netip.PrefixFrom(localIP, 16).Masked(), port: port}
	p.homeBridgeMu.Lock()
	defer p.homeBridgeMu.Unlock()
	if delta > 0 {
		if p.homeBridgeNonAdmin == nil {
			p.homeBridgeNonAdmin = map[homeBridgeRelayKey]int{}
		}
		p.homeBridgeNonAdmin[key] += delta
		return
	}
	if p.homeBridgeNonAdmin == nil {
		return
	}
	p.homeBridgeNonAdmin[key] += delta
	if p.homeBridgeNonAdmin[key] <= 0 {
		delete(p.homeBridgeNonAdmin, key)
	}
}

func (p *Proxy) isHomeBridgeNonAdmin(remoteAddr string, local net.Addr) bool {
	if local == nil {
		return false
	}
	remoteAP, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return false
	}
	remoteIP := remoteAP.Addr().Unmap()
	if !remoteIP.Is4() {
		return false
	}
	localAP, err := netip.ParseAddrPort(local.String())
	if err != nil {
		return false
	}
	key := homeBridgeRelayKey{prefix: netip.PrefixFrom(remoteIP, 16).Masked(), port: localAP.Port()}
	p.homeBridgeMu.Lock()
	count := p.homeBridgeNonAdmin[key]
	p.homeBridgeMu.Unlock()
	return count > 0
}

func NewProxy(c Config, subscriptions *Subscriptions) *Proxy {
	p := &Proxy{subscriptions: subscriptions, defense: newIPDefense(nil), wafSlots: make(chan struct{}, 16), wafMemory: semaphore.NewWeighted(128 << 20)}
	p.routes.Store(map[string]proxyRoute{})
	p.trustedProxies.Store([]netip.Prefix(nil))
	p.Configure(c)
	return p
}

func (p *Proxy) Configure(c Config) error { return p.configure(c, nil) }

func (p *Proxy) ConfigureState(s State) error { return p.configure(s.Config, s.RoutePasswordHashes) }

func (p *Proxy) configure(c Config, hashes map[string]string) error {
	if _, err := parseTrustedProxies(c.TrustedProxies); err != nil {
		return err
	}
	for _, route := range c.Routes {
		if !c.RouteActive(route) {
			continue
		}
		u, err := url.Parse(route.Upstream)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("反代服务「%s」后端地址无效，原运行配置未修改", route.Name)
		}
	}
	firewalls, err := p.prepareFirewalls(c)
	if err != nil {
		return err
	}
	p.configurePrepared(c, hashes, firewalls)
	return nil
}
func (p *Proxy) configurePrepared(c Config, hashes map[string]string, firewalls map[string]*compiledFirewall) {
	trusted, _ := parseTrustedProxies(c.TrustedProxies)
	p.trustedProxies.Store(trusted)
	previous, _ := p.routes.Load().(map[string]proxyRoute)
	routes := make(map[string]proxyRoute)
	adminAddresses := localAdminAddresses()
	for _, r := range c.Routes {
		if !c.RouteActive(r) {
			continue
		}
		u, _ := url.Parse(r.Upstream)
		upstream := u
		adminUpstream := isAdminUpstream(upstream, p.adminPort, adminAddresses)
		homeAdminBlocked := isAdminAccessBlockedTarget(upstream, p.adminPort, adminAddresses)
		trafficID := proxyTrafficID(r)
		respTimeout := 60 * time.Second
		if r.ResponseHeaderTimeoutSeconds > 0 {
			respTimeout = time.Duration(r.ResponseHeaderTimeoutSeconds) * time.Second
		} else if r.StreamingMode {
			respTimeout = 10 * time.Minute
		}
		transport := &http.Transport{
			Proxy:                 nil,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: respTimeout,
		}
		if upstream.Scheme == "https" {
			var tlsCfg *tls.Config
			if r.UpstreamInsecureSkipVerify {
				tlsCfg = &tls.Config{InsecureSkipVerify: true}
			}
			if customHost := strings.TrimSpace(r.UpstreamHost); customHost != "" {
				sni := customHost
				if h, _, err := net.SplitHostPort(customHost); err == nil {
					sni = h
				}
				if sni != "" && net.ParseIP(sni) == nil {
					if tlsCfg == nil {
						tlsCfg = &tls.Config{}
					}
					tlsCfg.ServerName = sni
				}
			}
			if tlsCfg != nil {
				transport.TLSClientConfig = tlsCfg
			}
		}
		h := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(upstream)
				// Ensure upstream sees the same canonical path inspected by rate-limit / custom rules / WAF.
				if clean := canonicalRequestPath(pr.In.URL.Path); clean != pr.In.URL.Path {
					basePath := strings.TrimSuffix(upstream.Path, "/")
					if basePath != "" && clean == "/" {
						pr.Out.URL.Path = upstream.Path
					} else {
						pr.Out.URL.Path = basePath + clean
					}
					pr.Out.URL.RawPath = ""
				}
				// HTTPS upstreams use their own name for both Host and SNI.
				if upstream.Scheme == "http" {
					pr.Out.Host = pr.In.Host
				}
				if customHost := strings.TrimSpace(r.UpstreamHost); customHost != "" {
					pr.Out.Host = customHost
				}
				pr.Out.Header.Del("X-Real-IP")
				pr.Out.Header.Del("CF-Connecting-IP")
				pr.Out.Header.Del("Forwarded")
				stripRouteCookies(pr.Out)
				if !adminUpstream {
					stripAdminCookies(pr.Out)
				}
				trusted := pr.In.Context().Value(trustedProxyKey{}) == true
				if !trusted {
					pr.Out.Header.Del("X-Forwarded-For")
				}
				pr.SetXForwarded()
				if !trusted {
					if ip, ok := sourceIP(pr.In.RemoteAddr); ok {
						pr.Out.Header.Set("X-Forwarded-For", ip)
					} else {
						pr.Out.Header.Del("X-Forwarded-For")
					}
				}
			},
			Transport: transport,
			ModifyResponse: func(response *http.Response) error {
				if !adminUpstream {
					stripAdminResponseCookies(response)
				}
				if err := stripRouteResponseCookies(response); err != nil {
					return err
				}
				if response.StatusCode == http.StatusSwitchingProtocols {
					if body, ok := response.Body.(io.ReadWriteCloser); ok {
						routeCopy := r
						response.Body = proxyUpgradeTraffic{ReadWriteCloser: body, live: &p.liveTraffic, history: p.traffic, route: &routeCopy, id: trafficID}
					}
				}
				if r.AllowIframe {
					response.Header.Del("X-Frame-Options")
				}
				return nil
			},
			ErrorLog: log.New(io.Discard, "", 0),
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				p.Failures.Add(1)
				if logged, ok := w.(*loggedResponseWriter); ok {
					logged.traffic = nil // A gateway-generated error is not an upstream download.
				}
				http.Error(w, "后端服务暂不可用", http.StatusBadGateway)
			},
		}
		if r.StreamingMode {
			h.FlushInterval = -1
		}
		group, _ := c.Group(r.GroupID)
		entry := proxyRoute{adminUpstream: adminUpstream, homeAdminBlocked: homeAdminBlocked, route: r, httpsPort: group.HTTPSPort, trafficID: trafficID, handler: h, firewall: firewalls[r.FirewallID], groupName: group.Name}
		if r.Auth.Enabled {
			key := routeKey(r)
			entry.auth = previous[key].auth
			if entry.auth == nil || entry.auth.username != r.Auth.Username || entry.auth.passwordHash != hashes[key] || entry.auth.defense != p.defense {
				entry.auth = newRouteGate(key, r.Auth.Username, hashes[key])
				entry.auth.defense = p.defense
			}
		}
		routes[routeKey(r)] = entry
	}
	p.firewalls.Store(firewalls)
	old := p.routes.Swap(routes)
	if old != nil {
		for _, r := range old.(map[string]proxyRoute) {
			r.handler.(*httputil.ReverseProxy).Transport.(*http.Transport).CloseIdleConnections()
		}
	}
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.serveGroup("default", w, r)
}

func (p *Proxy) Handler(groupID string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.serveGroup(groupID, w, r) })
}

func (p *Proxy) serveGroup(groupID string, w http.ResponseWriter, r *http.Request) {
	homeRoute, tunnelRequest := r.Context().Value(homeRouteContextKey{}).(string)
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	var relay any
	var fromHome bool
	if local != nil {
		relay, fromHome = p.homeRelaySources.Load(homeRelaySocket{r.RemoteAddr, local.String()})
	}
	bridgeNonAdmin := !fromHome && p.isHomeBridgeNonAdmin(r.RemoteAddr, local)
	if !tunnelRequest && !fromHome && !bridgeNonAdmin {
		trusted, _ := p.trustedProxies.Load().([]netip.Prefix)
		r = proxySourceRequest(r, trusted)
	}
	started := time.Now()
	logged := &loggedResponseWriter{ResponseWriter: w}
	w = logged
	target := "未知域名"
	ruleKey := ""
	message := "未匹配到代理规则"
	outcome := "unmatched"
	var firewallHit *FirewallHit
	var securityHits []SecurityHit
	var route proxyRoute
	defer func() {
		status := logged.status
		if status == 0 {
			status = 200
		}
		if len(securityHits) > 0 && firewallHit == nil && route.firewall != nil {
			firewallHit = &FirewallHit{ID: route.firewall.id, Name: route.firewall.name, Kind: "protection", Reason: securityReason(securityHits[len(securityHits)-1])}
		}
		p.logs.Add(LogEntry{Category: "access", Action: "反向代理请求", Target: target, Rule: ruleKey, Method: r.Method, Path: r.URL.Path, Remote: remoteIP(r.RemoteAddr), Status: status, OK: status < 400, DurationMS: time.Since(started).Milliseconds(), Message: message, Outcome: outcome, AuthResult: logged.authResult, FreezeCreated: logged.freezeCreated, Firewall: firewallHit, Security: securityHits})
	}()
	p.Requests.Add(1)
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	route, ok := p.routes.Load().(map[string]proxyRoute)[groupID+"/"+host]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if (tunnelRequest && (homeRoute != route.route.ID || route.homeAdminBlocked)) ||
		(fromHome && route.homeAdminBlocked && !relay.(homePeer).Admin) ||
		(bridgeNonAdmin && route.homeAdminBlocked) {
		http.Error(w, "此设备未授权访问该反代服务", http.StatusForbidden)
		return
	}
	target = route.route.Host
	ruleKey = groupID + "/" + route.route.Host
	message = "反代组：" + route.groupName
	if ip, valid := sourceIP(r.RemoteAddr); valid {
		if b, blocked := p.defense.blocked(ruleKey, ip); blocked {
			outcome = "ip_frozen"
			message += "；" + b.Reason
			p.Blocked.Add(1)
			frozenResponse(w, b)
			return
		}
	} else if route.auth != nil {
		outcome = "auth_rejected"
		message += "；无法验证来源 IP"
		http.Error(w, "无法验证来源 IP", http.StatusForbidden)
		return
	}
	if allowed, hit := route.firewallDecision(r.RemoteAddr); !allowed {
		firewallHit = &hit
		outcome = "blocked"
		message += "；防火墙拒绝来源 IP：" + hit.Reason
		p.Blocked.Add(1)
		http.Error(w, "访问被 IP 规则拒绝", http.StatusForbidden)
		return
	}
	if route.route.TLS && r.TLS == nil {
		if route.route.RedirectHTTPS && route.httpsPort > 0 {
			outcome = "https_redirect"
			message += "；自动跳转 HTTPS"
			targetHost := host
			if route.httpsPort != 443 {
				targetHost = net.JoinHostPort(host, strconv.Itoa(route.httpsPort))
			}
			http.Redirect(w, r, "https://"+targetHost+r.URL.RequestURI(), http.StatusPermanentRedirect)
			return
		}
		outcome = "https_required"
		message += "；此规则要求 HTTPS"
		http.Error(w, "此服务只允许 HTTPS，请使用已配置的外网 HTTPS 端口", http.StatusUpgradeRequired)
		return
	}
	if route.route.Maintenance {
		outcome = "maintenance"
		message += "；维护模式"
		writeMaintenanceResponse(w, r, route.route)
		return
	}
	rejectProtection := func(code, retry int) bool {
		if code == 0 {
			return false
		}
		outcome = "blocked"
		p.Blocked.Add(1)
		hit := FirewallHit{ID: route.firewall.id, Name: route.firewall.name, Kind: "protection", Reason: securityReason(securityHits[len(securityHits)-1])}
		firewallHit = &hit
		message += "；" + hit.Reason
		if b, created := p.freezeProtection(route, r, securityHits); created {
			logged.freezeCreated = true
			frozenResponse(w, b)
			return true
		}
		if retry > 0 {
			w.Header().Set("Retry-After", fmt.Sprint(retry))
		}
		http.Error(w, "请求被服务防护策略拦截", code)
		return true
	}
	if route.firewall != nil && route.firewall.protection.active() {
		var code, retry int
		securityHits, code, retry = p.inspectProtection(route, r)
		if rejectProtection(code, retry) {
			return
		}
	}
	if route.auth == nil && strings.HasPrefix(r.URL.Path, routeAuthPath) {
		http.Error(w, "此服务未开启访问账号验证", http.StatusNotFound)
		return
	}
	if route.auth != nil && !route.auth.authorize(w, r, route.route) {
		outcome = logged.authResult
		if logged.freezeCreated {
			outcome = "ip_frozen"
		}
		message += "；" + logged.authMessage
		if logged.status >= 400 {
			p.Blocked.Add(1)
		}
		return
	}
	// Internal access credentials are handled by routeGate; CRS inspects only
	// requests about to be sent upstream, after successful access verification.
	if route.firewall != nil && route.firewall.waf != nil {
		matches, code, release := p.inspectRouteWAF(w, route, r)
		if release != nil {
			defer release()
		}
		securityHits = append(securityHits, matches...)
		if rejectProtection(code, 0) {
			return
		}
	}
	if hasDotDotPathSegment(r.URL) {
		outcome = "blocked"
		message += "；拒绝包含上级目录跳转的路径"
		p.Blocked.Add(1)
		http.Error(w, "请求路径无效", http.StatusBadRequest)
		return
	}
	outcome = "forwarded"
	logged.authResult = ""
	defer p.liveTraffic.begin(r.Context(), route.trafficID)()
	logged.traffic = &proxyTrafficCounter{live: &p.liveTraffic, history: p.traffic, route: &route.route, id: route.trafficID}
	if r.Body != nil && r.Body != http.NoBody {
		// Wrap after WAF inspection so replayed data is counted once.
		r.Body = trafficRequestBody{ReadCloser: r.Body, counter: logged.traffic}
	}
	route.handler.ServeHTTP(w, r)
}

func (r proxyRoute) allowed(remote string) bool {
	allowed, _ := r.firewallDecision(remote)
	return allowed
}

func (r proxyRoute) firewallDecision(remote string) (bool, FirewallHit) {
	if r.route.FirewallID == "" {
		return true, FirewallHit{}
	}
	if r.firewall == nil {
		return false, FirewallHit{ID: r.route.FirewallID, Kind: "unavailable", Reason: "绑定的防火墙不可用"}
	}
	host, ok := sourceIP(remote)
	addr, err := netip.ParseAddr(host)
	if !ok || err != nil {
		return false, FirewallHit{ID: r.firewall.id, Name: r.firewall.name, Kind: "invalid_source", Reason: "来源 IP 无效"}
	}
	return r.firewall.decision(addr.Unmap())
}

func writeMaintenanceResponse(w http.ResponseWriter, r *http.Request, route Route) {
	serviceName := strings.TrimSpace(route.Name)
	if serviceName == "" {
		serviceName = route.Host
	}
	notice := strings.TrimSpace(route.MaintenanceMessage)
	if notice == "" {
		notice = "该服务正在维护升级，请稍后再试。"
	}
	w.Header().Set("Retry-After", "60")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(accept, "application/json") && !strings.Contains(accept, "text/html") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprintf(w, "{\"status\":503,\"maintenance\":true,\"service\":%q,\"message\":%q}", serviceName, notice)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	escapedName := html.EscapeString(serviceName)
	escapedNotice := html.EscapeString(notice)
	escapedHost := html.EscapeString(route.Host)
	_, _ = io.WriteString(w, `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>服务维护中 · `+escapedName+`</title><style>:root{color-scheme:light dark;--bg:#f1f5f9;--card:#ffffff;--ink:#0f172a;--muted:#64748b;--line:#e2e8f0;--accent:#f59e0b;--pill:rgba(245,158,11,.14)}@media(prefers-color-scheme:dark){:root{--bg:#090d16;--card:#111827;--ink:#f8fafc;--muted:#94a3b8;--line:#1e293b;--accent:#fbbf24;--pill:rgba(251,191,36,.14)}}*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:var(--bg);color:var(--ink);font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif}.card{width:min(460px,100%);background:var(--card);border:1px solid var(--line);border-radius:16px;padding:28px;box-shadow:0 12px 32px rgba(15,23,42,.08)}.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;font-size:12px;font-weight:600;color:var(--accent);background:var(--pill)}.dot{width:7px;height:7px;border-radius:50%;background:currentColor}h1{margin:14px 0 8px;font-size:20px;line-height:1.35}p{margin:0;font-size:14px;line-height:1.6;color:var(--muted);overflow-wrap:anywhere}.meta{margin-top:20px;padding-top:14px;border-top:1px solid var(--line);display:flex;justify-content:space-between;gap:8px;font-size:12px;color:var(--muted);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;flex-wrap:wrap}</style></head><body><main class="card"><span class="pill"><span class="dot"></span>503 · 服务维护中</span><h1>`+escapedName+`</h1><p>`+escapedNotice+`</p><div class="meta"><span>`+escapedHost+`</span><span>GateHome</span></div></main></body></html>`)
}

func (s *Proxy) SetLogs(logs *Logs) { s.logs = logs }

func (p *Proxy) SetTraffic(traffic *Traffic) { p.traffic = traffic }

func hasDotDotPathSegment(u *url.URL) bool {
	if u == nil {
		return false
	}
	for _, raw := range []string{u.Path, u.EscapedPath()} {
		if raw == "" {
			continue
		}
		for _, seg := range strings.Split(raw, "/") {
			if seg == "" {
				continue
			}
			if decoded, err := url.PathUnescape(seg); err == nil {
				seg = decoded
			}
			if seg == ".." {
				return true
			}
		}
	}
	return false
}
