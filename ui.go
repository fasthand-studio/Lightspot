package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unsafe"
)

var (
	mainWnd  uintptr
	scale    = 1.0
	visible  bool
	shownAt  time.Time
	query    []rune
	items    []Item
	sel      int
	lastMX   int
	lastMY   int
	oldBuild bool

	fInput, fTitle, fSub, fTag  uintptr
	fLabel, fBtn, fIcon, fIconL uintptr
	fHead, fBody, fKey          uintptr
	brushes                     = map[uintptr]uintptr{}
)

func newCallback(f func(a, b, c uintptr) uintptr) uintptr { return syscall.NewCallback(f) }

func S(n int) int { return int(float64(n)*scale + 0.5) }

const (
	winW, inputH, rowH, pad = 680, 68, 52, 12
	iconPx, iconX           = 36, 20
)

func brush(c uintptr) uintptr {
	if b, ok := brushes[c]; ok {
		return b
	}
	b := sys(pCreateSolidBrush, c)
	brushes[c] = b
	return b
}

var faceText, faceDisplay, faceIcon = "Segoe UI Variable Text", "Segoe UI Variable Display", "Segoe Fluent Icons"

func makeFont(px, weight int) uintptr { return makeFontFace(faceText, px, weight) }

func makeFontFace(face string, px, weight int) uintptr {
	// ANTIALIASED_QUALITY (4): grayscale AA, required for per-pixel alpha text.
	mk := func(h int) uintptr {
		return sys(pCreateFontW, u(-h), 0, 0, 0, u(weight), 0, 0, 0, 1, 0, 0, 4, 0, wp(face))
	}
	f := mk(S(px))
	fontSS[f] = mk(S(px) * ss) // matching ss× font for supersampled text
	return f
}

func createWindow() {
	hInst := sys(pGetModuleHandleW, 0)
	cls := wndClassEx{style: csDropShadow, wndProc: syscall.NewCallback(wndProc), instance: hInst,
		cursor: sys(pLoadCursorW, 0, 32512), className: w("LightspotWnd")}
	cls.size = uint32(unsafe.Sizeof(cls))
	sys(pRegisterClassExW, ptr(unsafe.Pointer(&cls)))

	if d := sys(pGetDpiForSystem); d != 0 {
		scale = float64(d) / 96
	}
	mainWnd = sys(pCreateWindowExW, wsExTopmost|wsExToolWindow, wp("LightspotWnd"), wp("Lightspot"), wsPopup,
		0, 0, u(S(winW)), u(S(inputH)), 0, 0, hInst, 0)

	one := uint32(2) // DWMWCP_ROUND
	sys(pDwmSetWindowAttribute, mainWnd, dwmaCornerPref, ptr(unsafe.Pointer(&one)), 4)
	oldBuild = buildNumber() < 22000
	enableBackdrop(mainWnd)

	if buildNumber() < 22000 { // Segoe UI Variable / Fluent Icons arrive with Windows 11
		faceText, faceDisplay, faceIcon = "Segoe UI", "Segoe UI", "Segoe MDL2 Assets"
	}
	fInput = makeFont(26, 400)
	fTitle, fSub, fTag = makeFont(17, 500), makeFont(12, 400), makeFont(12, 500)
	fHead = makeFontFace(faceDisplay, 24, 500)
	fBody, fLabel, fBtn, fKey = makeFont(13, 400), makeFont(14, 500), makeFont(13, 500), makeFont(14, 500)
	fIcon = makeFontFace(faceIcon, 16, 400)
	fIconL = makeFontFace(faceIcon, 26, 400)
	initRender()
}

func height() int {
	if setupMode {
		return S(panelH())
	}
	h := S(inputH)
	if len(items) > 0 {
		h += len(items)*S(rowH) + S(pad)
	}
	return h
}

func resizeWindow(h int) {
	sys(pSetWindowPos, mainWnd, 0, 0, 0, u(S(winWidth())), u(h), swpNoMove|swpNoZOrder|swpNoActivate)
	if oldBuild {
		rgn := sys(pCreateRoundRectRgn, 0, 0, u(S(winWidth())+1), u(h+1), u(S(16)), u(S(16)))
		sys(pSetWindowRgn, mainWnd, rgn, 1)
	}
}

func refresh() {
	if !renderReady {
		return
	}
	items = search(string(query))
	if sel >= len(items) {
		sel = 0
	}
	contentDirty = true
	lastType = time.Now()
	updateTargets()
	if !visible {
		snapAnim()
	}
}

