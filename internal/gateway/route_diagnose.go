package gateway

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type routeDiagnoseStep struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Status     string `json:"status"` // ok, warn, error
	Detail     string `json:"detail"`
	Suggestion string `json:"suggestion,omitempty"`
}

type routeDiagnoseResult struct {
	RouteID   string              `json:"route_id"`
	Host      string              `json:"host"`
	Upstream  string              `json:"upstream"`
	ClientIP  string              `json:"client_ip"`
	CheckedAt time.Time           `json:"checked_at"`
	Summary   string              `json:"summary"` // ok, warn, error
	Steps     []routeDiagnoseStep `json:"steps"`
}

func (a *Admin) knownPublicIPs() map[string]bool {
	known := map[string]bool{}
	if a == nil || a.jobs == nil {
		return known
	}
	a.jobs.mu.Lock()
	defer a.jobs.mu.Unlock()
	for _, entry := range a.jobs.ips {
		if entry == nil {
			continue
		}
		if entry.Status.IPv4.Address.IsValid() {
			known[entry.Status.IPv4.Address.Unmap().String()] = true
		}
		if entry.Status.IPv6.Address.IsValid() {
			known[entry.Status.IPv6.Address.Unmap().String()] = true
		}
	}
	return known
}

func certMatchesRouteHost(domains []string, host string) bool {
	target := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if target == "" {
		return false
	}
	for _, raw := range domains {
		pattern := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
		if pattern == "" {
			continue
		}
		if pattern == target {
			return true
		}
		if strings.HasPrefix(pattern, "*.") {
			suffix := strings.TrimPrefix(pattern, "*.")
			if strings.HasSuffix(target, "."+suffix) && strings.Count(target, ".") == strings.Count(suffix, ".")+1 {
				return true
			}
		}
	}
	return false
}

func (a *Admin) diagnoseRouteDNS(ctx context.Context, host string) routeDiagnoseStep {
	step := routeDiagnoseStep{ID: "dns", Title: "域名 DNS 解析"}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(lookupCtx, "ip", host)
	if err != nil || len(ips) == 0 {
		step.Status = "warn"
		step.Detail = fmt.Sprintf("当前服务器未能解析域名 %s", host)
		if err != nil {
			step.Detail += "（" + err.Error() + "）"
		}
		step.Suggestion = "请确认公网 DNS 或 DDNS 已为该域名添加 A/AAAA 记录；若仅在内网 hosts 使用可忽略此提示。"
		return step
	}
	resolved := make([]string, 0, len(ips))
	for _, ip := range ips {
		resolved = append(resolved, ip.Unmap().String())
	}
	known := a.knownPublicIPs()
	if len(known) > 0 {
		matched := false
		for _, ip := range resolved {
			if known[ip] {
				matched = true
				break
			}
		}
		if !matched {
			step.Status = "warn"
			step.Detail = fmt.Sprintf("解析到 %s，但与 DDNS 当前检测到的本机公网 IP 不一致", strings.Join(resolved, ", "))
			step.Suggestion = "若使用 CDN 代理（如 Cloudflare 小云朵）属正常现象；否则请检查 DDNS 同步记录或端口转发出口。"
			return step
		}
	}
	step.Status = "ok"
	if len(known) > 0 {
		step.Detail = fmt.Sprintf("已解析到 %s（与 DDNS 检测公网 IP 一致）", strings.Join(resolved, ", "))
	} else {
		step.Detail = fmt.Sprintf("已解析到 %s", strings.Join(resolved, ", "))
	}
	return step
}

