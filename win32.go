package main

import (
	"os"
	"syscall"
	"unsafe"
)

// Pure-Go Win32 bindings: no cgo, no third-party deps, single static exe.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pShowWindow             = user32.NewProc("ShowWindow")
	pSetWindowPos           = user32.NewProc("SetWindowPos")
	pSetWindowRgn           = user32.NewProc("SetWindowRgn")
	pGetClientRect          = user32.NewProc("GetClientRect")
	pBeginPaint             = user32.NewProc("BeginPaint")
	pEndPaint               = user32.NewProc("EndPaint")
	pInvalidateRect         = user32.NewProc("InvalidateRect")
	pFillRect               = user32.NewProc("FillRect")
	pDrawTextW              = user32.NewProc("DrawTextW")
	pLoadCursorW            = user32.NewProc("LoadCursorW")
	pLoadIconW              = user32.NewProc("LoadIconW")
	pRegisterHotKey         = user32.NewProc("RegisterHotKey")
	pSetWindowsHookExW      = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx    = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx         = user32.NewProc("CallNextHookEx")
	pSendInput              = user32.NewProc("SendInput")
	pGetCursorPos           = user32.NewProc("GetCursorPos")
	pMonitorFromPoint       = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW        = user32.NewProc("GetMonitorInfoW")
	pGetForegroundWindow    = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pBringWindowToTop       = user32.NewProc("BringWindowToTop")
	pSetFocus               = user32.NewProc("SetFocus")
	pGetWindowThreadProcess = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput      = user32.NewProc("AttachThreadInput")
	pGetKeyState            = user32.NewProc("GetKeyState")
	pOpenClipboard          = user32.NewProc("OpenClipboard")
	pCloseClipboard         = user32.NewProc("CloseClipboard")
	pGetClipboardData       = user32.NewProc("GetClipboardData")
	pCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	pAppendMenuW            = user32.NewProc("AppendMenuW")
	pTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	pDestroyMenu            = user32.NewProc("DestroyMenu")
	pDestroyWindow          = user32.NewProc("DestroyWindow")
	pMessageBoxW            = user32.NewProc("MessageBoxW")
	pSetProcessDpiCtx       = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForSystem        = user32.NewProc("GetDpiForSystem")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pCreateFontW            = gdi32.NewProc("CreateFontW")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pRoundRect              = gdi32.NewProc("RoundRect")
	pEllipse                = gdi32.NewProc("Ellipse")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pCreateRoundRectRgn     = gdi32.NewProc("CreateRoundRectRgn")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pGetCurrentThread = kernel32.NewProc("GetCurrentThreadId")
	pCreateMutexW     = kernel32.NewProc("CreateMutexW")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")

	pShellExecuteW    = shell32.NewProc("ShellExecuteW")
	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	pRtlGetVersion         = ntdll.NewProc("RtlGetVersion")
)

const (
	wmDestroy    = 0x0002
	wmPaint      = 0x000F
	wmClose      = 0x0010
	wmEraseBkgnd = 0x0014
	wmActivate   = 0x0006
	wmKeyDown    = 0x0100
	wmChar       = 0x0102
	wmSysKeyDown = 0x0104
	wmMouseMove  = 0x0200
	wmLButtonDn  = 0x0201
	wmLButtonUp  = 0x0202
	wmRButtonUp  = 0x0205
	wmHotkey     = 0x0312
	wmApp        = 0x8000

	wmToggle = wmApp + 1
	wmTray   = wmApp + 2

	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExToolWindow  = 0x00000080
	csDropShadow    = 0x00020000
	swHide          = 0
	swShowNoActiv   = 4
	swShow          = 5
	swpNoSize       = 0x1
	swpNoMove       = 0x2
	swpNoZOrder     = 0x4
	swpNoActivate   = 0x10
	srcCopy         = 0x00CC0020
	dtLeft          = 0x0
	dtCenter        = 0x1
	dtRight         = 0x2
	dtVCenter       = 0x4
	dtSingleLine    = 0x20
	dtNoPrefix      = 0x800
	dtEndEllipsis   = 0x8000
	whKeyboardLL    = 13
	whfInjected     = 0x10
	cfUnicodeText   = 13
	nimAdd          = 0
	nimDelete       = 2
	nifMessage      = 1
	nifIcon         = 2
	nifTip          = 4
	tpmReturnCmd    = 0x100
	tpmRightButton  = 0x2
	modAlt          = 0x1
	modNoRepeat     = 0x4000
	vkSpace         = 0x20
	dwmaCornerPref  = 33
	dwmaBorderColor = 34
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	_       uint32
}

type paintStruct struct {
	hdc      uintptr
	erase    int32
	rcPaint  rect
	restore  int32
	incUpd   int32
	reserved [32]byte
}

type monitorInfo struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
}

type kbdLL struct {
	vk, scan, flags, time uint32
	extra                 uintptr
}

type keyInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

type notifyIconData struct {
	size            uint32
	hwnd            uintptr
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            uintptr
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            [16]byte
	balloonIcon     uintptr
}

type osVersionInfo struct {
	size                      uint32
	major, minor, build, plat uint32
	csd                       [128]uint16
}

func sys(p *syscall.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

func u(i int) uintptr { return uintptr(i) }

// ptrSink makes ptr's argument escape to the heap. Go may move a goroutine's stack while a
// call is being set up, so the address of a stack variable turned into a plain number could
// go stale and Windows would then write into freed memory (rare, random crashes). Heap
// objects never move, so everything passed through ptr stays valid for the whole call.
var ptrSink unsafe.Pointer

//go:noinline
func ptr(p unsafe.Pointer) uintptr {
	ptrSink = p
	return uintptr(p)
}
func w(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// wp returns a raw pointer to a UTF-16 copy of s. The copy is parked in a ring so the
// GC cannot free (and the scavenger unmap) it before the Win32 call that uses it returns.
var (
	wpRing [256]*uint16
	wpPos  int
)

func wp(s string) uintptr {
	p := w(s)
	wpRing[wpPos&255] = p
	wpPos++
	return ptr(unsafe.Pointer(p))
}

func rgb(r, g, b int) uintptr { return uintptr(r | g<<8 | b<<16) }

func shellExecute(file, params string) {
	var pp uintptr
	if params != "" {
		pp = wp(params)
	}
	sys(pShellExecuteW, 0, wp("open"), wp(file), pp, 0, 1)
}

func buildNumber() uint32 {
	var v osVersionInfo
	v.size = uint32(unsafe.Sizeof(v))
	sys(pRtlGetVersion, ptr(unsafe.Pointer(&v)))
	return v.build
}

func readClipboard() string {
	if sys(pOpenClipboard, 0) == 0 {
		return ""
	}
	defer sys(pCloseClipboard)
	h := sys(pGetClipboardData, cfUnicodeText)
	if h == 0 {
		return ""
	}
	p := sys(pGlobalLock, h)
	if p == 0 {
		return ""
	}
	defer sys(pGlobalUnlock, h)
	var out []uint16
	for i := uintptr(0); i < 1<<16; i++ {
		c := *(*uint16)(unsafe.Pointer(p + i*2))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return syscall.UTF16ToString(out)
}

func syscallUTF16(s string) ([]uint16, error) { return syscall.UTF16FromString(s) }

func unsafePtr[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) }

func osExecutable() (string, error) { return os.Executable() }
