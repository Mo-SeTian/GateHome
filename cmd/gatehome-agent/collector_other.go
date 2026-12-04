//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
	"runtime"
	"time"
)

type hostCollector struct {
	started time.Time
}

func newHostCollector() *hostCollector {
	return &hostCollector{started: time.Now().UTC()}
}

func installAutoStart(_ string) error {
	return errors.New("当前非 Windows 系统，仅在 Windows 下支持写入开机自启注册表")
}

func isAutoStartEnabled() bool {
	return false
}

func uninstallAutoStart() error {
	return errors.New("当前非 Windows 系统，仅在 Windows 下支持管理开机自启注册表")
}

func (c *hostCollector) Collect(_ context.Context) agentReport {
	hostname, _ := os.Hostname()
	ip, mac := detectPreferredLANIP()
	uptime := int64(time.Since(c.started).Seconds())
	if uptime < 1 {
		uptime = 1
	}
	return agentReport{
		Hostname:      hostname,
		OS:            runtime.GOOS + "/" + runtime.GOARCH,
		AgentVersion:  "gatehome-agent v" + version,
		IP:            ip,
		MAC:           mac,
		BootTime:      c.started.Format(time.RFC3339),
		UptimeSeconds: uptime,
		CPU: cpuStats{
			Model:   runtime.GOARCH + " CPU",
			Cores:   runtime.NumCPU(),
			Threads: runtime.NumCPU(),
		},
	}
}
