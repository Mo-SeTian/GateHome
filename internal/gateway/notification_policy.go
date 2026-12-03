package gateway

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type NotificationPolicy struct {
	QuietHoursEnabled bool      `json:"quiet_hours_enabled"`
	QuietStart        string    `json:"quiet_start,omitempty"`
	QuietEnd          string    `json:"quiet_end,omitempty"`
	DigestEnabled     bool      `json:"digest_enabled"`
	DigestFrequency   string    `json:"digest_frequency,omitempty"` // daily | weekly
	DigestTime        string    `json:"digest_time,omitempty"`      // HH:MM
	DigestWeekday     int       `json:"digest_weekday,omitempty"`   // 0=Sun..6=Sat
	LastDigestAt      time.Time `json:"last_digest_at,omitzero"`
}

func parseClockMinutes(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, errors.New("时间格式须为 HH:MM，例如 23:00")
	}
	hh, errH := strconv.Atoi(parts[0])
	mm, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, errors.New("时间须在 00:00 至 23:59 之间")
	}
	return hh*60 + mm, nil
}

func (p NotificationPolicy) normalized() NotificationPolicy {
	if strings.TrimSpace(p.QuietStart) == "" {
		p.QuietStart = "00:00"
	}
	if strings.TrimSpace(p.QuietEnd) == "" {
		p.QuietEnd = "08:00"
	}
	if strings.TrimSpace(p.DigestFrequency) == "" {
		p.DigestFrequency = "daily"
	}
	if strings.TrimSpace(p.DigestTime) == "" {
		p.DigestTime = "09:00"
	}
	return p
}

func (p NotificationPolicy) validate() error {
	if p.QuietHoursEnabled {
		startMin, err := parseClockMinutes(p.QuietStart)
		if err != nil {
			return errors.New("免打扰开始" + err.Error())
		}
		endMin, err := parseClockMinutes(p.QuietEnd)
		if err != nil {
			return errors.New("免打扰结束" + err.Error())
		}
		if startMin == endMin {
			return errors.New("免打扰开始与结束时间不能相同")
		}
	} else {
		if strings.TrimSpace(p.QuietStart) != "" {
			if _, err := parseClockMinutes(p.QuietStart); err != nil {
				return err
			}
		}
		if strings.TrimSpace(p.QuietEnd) != "" {
			if _, err := parseClockMinutes(p.QuietEnd); err != nil {
				return err
			}
		}
	}
	switch p.DigestFrequency {
	case "", "daily", "weekly":
	default:
		return errors.New("简报发送周期仅支持每日（daily）或每周（weekly）")
	}
	if p.DigestWeekday < 0 || p.DigestWeekday > 6 {
		return errors.New("每周发送日期须在周日(0)至周六(6)之间")
	}
	if p.DigestEnabled || strings.TrimSpace(p.DigestTime) != "" {
		if _, err := parseClockMinutes(p.DigestTime); err != nil {
			return errors.New("简报发送" + err.Error())
		}
	}
	return nil
}

func (p NotificationPolicy) inQuietHours(now time.Time) bool {
	if !p.QuietHoursEnabled {
		return false
	}
	p = p.normalized()
	startMin, errS := parseClockMinutes(p.QuietStart)
	endMin, errE := parseClockMinutes(p.QuietEnd)
	if errS != nil || errE != nil || startMin == endMin {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return cur >= startMin && cur < endMin
	}
	// Overnight range such as 23:00 -> 08:00
	return cur >= startMin || cur < endMin
}

func (p NotificationPolicy) digestDue(now time.Time) bool {
	if !p.DigestEnabled {
		return false
	}
	p = p.normalized()
	sendMin, err := parseClockMinutes(p.DigestTime)
	if err != nil {
		return false
	}
	localNow := now.Local()
	curMin := localNow.Hour()*60 + localNow.Minute()
	if curMin < sendMin {
		return false
	}
	if p.DigestFrequency == "weekly" && int(localNow.Weekday()) != p.DigestWeekday {
		return false
	}
	if !p.LastDigestAt.IsZero() {
		lastLocal := p.LastDigestAt.In(localNow.Location())
		y1, m1, d1 := lastLocal.Date()
		y2, m2, d2 := localNow.Date()
		if y1 == y2 && m1 == m2 && d1 == d2 {
			return false
		}
		if p.DigestFrequency == "weekly" && localNow.Sub(lastLocal) < 6*24*time.Hour {
			return false
		}
	}
	return true
}

func formatDigestBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	const unit = 1024.0
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	val := float64(n)
	for _, suffix := range []string{"KB", "MB", "GB", "TB"} {
		val /= unit
		if val < unit || suffix == "TB" {
			return fmt.Sprintf("%.2f %s", val, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func (a *Admin) buildDigestMessage(now time.Time) string {
	cfg := a.store.Snapshot().Config
	var parts []string
	parts = append(parts, fmt.Sprintf("时间：%s", now.Local().Format("2006-01-02 15:04")))

	if a.proxy != nil {
		reqCount := a.proxy.Requests.Load()
		blkCount := a.proxy.Blocked.Load()
		failCount := a.proxy.Failures.Load()
		parts = append(parts, fmt.Sprintf("反代运行：累计请求 %d 次，安全拦截 %d 次，异常 %d 次", reqCount, blkCount, failCount))
	}

	if a.certs != nil {
		var expiring []string
		for _, cert := range a.certs.Status() {
			if cert.Staging || cert.NotAfter.IsZero() {
				continue
			}
			days := int(cert.NotAfter.Sub(now).Hours() / 24)
			if days <= 14 {
				name := cert.Host
				if name == "" && len(cert.Domains) > 0 {
					name = cert.Domains[0]
				}
				if !cert.NotAfter.After(now) {
					expiring = append(expiring, name+"(已过期)")
				} else {
					expiring = append(expiring, fmt.Sprintf("%s(%d天)", name, max(0, days)))
				}
			}
		}
		if len(expiring) > 0 {
			parts = append(parts, "临期证书："+strings.Join(expiring, "、"))
		} else {
			parts = append(parts, fmt.Sprintf("SSL 证书：%d 项均处于安全有效期", len(cfg.ACME.Requests)))
		}
	}

	if a.mihomo != nil {
		analytics := a.mihomo.QueryAnalytics("24h", "", false)
		line := fmt.Sprintf("代理分流(24h)：总流量 %s（代理占比 %.1f%%，连接 %d）",
			formatDigestBytes(analytics.Summary.TotalBytes),
			analytics.Summary.ProxyRatio,
			analytics.Summary.Connections,
		)
		if len(analytics.Outbounds) > 0 {
			limit := min(3, len(analytics.Outbounds))
			top := make([]string, 0, limit)
			for i := 0; i < limit; i++ {
				node := analytics.Outbounds[i]
				top = append(top, fmt.Sprintf("%s %s", node.Name, formatDigestBytes(node.Total)))
			}
			line += "；Top 节点：" + strings.Join(top, " / ")
		}
		parts = append(parts, line)
	}

	return strings.Join(parts, "；")
}

func (a *Admin) enqueueDigest(now time.Time, manual bool) (string, error) {
	if a == nil || a.store == nil {
		return "", errors.New("存储尚未初始化")
	}
	msg := a.buildDigestMessage(now)
	event := webhookEvent{
		ID:       rand.Text(),
		Type:     "digest",
		Status:   "firing",
		Resource: "GateHome 运维简报",
		Message:  msg,
		Time:     now.UTC(),
	}
	err := a.store.changeWebhook(func(next *State) bool {
		if !manual && !next.NoticePolicy.digestDue(now) {
			return false
		}
		const historyLimit = 60
		next.NoticeHistory.Events = append(slices.Clip(next.NoticeHistory.Events), event)
		if len(next.NoticeHistory.Events) > historyLimit {
			next.NoticeHistory.Events = next.NoticeHistory.Events[len(next.NoticeHistory.Events)-historyLimit:]
		}
		if next.Alerts.Enabled {
			next.Alerts.enqueueEvent(event)
		}
		if next.WxPusher.Enabled {
			next.WxPusher.enqueueEvent(event)
		}
		next.NoticePolicy.LastDigestAt = now.UTC()
		return true
	})
	return msg, err
}

func (a *Admin) checkScheduledDigest(now time.Time) {
	if a == nil || a.store == nil {
		return
	}
	policy := a.store.Snapshot().NoticePolicy
	if !policy.digestDue(now) {
		return
	}
	_, _ = a.enqueueDigest(now, false)
}

func (a *Admin) getNotificationPolicy(w http.ResponseWriter, r *http.Request) {
	s := a.store.Snapshot()
	p := s.NoticePolicy.normalized()
	jsonResponse(w, 200, map[string]any{
		"quiet_hours_enabled": p.QuietHoursEnabled,
		"quiet_start":         p.QuietStart,
		"quiet_end":           p.QuietEnd,
		"digest_enabled":      p.DigestEnabled,
		"digest_frequency":    p.DigestFrequency,
		"digest_time":         p.DigestTime,
		"digest_weekday":      p.DigestWeekday,
		"last_digest_at":      p.LastDigestAt,
		"in_quiet_hours":      p.inQuietHours(time.Now()),
		"revision":            s.Revision,
	})
}

func (a *Admin) putNotificationPolicy(w http.ResponseWriter, r *http.Request) {
	var input struct {
		QuietHoursEnabled bool   `json:"quiet_hours_enabled"`
		QuietStart        string `json:"quiet_start"`
		QuietEnd          string `json:"quiet_end"`
		DigestEnabled     bool   `json:"digest_enabled"`
		DigestFrequency   string `json:"digest_frequency"`
		DigestTime        string `json:"digest_time"`
		DigestWeekday     int    `json:"digest_weekday"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	policy := NotificationPolicy{
		QuietHoursEnabled: input.QuietHoursEnabled,
		QuietStart:        strings.TrimSpace(input.QuietStart),
		QuietEnd:          strings.TrimSpace(input.QuietEnd),
		DigestEnabled:     input.DigestEnabled,
		DigestFrequency:   strings.TrimSpace(input.DigestFrequency),
		DigestTime:        strings.TrimSpace(input.DigestTime),
		DigestWeekday:     input.DigestWeekday,
	}.normalized()
	if err := policy.validate(); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	err := a.store.changeWebhook(func(next *State) bool {
		policy.LastDigestAt = next.NoticePolicy.LastDigestAt
		next.NoticePolicy = policy
		return true
	})
	if err != nil {
		apiError(w, 500, err.Error())
		return
	}
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "通知策略", OK: true, Message: "已更新免打扰与运维简报策略"})
	}
	a.getNotificationPolicy(w, r)
}

func (a *Admin) sendNotificationDigestNow(w http.ResponseWriter, r *http.Request) {
	msg, err := a.enqueueDigest(time.Now(), true)
	if err != nil {
		apiError(w, 500, err.Error())
		return
	}
	s := a.store.Snapshot()
	channels := 0
	if s.Alerts.Enabled {
		channels++
	}
	if s.WxPusher.Enabled {
		channels++
	}
	jsonResponse(w, 200, map[string]any{
		"ok":       true,
		"channels": channels,
		"message":  msg,
	})
}