func toggle() {
	if visible {
		hide()
	} else {
		show()
	}
}

func show() {
	allocRender()
	onShown()
	query, sel = nil, 0
	if setupMode {
		items = nil
	} else {
		items = search("")
	}
	applyTheme()
	var pt point
	sys(pGetCursorPos, ptr(unsafe.Pointer(&pt)))
	mon := sys(pMonitorFromPoint, uintptr(uint32(pt.x))|uintptr(uint32(pt.y))<<32, 2)
	mi := monitorInfo{}
	mi.size = uint32(unsafe.Sizeof(mi))
	sys(pGetMonitorInfoW, mon, ptr(unsafe.Pointer(&mi)))
	ww := S(winWidth())
	x := int(mi.work.left) + (int(mi.work.right-mi.work.left)-ww)/2
	wh := int(mi.work.bottom - mi.work.top)
	y := int(mi.work.top) + wh/5
	if setupMode {
		y = int(mi.work.top) + (wh-S(panelH()))/2
	} else if cfg.Position == "center" {
		y = int(mi.work.top) + (wh-maxH)/2
	}
	contentDirty = true
	lastType = time.Now()
	updateTargets()
	snapAnim()
	sys(pSetWindowPos, mainWnd, ^uintptr(0), u(x), u(y), u(ww), u(int(curH+.5)), swpNoActivate)
	if oldBuild {
		resizeWindow(int(curH + .5))
	}
	shownAt, visible = time.Now(), true
	renderContent()
	compose()
	sys(pShowWindow, mainWnd, swShow)
	present()
	forceForeground(mainWnd)
	sys(pSetTimer, mainWnd, 1, 16, 0)
}

func hide() {
	visible = false
	onHidden()
	sys(pKillTimer, mainWnd, 1)
	sys(pShowWindow, mainWnd, swHide)
}

func forceForeground(hwnd uintptr) {
	fg := sys(pGetForegroundWindow)
	cur := sys(pGetCurrentThread)
	ft := sys(pGetWindowThreadProcess, fg, 0)
	att := ft != 0 && ft != cur
	if att {
		sys(pAttachThreadInput, cur, ft, 1)
	}
	sys(pBringWindowToTop, hwnd)
	sys(pSetForegroundWindow, hwnd)
	sys(pSetFocus, hwnd)
	if att {
		sys(pAttachThreadInput, cur, ft, 0)
	}
}

func runSel(i int) {
	if i < 0 || i >= len(items) {
		return
	}
	it := items[i]
	if it.Replace != "" {
		query, sel = []rune(it.Replace), 0
		refresh()
		return
	}
	hide()
	if it.Tag != "Web" && it.Tag != "Calc" {
		learn(string(query), it.Title)
	}
	if it.Run != nil {
		it.Run()
	}
}

func onChar(r rune) {
	if setupMode {
		if settingsMode && !setupRec {
			settingsChar(r)
		}
		return
	}
	switch {
	case r == 8:
		if len(query) > 0 {
			query = query[:len(query)-1]
		}
	case r == 127 || r == 23: // ctrl+backspace / ctrl+W
		for len(query) > 0 && query[len(query)-1] == ' ' {
			query = query[:len(query)-1]
		}
		for len(query) > 0 && query[len(query)-1] != ' ' {
			query = query[:len(query)-1]
		}
	case r == 21: // ctrl+U
		query = nil
	case r == 22: // ctrl+V
		t := readClipboard()
		if i := strings.IndexAny(t, "\r\n"); i >= 0 {
			t = t[:i]
		}
		query = append(query, []rune(t)...)
	case r >= 32 && unicode.IsPrint(r) && len(query) < 120:
		query = append(query, r)
	default:
		return
	}
	sel = 0
	refresh()
}

func onKey(vk uintptr) {
	if setupMode {
		setupKey(vk)
		return
	}
	n := len(items)
	switch vk {
	case 0x1B:
		hide()
	case 0x0D:
		runSel(sel)
	case 0x09, 0x27: // Tab / Right: accept the inline suggestion
		if g := ghost(); g != "" {
			query = append(query, []rune(g)...)
			sel = 0
			refresh()
		} else if vk == 0x09 && n > 0 {
			sel = (sel + 1) % n
			updateTargets()
		}
	case 0x28:
		if n > 0 {
			sel = (sel + 1) % n
			updateTargets()
		}
	case 0x26:
		if n > 0 {
			sel = (sel + n - 1) % n
			updateTargets()
		}
	}
}

