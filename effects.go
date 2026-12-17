package main

import (
	"sync"
	"syscall"
	"unsafe"
)

// ---- acrylic backdrop + real app icons ----

var (
	msimg32 = syscall.NewLazyDLL("msimg32.dll")
	ole32   = syscall.NewLazyDLL("ole32.dll")

	pAlphaBlend               = msimg32.NewProc("AlphaBlend")
	pCoInitializeEx           = ole32.NewProc("CoInitializeEx")
	pSHCreateItemFromParsing  = shell32.NewProc("SHCreateItemFromParsingName")
	pDwmExtendFrame           = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	pSetWindowCompositionAttr = user32.NewProc("SetWindowCompositionAttribute")
	pGetObjectW               = gdi32.NewProc("GetObjectW")
)

const wmIcon = wmApp + 3

var useBlur = true

func micaSupported() bool { return useBlur && buildNumber() >= 22621 }

// enableBackdrop gives the window Windows 11's Mica material (what Argus uses).
// Pixels we leave transparent (alpha 0) show Mica; everything else is composited
// by us with real premultiplied alpha. Older builds get an opaque background.
func enableBackdrop(hwnd uintptr) {
	if !micaSupported() {
		return
	}
	margins := [4]int32{-1, -1, -1, -1}
	sys(pDwmExtendFrame, hwnd, ptr(unsafe.Pointer(&margins)))
	bt := uint32(2) // DWMSBT_MAINWINDOW = Mica
	if !isDark {
		bt = 3 // DWMSBT_TRANSIENTWINDOW = acrylic: real blur on light backgrounds, where flat Mica looks plain
	}
	sys(pDwmSetWindowAttribute, hwnd, 38, ptr(unsafe.Pointer(&bt)), 4)
}

func setDarkAttr(hwnd uintptr, dark bool) {
	v := uint32(0)
	if dark {
		v = 1
	}
	sys(pDwmSetWindowAttribute, hwnd, 20, ptr(unsafe.Pointer(&v)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
}

// ---- icon cache: loaded off-thread via IShellItemImageFactory ----

var (
	iconMu  sync.Mutex
	iconOrd []string
	icons   = map[string]uintptr{} // key -> HBITMAP (0 = failed)
	pending = map[string]bool{}
	iconReq = make(chan string, 64)

	iidImageFactory = [16]byte{0x79, 0x8B, 0xC1, 0xBC, 0x16, 0xBA, 0x2F, 0x44, 0x80, 0xC4, 0x8A, 0x59, 0xC3, 0x0C, 0x46, 0x3B}
)

// iconFor returns a cached 32-bit alpha bitmap, or 0 while it is being fetched.
func iconFor(key string) uintptr {
	if key == "" {
		return 0
	}
	iconMu.Lock()
	defer iconMu.Unlock()
	if h, ok := icons[key]; ok {
		return h
	}
	if !pending[key] {
		select {
		case iconReq <- key:
			pending[key] = true
		default:
		}
	}
	return 0
}

var (
	pGetDC         = user32.NewProc("GetDC")
	pReleaseDC     = user32.NewProc("ReleaseDC")
	pGetDIBits     = gdi32.NewProc("GetDIBits")
	pCreateDIBSect = gdi32.NewProc("CreateDIBSection")
)

type bmpInfoHeader struct {
	size          uint32
	width, height int32
	planes, bpp   uint16
	compression   uint32
	sizeImage     uint32
	xppm, yppm    int32
	clrUsed, clrI uint32
}

// loadIcon fetches a large (128px) icon and box-filters it down to exactly
// px×px in premultiplied alpha, so it is drawn 1:1 and stays crisp.
func drawIcon(dc, hbm uintptr, x, y, d int) bool {
	if hbm == 0 {
		return false
	}
	src := sys(pCreateCompatibleDC, dc)
	old := sys(pSelectObject, src, hbm)
	const blend = 0x01FF0000 // AC_SRC_OVER, alpha 255, AC_SRC_ALPHA
	ok := sys(pAlphaBlend, dc, u(x), u(y), u(d), u(d), src, 0, 0, u(d), u(d), blend)
	sys(pSelectObject, src, old)
	sys(pDeleteDC, src)
	return ok != 0
}

// evictIcons keeps at most keep cached icon bitmaps (oldest first); 0 frees them all.
func evictIcons(keep int) {
	iconMu.Lock()
	defer iconMu.Unlock()
	for len(iconOrd) > keep {
		k := iconOrd[0]
		iconOrd = iconOrd[1:]
		if h := icons[k]; h != 0 {
			sys(pDeleteObject, h)
		}
		delete(icons, k)
		delete(pending, k)
	}
}
