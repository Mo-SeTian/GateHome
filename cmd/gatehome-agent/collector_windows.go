//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	runRegistryName = `GateHomeAgent`
	driveFixed      = 3
)

var (
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procGetTickCount64     = kernel32.NewProc("GetTickCount64")
	procGetSystemTimes     = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
)

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

type staticHWInfo struct {
	OS         string
	CPUModel   string
	Cores      int
	Threads    int
	FreqGHz    float64
	RAMSpec    string
	GPUDefault string
}

type hostCollector struct {
	hostname   string
	staticInfo staticHWInfo
	staticDone bool

	hasPrevCPU bool
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64

	hasPrevNet bool
	prevNetTS  time.Time
	prevRx     uint64
	prevTx     uint64
}

func newHostCollector() *hostCollector {
	name, _ := os.Hostname()
	return &hostCollector{
		hostname: name,
	}
}

func installAutoStart(configPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		absExe = exe
	}
	cmd := fmt.Sprintf(`"%s" -config "%s"`, absExe, configPath)
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runRegistryPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(runRegistryName, cmd)
}

func isAutoStartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runRegistryPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	val, _, err := key.GetStringValue(runRegistryName)
	return err == nil && strings.TrimSpace(val) != ""
}

func uninstallAutoStart() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runRegistryPath, registry.SET_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	defer key.Close()
	err = key.DeleteValue(runRegistryName)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}

func fileTimeToUint64(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func getSystemTimesRaw() (idle, kernel, user uint64, ok bool) {
	var ftIdle, ftKernel, ftUser windows.Filetime
	r1, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&ftIdle)),
		uintptr(unsafe.Pointer(&ftKernel)),
		uintptr(unsafe.Pointer(&ftUser)),
	)
	if r1 == 0 {
		return 0, 0, 0, false
	}
	return fileTimeToUint64(ftIdle), fileTimeToUint64(ftKernel), fileTimeToUint64(ftUser), true
}

func (c *hostCollector) sampleCPUUsage() float64 {
	if !c.hasPrevCPU {
		if i, k, u, ok := getSystemTimesRaw(); ok {
			c.prevIdle, c.prevKernel, c.prevUser = i, k, u
			c.hasPrevCPU = true
			time.Sleep(300 * time.Millisecond)
		}
	}
	idle, kernel, user, ok := getSystemTimesRaw()
	if !ok || !c.hasPrevCPU {
		return 0
	}
	dIdle := idle - c.prevIdle
	dKernel := kernel - c.prevKernel
	dUser := user - c.prevUser
	c.prevIdle, c.prevKernel, c.prevUser = idle, kernel, user

	total := dKernel + dUser
	if total == 0 || dIdle > total {
		return 0
	}
	busy := total - dIdle
	return round1(float64(busy) / float64(total) * 100.0)
}

func sampleUptimeSeconds() int64 {
	r1, _, _ := procGetTickCount64.Call()
	return int64(r1 / 1000)
}

func sampleRAM(spec string) ramStats {
	var mem memoryStatusEx
	mem.dwLength = uint32(unsafe.Sizeof(mem))
	r1, _, _ := procGlobalMemoryStatus.Call(uintptr(unsafe.Pointer(&mem)))
	if r1 == 0 || mem.ullTotalPhys == 0 {
		return ramStats{Spec: spec}
	}
	const gb = 1024 * 1024 * 1024
	totalGB := round1(float64(mem.ullTotalPhys) / gb)
	usedBytes := mem.ullTotalPhys - mem.ullAvailPhys
	usedGB := round1(float64(usedBytes) / gb)
	usage := round1(float64(usedBytes) / float64(mem.ullTotalPhys) * 100.0)
	return ramStats{
		UsedGB:  usedGB,
		TotalGB: totalGB,
		Usage:   usage,
		Spec:    spec,
	}
}

func sampleFixedDisks() []diskStats {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []diskStats
	const gb = 1024 * 1024 * 1024
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if windows.GetDriveType(rootPtr) != driveFixed {
			continue
		}
		var freeAvail, totalBytes, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(rootPtr, &freeAvail, &totalBytes, &totalFree); err != nil || totalBytes == 0 {
			continue
		}
		volBuf := make([]uint16, 128)
		_ = windows.GetVolumeInformation(rootPtr, &volBuf[0], uint32(len(volBuf)), nil, nil, nil, nil, 0)
		volName := strings.TrimSpace(windows.UTF16ToString(volBuf))
		label := fmt.Sprintf("本地磁盘 %s:", letter)
		if strings.EqualFold(letter, "C") && volName == "" {
			label = "系统盘 C:"
		} else if volName != "" {
			label = fmt.Sprintf("%s (%s:)", volName, letter)
		}
		usedBytes := totalBytes - totalFree
		out = append(out, diskStats{
			Label:   label,
			Mount:   letter + ":",
			UsedGB:  round1(float64(usedBytes) / gb),
			TotalGB: round1(float64(totalBytes) / gb),
			Usage:   round1(float64(usedBytes) / float64(totalBytes) * 100.0),
		})
	}
	return out
}

func sampleHardwareNetOctets() (rxBytes, txBytes uint64, ok bool) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &table); err != nil || table == nil {
		return 0, 0, false
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	rows := unsafe.Slice(&table.Table[0], int(table.NumEntries))
	for i := range rows {
		r := &rows[i]
		// Only count physical hardware Ethernet (6) / Wi-Fi (71) adapters that are UP.
		// InterfaceAndOperStatusFlags bit 0 (0x01) = HardwareInterface.
		if (r.InterfaceAndOperStatusFlags&0x01) == 0 || r.OperStatus != 1 {
			continue
		}
		if r.Type != 6 && r.Type != 71 {
			continue
		}
		rxBytes += r.InOctets
		txBytes += r.OutOctets
	}
	return rxBytes, txBytes, true
}