// ghost is the rest of the top result's name when it starts with what has been typed
// (case-insensitive); it is shown faintly after the caret and Tab completes it.
func ghost() string {
	if len(query) == 0 || len(items) == 0 {
		return ""
	}
	q, t := string(query), items[0].Title
	if len(t) > len(q) && strings.EqualFold(t[:len(q)], q) {
		return t[len(q):]
	}
	return ""
}

func rowAt(y int) int {
	i := (y - S(inputH)) / S(rowH)
	if y < S(inputH) || i < 0 || i >= len(items) {
		return -1
	}
	return i
}

// wndProc never lets a Go panic take the launcher down: it is logged and the message is
// handed to Windows as if unhandled. The tray icon is re-created when Explorer restarts.
func wndProc(hwnd, m, wParam, lParam uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			logCrash(r)
			ret = sys(pDefWindowProcW, hwnd, m, wParam, lParam)
		}
	}()
	if taskbarMsg != 0 && m == taskbarMsg {
		trayAdd()
		return 0
	}
	return wndProcInner(hwnd, m, wParam, lParam)
}

var (
	taskbarMsg          uintptr
	pRegisterWindowMsgW = user32.NewProc("RegisterWindowMessageW")
)

func logCrash(r any) {
	f, err := os.OpenFile(filepath.Join(dataDir(), "crash.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s panic: %v\n%s\n", time.Now().Format(time.RFC3339), r, debug.Stack())
}

func wndProcInner(hwnd, m, wParam, lParam uintptr) uintptr {
	switch m {
	case wmPaint:
		paintWindow(hwnd)
		return 0
	case wmTimer:
		if wParam == 1 {
			tick()
		} else {
			idleTimer(wParam)
		}
		return 0
	case wmFiles:
		if visible && !setupMode {
			refresh()
		}
		return 0
	case 0x031D: // WM_CLIPBOARDUPDATE
		onClipboard()
		return 0
	case wmSysKeyDown:
		if setupMode {
			onKey(wParam)
			return 0
		}
	case wmEraseBkgnd:
		return 1
	case wmChar:
		if setupMode {
			return 0
		}
		onChar(rune(wParam))
		return 0
	case wmKeyDown:
		onKey(wParam)
		return 0
	case wmActivate:
		if wParam&0xFFFF == 0 && visible && !setupMode && !menuOpen && cfg.HideOnBlur && time.Since(shownAt) > 250*time.Millisecond {
			hide()
		}
		return 0
	case wmInstDone:
		installDone(wParam == 1)
		return 0
	case wmIcon:
		contentDirty = true
		return 0
	case wmHotkey, wmToggle:
		if setupMode {
			if setupRec && m == wmToggle { // the user tapped Win while recording
				cfg.WinKey = "tap"
				stopRec()
				if settingsMode {
					applyHotkey()
				}
				setupMsg, setupBad = "The Win key will open Lightspot.", false
				contentDirty = true
			}
			return 0
		}
		toggle()
		return 0
	case wmMouseMove:
		if setupMode {
			return 0
		}
		x, y := int(int16(lParam&0xFFFF)), int(int16(lParam>>16))
		if x != lastMX || y != lastMY {
			lastMX, lastMY = x, y
			if i := rowAt(y); i >= 0 && i != sel {
				sel = i
				updateTargets()
			}
		}
		return 0
	case wmRButtonUp:
		if !setupMode {
			if i := rowAt(int(int16(lParam >> 16))); i >= 0 {
				sel = i
				updateTargets()
				contextMenu(i)
			}
		}
		return 0
	case wmLButtonDn:
		if setupMode {
			setupClick(int(int16(lParam&0xFFFF)), int(int16(lParam>>16)))
			return 0
		}
		runSel(rowAt(int(int16(lParam >> 16))))
		return 0
	case wmTray:
		switch lParam & 0xFFFF {
		case wmLButtonUp:
			toggle()
		case wmRButtonUp:
			trayMenu()
		}
		return 0
	case wmClose:
		sys(pDestroyWindow, hwnd)
		return 0
	case wmDestroy:
		if hookH != 0 {
			sys(pUnhookWindowsHookEx, hookH)
		}
		trayRemove()
		sys(pPostQuitMessage, 0)
		return 0
	}
	return sys(pDefWindowProcW, hwnd, m, wParam, lParam)
}

// ---- tray ----

func trayData() notifyIconData {
	nd := notifyIconData{hwnd: mainWnd, id: 1, flags: nifMessage | nifIcon | nifTip, callbackMessage: wmTray,
		icon: trayIcon()}
	nd.size = uint32(unsafe.Sizeof(nd))
	copy(nd.tip[:], syscall.StringToUTF16("Lightspot"))
	return nd
}
func trayAdd()    { nd := trayData(); sys(pShellNotifyIconW, nimAdd, ptr(unsafe.Pointer(&nd))) }
func trayRemove() { nd := trayData(); sys(pShellNotifyIconW, nimDelete, ptr(unsafe.Pointer(&nd))) }

func trayMenu() {
	m := sys(pCreatePopupMenu)
	sys(pAppendMenuW, m, 0, 1, wp("Open Lightspot"))
	sys(pAppendMenuW, m, 0, 4, wp("Settings..."))
	sys(pAppendMenuW, m, 0, 2, wp("Reload index"))
	sys(pAppendMenuW, m, 0, 3, wp("Quit"))
	var pt point
	sys(pGetCursorPos, ptr(unsafe.Pointer(&pt)))
	sys(pSetForegroundWindow, mainWnd)
	cmd := sys(pTrackPopupMenu, m, tpmReturnCmd|tpmRightButton, u(int(pt.x)), u(int(pt.y)), 0, mainWnd, 0)
	sys(pDestroyMenu, m)
	switch cmd {
	case 1:
		show()
	case 4:
		openSettings(0)
	case 2:
		go buildIndex()
	case 3:
		sys(pPostMessageW, mainWnd, wmClose, 0, 0)
	}
}

// ---- right-click actions ----

var menuOpen bool

func (e Entry) path() string {
	if e.AppID {
		return ""
	}
	return e.Target
}

func contextMenu(i int) {
	it := items[i]
	m := sys(pCreatePopupMenu)
	sys(pAppendMenuW, m, 0, 1, wp("Open\tEnter"))
	if it.Path != "" {
		if it.Tag != "File" && it.Tag != "Folder" {
			sys(pAppendMenuW, m, 0, 2, wp("Run as administrator"))
		}
		sys(pAppendMenuW, m, 0, 3, wp("Open file location"))
		sys(pAppendMenuW, m, 0, 4, wp("Copy path"))
	}
	if it.Tag == "App" || it.Tag == "File" || it.Tag == "Folder" {
		sys(pAppendMenuW, m, 0, 5, wp("Copy name"))
	}
	if canUninstall(it) {
		sys(pAppendMenuW, m, 0x800, 0, 0) // separator
		sys(pAppendMenuW, m, 0, 6, wp("Uninstall"))
	}
	var pt point
	sys(pGetCursorPos, ptr(unsafe.Pointer(&pt)))
	menuOpen = true
	sys(pSetForegroundWindow, mainWnd)
	cmd := sys(pTrackPopupMenu, m, tpmReturnCmd|tpmRightButton, u(int(pt.x)), u(int(pt.y)), 0, mainWnd, 0)
	sys(pDestroyMenu, m)
	menuOpen = false
	switch cmd {
	case 1:
		runSel(i)
		return
	case 2:
		hide()
		sys(pShellExecuteW, 0, wp("runas"), wp(it.Path), 0, 0, 1)
	case 3:
		hide()
		shellExecute("explorer.exe", "/select,\""+it.Path+"\"")
	case 4:
		hide()
		setClipboard(it.Path)
	case 5:
		hide()
		setClipboard(it.Title)
	case 6:
		hide()
		uninstallApp(it)
	}
}

//go:embed assets/icon-32.png
var icon32 []byte

var (
	trayIc                   uintptr
	pCreateIconFromResEx     = user32.NewProc("CreateIconFromResourceEx")
	pGetSystemMetricsForIcon = user32.NewProc("GetSystemMetrics")
)

// trayIcon is the Lightspot logo at the system's small-icon size (falls back to the stock icon).
func trayIcon() uintptr {
	if trayIc != 0 {
		return trayIc
	}
	sz := sys(pGetSystemMetricsForIcon, 49) // SM_CXSMICON
	if sz == 0 {
		sz = 16
	}
	if h := sys(pCreateIconFromResEx, ptr(unsafe.Pointer(&icon32[0])), u(len(icon32)), 1, 0x00030000, sz, sz, 0); h != 0 {
		trayIc = h
		return h
	}
	return sys(pLoadIconW, 0, 32512)
}