func (a *Admin) diagnoseRouteTLS(route Route, now time.Time) routeDiagnoseStep {
	step := routeDiagnoseStep{ID: "tls", Title: "TLS 证书匹配"}
	if !route.TLS {
		step.Status = "ok"
		step.Detail = "当前为 HTTP 规则，无需匹配 HTTPS 证书"
		return step
	}
	if a.certs == nil {
		step.Status = "warn"
		step.Detail = "证书管理器尚未就绪"
		return step
	}
	var best *CertificateStatus
	for _, cert := range a.certs.Status() {
		matches := certMatchesRouteHost(cert.Domains, route.Host) || strings.EqualFold(cert.Host, route.Host)
		if !matches {
			continue
		}
		copyCert := cert
		if best == nil || (copyCert.Ready && !best.Ready) || copyCert.NotAfter.After(best.NotAfter) {
			best = &copyCert
		}
	}
	if best == nil {
		step.Status = "error"
		step.Detail = fmt.Sprintf("未找到匹配域名 %s 的可用证书", route.Host)
		step.Suggestion = "请前往「安全与证书 → SSL 证书」为该域名或泛域名 *.example.com 申请证书。"
		return step
	}
	if !best.Ready {
		step.Status = "error"
		step.Detail = fmt.Sprintf("匹配证书（%s）尚未签发就绪", strings.Join(best.Domains, ", "))
		step.Suggestion = "请检查 ACME 申请任务日志与 DNS API 凭据，待证书签发完成后重试。"
		return step
	}
	days := int(best.NotAfter.Sub(now).Hours() / 24)
	if !best.NotAfter.After(now) {
		step.Status = "error"
		step.Detail = fmt.Sprintf("匹配证书已于 %s 过期", best.NotAfter.Local().Format("2006-01-02"))
		step.Suggestion = "请立即在证书管理页触发续期任务。"
		return step
	}
	if days <= 7 {
		step.Status = "warn"
		step.Detail = fmt.Sprintf("证书即将到期（剩余 %d 天，至 %s）", max(0, days), best.NotAfter.Local().Format("2006-01-02"))
		step.Suggestion = "请确认 ACME 自动续期正常运行。"
		return step
	}
	step.Status = "ok"
	step.Detail = fmt.Sprintf("证书有效（%s，剩余 %d 天）", strings.Join(best.Domains, ", "), days)
	return step
}

func (a *Admin) diagnoseRouteUpstream(ctx context.Context, route Route) routeDiagnoseStep {
	step := routeDiagnoseStep{ID: "upstream", Title: "上游连通性与 TLS 握手"}
	probe := probeServiceHealthWithTLS(ctx, route.Upstream, route.Host, route.UpstreamInsecureSkipVerify, nil, nil)
	if probe.Healthy {
		step.Status = "ok"
		step.Detail = fmt.Sprintf("%s（耗时 %d ms）：%s", probe.Label, probe.DurationMS, probe.Message)
		return step
	}
	step.Status = "error"
	step.Detail = fmt.Sprintf("%s：%s", probe.Label, probe.Message)
	lowerMsg := strings.ToLower(probe.Message)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(route.Upstream)), "https://") &&
		!route.UpstreamInsecureSkipVerify &&
		(probe.State == "tls_error" || strings.Contains(lowerMsg, "tls") || strings.Contains(lowerMsg, "x509") || strings.Contains(probe.Label, "证书")) {
		step.Suggestion = "上游使用了自签名或域名不匹配的 HTTPS 证书。请在编辑该路由时勾选「忽略上游自签证书（适用于 PVE / NAS 等内网 HTTPS）」。"
	} else if strings.Contains(lowerMsg, "http") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(route.Upstream)), "http://") {
		step.Suggestion = "若后端强制跳转到 HTTPS（如 PVE 8006），请将上游协议改为 https:// 并勾选「忽略上游自签证书」。"
	} else {
		step.Suggestion = "请确认上游地址、端口、后端服务运行状态以及本机与上游之间的内网防火墙放行。"
	}
	return step
}

