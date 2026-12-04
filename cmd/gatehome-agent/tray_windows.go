//go:build windows

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDestroy             = 0x0002
	wmEndSession          = 0x0016
	wmPowerBroadcast      = 0x0218
	wmCommand             = 0x0111
	wmNull                = 0x0000
	wmLButtonUp           = 0x0202
	wmRButtonUp           = 0x0205
	wmTrayEvent           = 0x8001 // WM_APP + 1
	wmTrayUpdate          = 0x8002 // WM_APP + 2
	pbtApmSuspend         = 0x0004
	pbtApmResumeAutomatic = 0x0012

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfGrayed    = 0x00000001
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	swShowNormal   = 1
	mbIconInfo     = 0x00000040
	mbIconWarn     = 0x00000030
	mbOK           = 0x00000000
	idiApplication = 32512

	cmdReportNow       = 1001
	cmdToggleAutoStart = 1002
	cmdOpenDir         = 1003
	cmdExit            = 1004
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	shell32                     = windows.NewLazySystemDLL("shell32.dll")
	procRegisterClassExW        = user32.NewProc("RegisterClassExW")
	procCreateWindowExW         = user32.NewProc("CreateWindowExW")
	procDefWindowProcW          = user32.NewProc("DefWindowProcW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procPostMessageW            = user32.NewProc("PostMessageW")
	procPostQuitMessage         = user32.NewProc("PostQuitMessage")
	procGetMessageW             = user32.NewProc("GetMessageW")
	procTranslateMessage        = user32.NewProc("TranslateMessage")
	procDispatchMessageW        = user32.NewProc("DispatchMessageW")
	procCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	procAppendMenuW             = user32.NewProc("AppendMenuW")
	procDestroyMenu             = user32.NewProc("DestroyMenu")
	procTrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procGetCursorPos            = user32.NewProc("GetCursorPos")
	procCreateIconFromResEx     = user32.NewProc("CreateIconFromResourceEx")
	procLoadIconW               = user32.NewProc("LoadIconW")
	procDestroyIcon             = user32.NewProc("DestroyIcon")
	procMessageBoxW             = user32.NewProc("MessageBoxW")
	procShellNotifyIconW        = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW           = shell32.NewProc("ShellExecuteW")
	procGetModuleHandleW        = kernel32.NewProc("GetModuleHandleW")
	activeTrayController *trayController
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	X int32
	Y int32
}

type winMsg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

func showInfoMessageBox(title, body string, isWarn bool) {
	tPtr, _ := windows.UTF16PtrFromString(title)
	bPtr, _ := windows.UTF16PtrFromString(body)
	flags := uintptr(mbOK | mbIconInfo)
	if isWarn {
		flags = uintptr(mbOK | mbIconWarn)
	}
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(bPtr)), uintptr(unsafe.Pointer(tPtr)), flags)
}

func buildTrayIconHandle() uintptr {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Rounded square gradient badge (indigo #6366f1 -> cyan #06b6d4)
			dx := 0
			dy := 0
			const r = 7
			if x < r {
				dx = r - x
			} else if x >= size-r {
				dx = x - (size - r - 1)
			}
			if y < r {
				dy = r - y
			} else if y >= size-r {
				dy = y - (size - r - 1)
			}
			if dx*dx+dy*dy > r*r {
				continue
			}
			t := float64(x+y) / float64(size*2)
			cR := uint8(99 + (6-99)*t)
			cG := uint8(102 + (182-102)*t)
			cB := uint8(241 + (212-241)*t)
			// White power ring + stem center glyph
			cx, cy := float64(x)-15.5, float64(y)-16.0
			dist2 := cx*cx + cy*cy
			inRing := dist2 >= 36 && dist2 <= 76 && !(y < 14 && cx >= -2.8 && cx <= 2.8)
			inStem := y >= 7 && y <= 16 && cx >= -1.6 && cx <= 1.6
			if inRing || inStem {
				img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{cR, cG, cB, 255})
			}
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) == nil {
		b := buf.Bytes()
		h, _, _ := procCreateIconFromResEx.Call(
			uintptr(unsafe.Pointer(&b[0])),
			uintptr(len(b)),
			1,
			0x00030000,
			size,
			size,
			0,
		)
		if h != 0 {
			return h
		}
	}
	h, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))
	return h
}

func setUTF16Fixed(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	n := len(u)
	if n > len(dst) {
		n = len(dst)
	}
	copy(dst[:n], u[:n])
	if len(dst) > 0 {
		dst[len(dst)-1] = 0
	}
}

type trayController struct {
	hwnd        uintptr
	hIcon       uintptr
	cfgPath     string
	triggerCh   chan<- struct{}
	sendOffline func()
	cancel      context.CancelFunc
	mu          sync.Mutex
	statusLine  string
	tooltip     string
}

func (tc *trayController) updateStatus(statusLine, tooltip string) {
	tc.mu.Lock()
	tc.statusLine = statusLine
	tc.tooltip = tooltip
	hwnd := tc.hwnd
	tc.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmTrayUpdate, 0, 0)
	}
}

