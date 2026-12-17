package main

import "unsafe"

// Low-level keyboard hook that owns the Windows key.
//
//	tap   : Win+<key> shortcuts keep working; a lone Win tap opens Lightspot
//	        and Windows never sees it (no Start menu).
//	block : Windows never sees the Win key at all; a lone tap opens Lightspot.
var (
	hookH    uintptr
	winMode  = "tap"
	winDown  bool
	winCombo bool
	winVK    uint32
)

func installHook() {
	cb := newCallback(kbdProc)
	hookH = sys(pSetWindowsHookExW, whKeyboardLL, cb, sys(pGetModuleHandleW, 0), 0)
}

func kbdProc(nCode, wParam, lParam uintptr) uintptr {
	next := func() uintptr { return sys(pCallNextHookEx, hookH, nCode, wParam, lParam) }
	if int32(nCode) < 0 {
		return next()
	}
	k := (*kbdLL)(unsafe.Pointer(lParam))
	if k.flags&whfInjected != 0 {
		return next()
	}
	down := wParam == wmKeyDown || wParam == wmSysKeyDown
	if k.vk != 0x5B && k.vk != 0x5C { // not a Win key
		if down && winDown && !winCombo && winMode == "tap" {
			// Win is being used as a modifier: Windows has not seen it yet
			// (we hold it back), so hand it over right before this key.
			winCombo = true
			in := keyInput{typ: 1, vk: uint16(winVK)}
			sys(pSendInput, 1, ptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		} else if down && winDown {
			winCombo = true
		}
		return next()
	}
	// Win key itself. In "tap" mode Windows never sees a lone Win press, so the
	// Start menu cannot open; real Win+key combos are re-created above.
	if down {
		if !winDown {
			winDown, winCombo, winVK = true, false, k.vk
		}
		return 1
	}
	tap := winDown && !winCombo
	wasCombo := winCombo
	winDown = false
	if tap {
		sys(pPostMessageW, mainWnd, wmToggle, 0, 0)
		return 1
	}
	if winMode == "block" || !wasCombo {
		return 1
	}
	return next() // combo: Windows saw our injected Win-down, let it see the real Win-up
}

// setWinMode switches the Win-key behaviour at runtime (used by settings).
func setWinMode(mode string) {
	winMode = mode
	winDown, winCombo = false, false
	switch {
	case mode == "off" && hookH != 0:
		sys(pUnhookWindowsHookEx, hookH)
		hookH = 0
	case mode != "off" && hookH == 0:
		installHook()
	}
}
