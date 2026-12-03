package gateway

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
)

func buildWOLMagicPacket(macStr string) ([]byte, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(macStr))
	if err != nil || len(hw) != 6 {
		return nil, errors.New("WOL 网卡 MAC 地址格式无效，示例：AA:BB:CC:DD:EE:FF")
	}
	packet := make([]byte, 102)
	for i := 0; i < 6; i++ {
		packet[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(packet[6+i*6:], hw)
	}
	return packet, nil
}

func normalizeWOLBroadcast(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "255.255.255.255:9", nil
	}
	host := trimmed
	portStr := "9"
	if strings.Contains(trimmed, ":") {
		h, p, err := net.SplitHostPort(trimmed)
		if err != nil {
			return "", errors.New("WOL 广播地址格式无效，示例：192.168.1.255 或 192.168.1.255:9")
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 || strings.TrimSpace(h) == "" {
			return "", errors.New("WOL 广播端口须在 1–65535 之间")
		}
		host = strings.TrimSpace(h)
		portStr = p
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is4() || !(addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLoopback() || addr.String() == "255.255.255.255") {
		return "", errors.New("WOL 广播地址须为局域网 IPv4 地址（或 255.255.255.255）")
	}
	return net.JoinHostPort(addr.String(), portStr), nil
}

func sendWOLPacket(macStr, broadcast string) error {
	packet, err := buildWOLMagicPacket(macStr)
	if err != nil {
		return err
	}
	target, err := normalizeWOLBroadcast(broadcast)
	if err != nil {
		return err
	}
	conn, err := net.Dial("udp", target)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write(packet)
	return err
}

func (a *Admin) wakeRoute(w http.ResponseWriter, r *http.Request) {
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
	if strings.TrimSpace(route.WOLMAC) == "" {
		apiError(w, 400, "该反代路由未配置 WOL 网卡 MAC 地址")
		return
	}
	target, _ := normalizeWOLBroadcast(route.WOLBroadcast)
	if err := sendWOLPacket(route.WOLMAC, route.WOLBroadcast); err != nil {
		if a.logs != nil {
			a.logs.Add(LogEntry{Category: "admin", Action: "网络唤醒", Target: route.Name, OK: false, Message: err.Error()})
		}
		apiError(w, 500, "发送唤醒魔术包失败: "+err.Error())
		return
	}
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "网络唤醒", Target: route.Name, OK: true, Message: "已发送 WOL 魔术包至 " + route.WOLMAC + " (" + target + ")"})
	}
	jsonResponse(w, 200, map[string]any{
		"ok":        true,
		"route_id":  route.ID,
		"mac":       strings.TrimSpace(route.WOLMAC),
		"broadcast": target,
		"message":   "已发送局域网唤醒魔术包，正在等待主机上线",
	})
}
