package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "1.0.0"

type agentConfig struct {
	Server          string `json:"server"`
	Token           string `json:"token"`
	IntervalSeconds int    `json:"interval_seconds"`
}

type cpuStats struct {
	Model   string  `json:"model,omitempty"`
	Cores   int     `json:"cores,omitempty"`
	Threads int     `json:"threads,omitempty"`
	Usage   float64 `json:"usage"`
	FreqGHz float64 `json:"freq_ghz,omitempty"`
	TempC   float64 `json:"temp_c,omitempty"`
}

type gpuStats struct {
	Model       string  `json:"model,omitempty"`
	Usage       float64 `json:"usage"`
	VRAMUsedGB  float64 `json:"vram_used_gb,omitempty"`
	VRAMTotalGB float64 `json:"vram_total_gb,omitempty"`
	TempC       float64 `json:"temp_c,omitempty"`
	PowerW      float64 `json:"power_w,omitempty"`
}

type ramStats struct {
	UsedGB  float64 `json:"used_gb"`
	TotalGB float64 `json:"total_gb"`
	Usage   float64 `json:"usage"`
	Spec    string  `json:"spec,omitempty"`
}

type diskStats struct {
	Label   string  `json:"label"`
	Mount   string  `json:"mount,omitempty"`
	UsedGB  float64 `json:"used_gb"`
	TotalGB float64 `json:"total_gb"`
	Usage   float64 `json:"usage"`
}

type netStats struct {
	RxMBps float64 `json:"rx_mbps"`
	TxMBps float64 `json:"tx_mbps"`
}

type agentReport struct {
	Event         string      `json:"event,omitempty"`
	Hostname      string      `json:"hostname,omitempty"`
	OS            string      `json:"os,omitempty"`
	AgentVersion  string      `json:"agent_version,omitempty"`
	IP            string      `json:"ip,omitempty"`
	MAC           string      `json:"mac,omitempty"`
	BootTime      string      `json:"boot_time,omitempty"`
	UptimeSeconds int64       `json:"uptime_seconds,omitempty"`
	CPU           cpuStats    `json:"cpu"`
	GPU           gpuStats    `json:"gpu"`
	RAM           ramStats    `json:"ram"`
	Disks         []diskStats `json:"disks,omitempty"`
	Net           netStats    `json:"net"`
}

type reportResponse struct {
	OK       bool   `json:"ok"`
	HostID   string `json:"host_id"`
	Interval int    `json:"interval"`
}

func defaultConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "agent.json"
	}
	return filepath.Join(filepath.Dir(exe), "agent.json")
}

func loadConfig(path string) (agentConfig, error) {
	var cfg agentConfig
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func resolveConfig(cfgPath, serverFlag, tokenFlag string, intervalFlag int) (agentConfig, string, error) {
	if cfgPath == "" {
		cfgPath = defaultConfigPath()
	}
	var cfg agentConfig
	if loaded, err := loadConfig(cfgPath); err == nil {
		cfg = loaded
	} else if !errors.Is(err, os.ErrNotExist) {
		return cfg, cfgPath, fmt.Errorf("读取配置文件 %s 失败: %w", cfgPath, err)
	}
	if s := strings.TrimSpace(serverFlag); s != "" {
		cfg.Server = s
	}
	if t := strings.TrimSpace(tokenFlag); t != "" {
		cfg.Token = t
	}
	if intervalFlag > 0 {
		cfg.IntervalSeconds = intervalFlag
	}
	if cfg.IntervalSeconds < 10 {
		if cfg.IntervalSeconds == 0 {
			cfg.IntervalSeconds = 30
		} else {
			cfg.IntervalSeconds = 10
		}
	}
	if cfg.IntervalSeconds > 300 {
		cfg.IntervalSeconds = 300
	}
	cfg.Server = strings.TrimRight(strings.TrimSpace(cfg.Server), "/")
	cfg.Token = strings.TrimSpace(cfg.Token)
	return cfg, cfgPath, nil
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10.0
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100.0
}

func parseNvidiaNumber(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(strings.ToUpper(s), "N/A") || strings.Contains(s, "Not Supported") {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

// parseNvidiaSMIOutput parses the first GPU line from:
// nvidia-smi --query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw --format=csv,noheader,nounits
func parseNvidiaSMIOutput(raw string) (gpuStats, bool) {
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 5 {
			continue
		}
		out := gpuStats{
			Model:       strings.TrimSpace(parts[0]),
			Usage:       round1(parseNvidiaNumber(parts[1])),
			VRAMUsedGB:  round1(parseNvidiaNumber(parts[2]) / 1024.0),
			VRAMTotalGB: round1(parseNvidiaNumber(parts[3]) / 1024.0),
			TempC:       round1(parseNvidiaNumber(parts[4])),
		}
		if len(parts) >= 6 {
			out.PowerW = round1(parseNvidiaNumber(parts[5]))
		}
		if out.Model != "" || out.VRAMTotalGB > 0 {
			return out, true
		}
	}
	return gpuStats{}, false
}

func detectPreferredLANIP() (string, string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			mac := ""
			if len(iface.HardwareAddr) == 6 {
				mac = strings.ToUpper(iface.HardwareAddr.String())
			}
			return ip4.String(), mac
		}
	}
	return "", ""
}