func (a *Admin) diagnoseRouteFirewall(r *http.Request, cfg Config, route Route) (string, routeDiagnoseStep) {
	step := routeDiagnoseStep{ID: "firewall", Title: "防火墙与封禁策略"}
	req := r
	var trusted []netip.Prefix
	if a.proxy != nil {
		trusted, _ = a.proxy.trustedProxies.Load().([]netip.Prefix)
	}
	if len(trusted) > 0 {
		req = proxySourceRequest(r, trusted)
	}
	ipStr, ok := sourceIP(req.RemoteAddr)
	if !ok {
		ipStr = remoteIP(req.RemoteAddr)
	}
	addr, addrErr := netip.ParseAddr(ipStr)
	ruleKey := routeKey(route)
	if a.proxy != nil && a.proxy.defense != nil && addrErr == nil {
		if b, blocked := a.proxy.defense.blocked(ruleKey, addr.Unmap().String()); blocked {
			step.Status = "error"
			step.Detail = fmt.Sprintf("当前来访 IP %s 已被访问保护自动冻结：%s", addr.Unmap().String(), b.Reason)
			step.Suggestion = "请前往「安全与证书 → 封禁列表」解冻该 IP。"
			return addr.Unmap().String(), step
		}
	}
	if route.FirewallID == "" {
		step.Status = "ok"
		step.Detail = fmt.Sprintf("未绑定防火墙规则，来自 %s 的请求默认放行", ipStr)
		return ipStr, step
	}
	var firewalls map[string]*compiledFirewall
	if a.proxy != nil {
		firewalls, _ = a.proxy.firewalls.Load().(map[string]*compiledFirewall)
	}
	if firewalls == nil && a.proxy != nil {
		if prepared, err := a.proxy.prepareFirewalls(cfg); err == nil {
			firewalls = prepared
		}
	}
	fw := firewalls[route.FirewallID]
	if fw == nil {
		step.Status = "warn"
		step.Detail = fmt.Sprintf("路由绑定了防火墙（ID: %s），但当前运行时未加载", route.FirewallID)
		step.Suggestion = "请保存路由配置或重启网关使防火墙生效。"
		return ipStr, step
	}
	if addrErr != nil {
		step.Status = "warn"
		step.Detail = fmt.Sprintf("无法解析当前管理端来访 IP（%s），无法模拟评估防火墙「%s」", ipStr, fw.name)
		return ipStr, step
	}
	allowed, hit := fw.decision(addr.Unmap())
	if !allowed {
		step.Status = "warn"
		step.Detail = fmt.Sprintf("当前管理端 IP %s 会被防火墙「%s」拦截（%s）", addr.Unmap().String(), fw.name, hit.Reason)
		step.Suggestion = "若这是预期限制外网/内网的策略可忽略；若需要从当前网络访问，请将该 IP 加入防火墙白名单。"
		return addr.Unmap().String(), step
	}
	step.Status = "ok"
	step.Detail = fmt.Sprintf("当前来访 IP %s 可通过防火墙「%s」", addr.Unmap().String(), fw.name)
	return addr.Unmap().String(), step
}

func (a *Admin) diagnoseRoute(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg := a.store.Snapshot().Config
	var route Route
	found := false
	for _, item := range cfg.Routes {
		if item.ID == id {
			route = item
			found = true
			break
		}
	}
	if !found {
		apiError(w, 404, "未找到对应的反代路由")
		return
	}
	now := time.Now()
	dnsStep := a.diagnoseRouteDNS(r.Context(), route.Host)
	tlsStep := a.diagnoseRouteTLS(route, now)
	upstreamStep := a.diagnoseRouteUpstream(r.Context(), route)
	clientIP, fwStep := a.diagnoseRouteFirewall(r, cfg, route)
	steps := []routeDiagnoseStep{dnsStep, tlsStep, upstreamStep, fwStep}
	summary := "ok"
	for _, st := range steps {
		if st.Status == "error" {
			summary = "error"
			break
		}
		if st.Status == "warn" {
			summary = "warn"
		}
	}
	jsonResponse(w, 200, routeDiagnoseResult{
		RouteID:   route.ID,
		Host:      route.Host,
		Upstream:  route.Upstream,
		ClientIP:  clientIP,
		CheckedAt: now.UTC(),
		Summary:   summary,
		Steps:     steps,
	})
}