func (c *hostCollector) sampleNet() netStats {
	rx, tx, ok := sampleHardwareNetOctets()
	now := time.Now()
	if !ok {
		return netStats{}
	}
	if !c.hasPrevNet || rx < c.prevRx || tx < c.prevTx {
		c.hasPrevNet = true
		c.prevNetTS = now
		c.prevRx = rx
		c.prevTx = tx
		return netStats{}
	}
	sec := now.Sub(c.prevNetTS).Seconds()
	if sec <= 0.1 {
		return netStats{}
	}
	const mb = 1024 * 1024
	out := netStats{
		RxMBps: round2(float64(rx-c.prevRx) / sec / mb),
		TxMBps: round2(float64(tx-c.prevTx) / sec / mb),
	}
	c.prevNetTS = now
	c.prevRx = rx
	c.prevTx = tx
	return out
}

func readRegistryStaticFallback() staticHWInfo {
	info := staticHWInfo{
		OS:      "Windows",
		Cores:   runtime.NumCPU(),
		Threads: runtime.NumCPU(),
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		prod, _, _ := k.GetStringValue("ProductName")
		disp, _, _ := k.GetStringValue("DisplayVersion")
		k.Close()
		if prod != "" {
			info.OS = strings.TrimSpace(prod + " " + disp)
		}
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		cpuName, _, _ := k.GetStringValue("ProcessorNameString")
		mhz, _, mErr := k.GetIntegerValue("~MHz")
		k.Close()
		if cpuName != "" {
			info.CPUModel = strings.TrimSpace(cpuName)
		}
		if mErr == nil && mhz > 0 {
			info.FreqGHz = round2(float64(mhz) / 1000.0)
		}
	}
	return info
}

func (c *hostCollector) ensureStaticInfo(ctx context.Context) staticHWInfo {
	if c.staticDone {
		return c.staticInfo
	}
	c.staticDone = true
	info := readRegistryStaticFallback()

	psCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	psCmd := `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; $OutputEncoding = [System.Text.Encoding]::UTF8; $os=(Get-CimInstance Win32_OperatingSystem -ErrorAction SilentlyContinue).Caption; $cpu=Get-CimInstance Win32_Processor -ErrorAction SilentlyContinue | Select-Object -First 1; $ram=Get-CimInstance Win32_PhysicalMemory -ErrorAction SilentlyContinue | Select-Object -First 1; $gpu=(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue | Where-Object {$_.Name -notmatch 'Microsoft Basic'} | Select-Object -First 1).Name; @{os=$os;cpu=$cpu.Name;cores=$cpu.NumberOfCores;threads=$cpu.NumberOfLogicalProcessors;mhz=$cpu.MaxClockSpeed;ram_speed=$ram.ConfiguredClockSpeed;gpu=$gpu} | ConvertTo-Json -Compress`
	cmd := exec.CommandContext(psCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if raw, err := cmd.Output(); err == nil {
		raw = bytes.TrimPrefix(bytes.TrimSpace(raw), []byte("\xef\xbb\xbf"))
		var parsed struct {
			OS       string `json:"os"`
			CPU      string `json:"cpu"`
			Cores    int    `json:"cores"`
			Threads  int    `json:"threads"`
			MHz      int    `json:"mhz"`
			RAMSpeed int    `json:"ram_speed"`
			GPU      string `json:"gpu"`
		}
		if json.Unmarshal(raw, &parsed) == nil {
			if s := strings.TrimSpace(parsed.OS); s != "" {
				info.OS = strings.TrimPrefix(s, "Microsoft ")
			}
			if s := strings.TrimSpace(parsed.CPU); s != "" {
				info.CPUModel = s
			}
			if parsed.Cores > 0 {
				info.Cores = parsed.Cores
			}
			if parsed.Threads > 0 {
				info.Threads = parsed.Threads
			}
			if parsed.MHz > 0 {
				info.FreqGHz = round2(float64(parsed.MHz) / 1000.0)
			}
			if parsed.RAMSpeed > 0 {
				info.RAMSpec = fmt.Sprintf("%d MT/s", parsed.RAMSpeed)
			}
			if s := strings.TrimSpace(parsed.GPU); s != "" {
				info.GPUDefault = s
			}
		}
	}
	c.staticInfo = info
	return info
}

func sampleGPU(ctx context.Context, fallbackModel string) gpuStats {
	smiCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(smiCtx, "nvidia-smi",
		"--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw",
		"--format=csv,noheader,nounits",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil {
		if gpu, ok := parseNvidiaSMIOutput(string(out)); ok {
			return gpu
		}
	}
	return gpuStats{Model: fallbackModel}
}

func (c *hostCollector) Collect(ctx context.Context) agentReport {
	hw := c.ensureStaticInfo(ctx)
	uptime := sampleUptimeSeconds()
	bootAt := time.Now().UTC().Add(-time.Duration(uptime) * time.Second).Format(time.RFC3339)
	ip, mac := detectPreferredLANIP()

	return agentReport{
		Hostname:      c.hostname,
		OS:            hw.OS,
		AgentVersion:  "gatehome-agent v" + version,
		IP:            ip,
		MAC:           mac,
		BootTime:      bootAt,
		UptimeSeconds: uptime,
		CPU: cpuStats{
			Model:   hw.CPUModel,
			Cores:   hw.Cores,
			Threads: hw.Threads,
			Usage:   c.sampleCPUUsage(),
			FreqGHz: hw.FreqGHz,
		},
		GPU:   sampleGPU(ctx, hw.GPUDefault),
		RAM:   sampleRAM(hw.RAMSpec),
		Disks: sampleFixedDisks(),
		Net:   c.sampleNet(),
	}
}