func sendReport(ctx context.Context, client *http.Client, cfg agentConfig, rep agentReport) (int, error) {
	body, err := json.Marshal(rep)
	if err != nil {
		return 0, err
	}
	endpoint := cfg.Server + "/api/agent/report"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.Token)

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed reportResponse
	_ = json.Unmarshal(raw, &parsed)
	return parsed.Interval, nil
}

func main() {
	serverFlag := flag.String("server", "", "GateHome 管理端地址，例如 https://gate.example.com")
	tokenFlag := flag.String("token", "", "主机 Agent 身份令牌")
	intervalFlag := flag.Int("interval", 0, "汇报间隔秒数 (10–300)")
	configFlag := flag.String("config", "", "agent.json 配置文件路径")
	installFlag := flag.Bool("install", false, "注册当前用户开机自启（Windows 注册表 Run）")
	uninstallFlag := flag.Bool("uninstall", false, "取消开机自启")
	onceFlag := flag.Bool("once", false, "采集并上报一次后立即退出")
	noTrayFlag := flag.Bool("no-tray", false, "不显示系统托盘图标，仅后台运行")
	versionFlag := flag.Bool("version", false, "显示版本信息")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("gatehome-agent v%s\n", version)
		return
	}
	if *uninstallFlag {
		if err := uninstallAutoStart(); err != nil {
			log.Fatalf("取消开机自启失败: %v", err)
		}
		fmt.Println("已取消 GateHome Agent 开机自启")
		return
	}

	cfg, cfgPath, err := resolveConfig(*configFlag, *serverFlag, *tokenFlag, *intervalFlag)
	if err != nil {
		showInfoMessageBox("GateHome 主机监控", err.Error(), true)
		log.Fatal(err)
	}

	if *installFlag {
		absCfg, err := filepath.Abs(cfgPath)
		if err != nil {
			absCfg = cfgPath
		}
		if cfg.Server != "" && cfg.Token != "" {
			if _, statErr := os.Stat(absCfg); errors.Is(statErr, os.ErrNotExist) {
				if raw, mErr := json.MarshalIndent(cfg, "", "  "); mErr == nil {
					_ = os.WriteFile(absCfg, raw, 0600)
				}
			}
		}
		if err := installAutoStart(absCfg); err != nil {
			log.Fatalf("设置开机自启失败: %v", err)
		}
		fmt.Println("已设置 GateHome Agent 开机自启")
		return
	}

	if cfg.Server == "" || cfg.Token == "" {
		msg := fmt.Sprintf("未找到有效的服务配置，请在程序同目录放入 agent.json：\n%s\n\n可在 GateHome「局域网主机 → Windows 小软件」弹窗中复制 agent.json 或一键安装命令。", cfgPath)
		showInfoMessageBox("GateHome 主机监控", msg, true)
		log.Fatalf("缺少 server 或 token 配置，请传入 -server 与 -token 或准备 %s", cfgPath)
	}

	collector := newHostCollector()
	client := &http.Client{Timeout: 10 * time.Second}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	reportOnce := func(updateStatus func(statusLine, tooltip string)) int {
		rep := collector.Collect(ctx)
		newInterval, err := sendReport(ctx, client, cfg, rep)
		if err != nil {
			log.Printf("上报状态失败: %v", err)
			if updateStatus != nil {
				updateStatus("状态：连接失败（自动重试中）", "GateHome 主机监控 - 连接失败")
			}
			return 0
		}
		if updateStatus != nil {
			nowStr := time.Now().Format("15:04:05")
			updateStatus(
				fmt.Sprintf("状态：已连接 · 上次 %s", nowStr),
				fmt.Sprintf("GateHome 监控 - 在线 (CPU %.0f%% | 内存 %.0f%%)", rep.CPU.Usage, rep.RAM.Usage),
			)
		}
		return newInterval
	}

	sendOffline := func() {
		offCtx, offCancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer offCancel()
		offClient := &http.Client{Timeout: 1500 * time.Millisecond}
		_, _ = sendReport(offCtx, offClient, cfg, agentReport{
			Event:        "offline",
			AgentVersion: version,
		})
	}

	if *onceFlag {
		_ = reportOnce(nil)
		return
	}

	triggerCh := make(chan struct{}, 1)
	worker := func(updateStatus func(statusLine, tooltip string)) {
		if next := reportOnce(updateStatus); next >= 10 && next <= 300 {
			cfg.IntervalSeconds = next
		}
		ticker := time.NewTicker(time.Duration(cfg.IntervalSeconds) * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-triggerCh:
				if next := reportOnce(updateStatus); next >= 10 && next <= 300 && next != cfg.IntervalSeconds {
					cfg.IntervalSeconds = next
					ticker.Reset(time.Duration(cfg.IntervalSeconds) * time.Second)
				}
			case <-ticker.C:
				if next := reportOnce(updateStatus); next >= 10 && next <= 300 && next != cfg.IntervalSeconds {
					cfg.IntervalSeconds = next
					ticker.Reset(time.Duration(cfg.IntervalSeconds) * time.Second)
				}
			}
		}
	}

	if *noTrayFlag {
		worker(nil)
		return
	}
	runWithTray(ctx, cancel, cfgPath, triggerCh, sendOffline, worker)
}