func (tc *trayController) syncTip() {
	tc.mu.Lock()
	tip := tc.tooltip
	tc.mu.Unlock()
	if tip == "" {
		tip = "GateHome 主机监控"
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = tc.hwnd
	nid.uID = 1
	nid.uFlags = nifTip
	setUTF16Fixed(nid.szTip[:], tip)
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (tc *trayController) showMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	tc.mu.Lock()
	status := tc.statusLine
	tc.mu.Unlock()
	if status == "" {
		status = "状态：准备就绪"
	}

	appendItem := func(flags uintptr, id uintptr, text string) {
		var txtPtr uintptr
		if text != "" {
			p, _ := windows.UTF16PtrFromString(text)
			txtPtr = uintptr(unsafe.Pointer(p))
		}
		_, _, _ = procAppendMenuW.Call(hMenu, flags, id, txtPtr)
	}

	appendItem(mfString|mfGrayed, 0, "GateHome 主机监控 v"+version)
	appendItem(mfString|mfGrayed, 0, status)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdReportNow, "立即汇报状态")
	autoFlags := uintptr(mfString)
	if isAutoStartEnabled() {
		autoFlags |= mfChecked
	}
	appendItem(autoFlags, cmdToggleAutoStart, "开机自动启动")
	appendItem(mfString, cmdOpenDir, "打开配置目录")
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdExit, "退出监控")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(tc.hwnd)
	_, _, _ = procTrackPopupMenu.Call(
		hMenu,
		tpmRightButton|tpmBottomAlign,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		tc.hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(tc.hwnd, wmNull, 0, 0)
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	tc := activeTrayController
	switch msg {
	case wmTrayEvent:
		if lParam == wmRButtonUp || lParam == wmLButtonUp {
			if tc != nil {
				tc.showMenu()
			}
			return 0
		}
	case wmTrayUpdate:
		if tc != nil {
			tc.syncTip()
		}
		return 0
	case wmCommand:
		if tc != nil {
			switch uint16(wParam & 0xffff) {
			case cmdReportNow:
				select {
				case tc.triggerCh <- struct{}{}:
				default:
				}
			case cmdToggleAutoStart:
				if isAutoStartEnabled() {
					if err := uninstallAutoStart(); err != nil {
						showInfoMessageBox("GateHome 主机监控", "取消开机自启失败: "+err.Error(), true)
					}
				} else {
					absCfg, err := filepath.Abs(tc.cfgPath)
					if err != nil {
						absCfg = tc.cfgPath
					}
					if err := installAutoStart(absCfg); err != nil {
						showInfoMessageBox("GateHome 主机监控", "设置开机自启失败: "+err.Error(), true)
					}
				}
			case cmdOpenDir:
				dir := filepath.Dir(tc.cfgPath)
				verbPtr, _ := windows.UTF16PtrFromString("open")
				dirPtr, _ := windows.UTF16PtrFromString(dir)
				_, _, _ = procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verbPtr)), uintptr(unsafe.Pointer(dirPtr)), 0, 0, swShowNormal)
			case cmdExit:
				_, _, _ = procDestroyWindow.Call(hwnd)
			}
		}
		return 0
	case wmEndSession:
		if wParam != 0 && tc != nil && tc.sendOffline != nil {
			tc.sendOffline()
		}
		return 0
	case wmPowerBroadcast:
		if wParam == pbtApmSuspend {
			if tc != nil && tc.sendOffline != nil {
				tc.sendOffline()
			}
			return 1
		}
		if wParam == pbtApmResumeAutomatic {
			if tc != nil {
				select {
				case tc.triggerCh <- struct{}{}:
				default:
				}
			}
			return 1
		}
	case wmDestroy:
		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hWnd = hwnd
		nid.uID = 1
		_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func runWithTray(ctx context.Context, cancel context.CancelFunc, cfgPath string, triggerCh chan<- struct{}, sendOffline func(), worker func(updateStatus func(statusLine, tooltip string))) {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := windows.UTF16PtrFromString("GateHomeAgentTrayClass")
	winName, _ := windows.UTF16PtrFromString("GateHomeAgentTrayWindow")

	hIcon := buildTrayIconHandle()
	tc := &trayController{
		hIcon:       hIcon,
		cfgPath:     cfgPath,
		triggerCh:   triggerCh,
		sendOffline: sendOffline,
		cancel:      cancel,
		statusLine:  "状态：正在启动…",
		tooltip:     "GateHome 主机监控 - 正在连接",
	}
	activeTrayController = tc

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(trayWndProc),
		hInstance:     hInst,
		hIcon:         hIcon,
		lpszClassName: className,
		hIconSm:       hIcon,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winName)),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		worker(func(_, _ string) {})
		return
	}
	tc.hwnd = hwnd

	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayEvent
	nid.hIcon = hIcon
	setUTF16Fixed(nid.szTip[:], tc.tooltip)
	_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker(tc.updateStatus)
	}()

	go func() {
		<-ctx.Done()
		_, _, _ = procPostMessageW.Call(hwnd, 0x0010 /* WM_CLOSE */, 0, 0)
		time.Sleep(150 * time.Millisecond)
		_, _, _ = procDestroyWindow.Call(hwnd)
	}()

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	cancel()
	if hIcon != 0 {
		_, _, _ = procDestroyIcon.Call(hIcon)
	}
	<-done
}
