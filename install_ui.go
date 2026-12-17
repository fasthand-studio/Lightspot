package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Install wizard: the same window/renderer as the setup wizard, shown when Lightspot is
// started from somewhere that is not its install location.
//
//	0 Welcome  ->  1 Options (location, shortcuts)  ->  2 Installing  ->  3 Finished / failed

const wmInstDone = wmApp + 5

var (
	installMode bool
	instPage    int
	instDirSel  string
	instMenu    = true
	instDesk    bool
	instAuto    = true // always active after install, like a menu-bar launcher
	instErr     string
	instBusy    bool
	instNote    string // shown under "Installing…" when the permission prompt is slow

	pSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
)

func runInstaller() {
	loadSettings()
	useBlur = cfg.Material != "solid"
	sys(pSetProcessDpiCtx, ^uintptr(3))
	sys(pCoInitializeEx, 0, 2)
	createWindow()
	instDirSel = installDir()
	installMode, setupMode, settingsMode = true, true, false
	instPage = 0
	show()
	notTopmost() // a normal window: Windows' own prompts (permission, SmartScreen) must never end up behind it
	var m msg
	for sys(pGetMessageW, ptr(unsafe.Pointer(&m)), 0, 0, 0) != 0 {
		sys(pTranslateMessage, ptr(unsafe.Pointer(&m)))
		sys(pDispatchMessageW, ptr(unsafe.Pointer(&m)))
	}
}

func closeInstaller() { sys(pPostMessageW, mainWnd, wmClose, 0, 0) }

func runPortable() {
	exe, _ := os.Executable()
	exec.Command(exe, "-portable").Start()
	closeInstaller()
}

func browseFolder() {
	var name [260]uint16
	title, _ := syscallUTF16("Choose where to install Lightspot")
	bi := struct {
		owner, root, display, title uintptr
		flags                       uint32
		fn, lparam                  uintptr
		image                       int32
	}{owner: mainWnd, display: ptr(unsafe.Pointer(&name[0])), title: ptr(unsafe.Pointer(&title[0])), flags: 0x41}
	pidl, _, _ := pSHBrowseForFolderW.Call(ptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return
	}
	defer pCoTaskMemFree.Call(pidl)
	var path [520]uint16
	if r, _, _ := pSHGetPathFromIDListW.Call(pidl, ptr(unsafe.Pointer(&path[0]))); r == 0 {
		return
	}
	p := syscall.UTF16ToString(path[:])
	if !strings.EqualFold(filepath.Base(p), "Lightspot") {
		p = filepath.Join(p, "Lightspot")
	}
	instDirSel = p
	contentDirty = true
}

// startInstall asks for elevation and waits (off the UI thread) for the result file.
func startInstall() {
	instPage, instBusy, instErr, instNote = 4, true, "", ""
	notTopmost()
	cfg.Done = true // the choices made in this wizard are the first-run setup
	cfg.Autostart = instAuto
	saveSettings()
	contentDirty = true
	dir, menu, desk, auto := instDirSel, instMenu, instDesk, instAuto
	go func() {
		res := filepath.Join(os.TempDir(), fmt.Sprintf("lightspot-install-%d.txt", os.Getpid()))
		os.Remove(res)
		exe, _ := os.Executable()
		args := fmt.Sprintf(`-install-do -dir "%s" -startmenu=%t -desktop=%t -autorun=%t -parent %d -result "%s"`, dir, menu, desk, auto, os.Getpid(), res)
		time.AfterFunc(6*time.Second, func() {
			if instBusy && instPage == 4 {
				instNote = "Waiting for the Windows permission prompt. Check the taskbar, then choose Yes."
				contentDirty = true
			}
		})
		if r := sys(pShellExecuteW, 0, wp("runas"), wp(exe), wp(args), 0, 1); r <= 32 {
			instErr = "Windows permission was not granted, so nothing was installed."
			sys(pPostMessageW, mainWnd, wmInstDone, 0, 0)
			return
		}
		for i := 0; i < 600; i++ { // up to 3 minutes
			time.Sleep(300 * time.Millisecond)
			if b, err := os.ReadFile(res); err == nil {
				os.Remove(res)
				if s := strings.TrimSpace(string(b)); s != "ok" {
					instErr = s
					sys(pPostMessageW, mainWnd, wmInstDone, 0, 0)
				} else {
					sys(pPostMessageW, mainWnd, wmInstDone, 1, 0)
				}
				return
			}
		}
		instErr = "The installation did not finish."
		sys(pPostMessageW, mainWnd, wmInstDone, 0, 0)
	}()
}

func installDone(ok bool) {
	instBusy = false
	instPage = 5
	if ok {
		instErr = ""
		// start it right away: Lightspot is active as soon as it is installed
		exec.Command("explorer.exe", filepath.Join(instDirSel, "Lightspot.exe")).Start()
	}
	contentDirty = true
}

func finishInstall() { closeInstaller() }

// pages: 0 welcome, 1 options, 2 shortcut, 3 appearance, 4 installing, 5 finished
func installKey(vk uintptr) {
	if instPage == 2 && setupRec && captureKey(vk) {
		return
	}
	switch vk {
	case 0x1B:
		if setupRec {
			stopRec()
		} else {
			closeInstaller()
		}
	case 0x0D:
		installNext()
	case 0x08:
		installBack()
	case 0x26, 0x28, 0x25, 0x27:
		if instPage == 3 {
			d := 1
			if vk == 0x26 || vk == 0x25 {
				d = -1
			}
			if vk == 0x26 || vk == 0x28 {
				setupFocus = (setupFocus + d + 4) % 4
			} else {
				stepChoice(d)
			}
		}
	}
	contentDirty = true
}

func installNext() {
	stopRec()
	switch {
	case instBusy:
	case instPage < 3:
		instPage++
	case instPage == 3:
		startInstall()
	case instPage == 5:
		if instErr != "" {
			instPage = 1
		} else {
			finishInstall()
		}
	}
	contentDirty = true
}

func installBack() {
	stopRec()
	if !instBusy && instPage >= 1 && instPage <= 3 {
		instPage--
		contentDirty = true
	}
}

func footerBtn(l, r int, label string, primary bool, fn func()) {
	if primary {
		addPill(l, 430, r, 462, 4, primaryRGB(), 1)
		addText(label, l, 430, r, 462, fBtn, onAccentCol(), dtCenter)
	} else {
		addPill(l, 430, r, 462, 4, whiteRGB, faceA)
		addRing(l, 430, r, 462, 4, 1, neutralRGB(), strokeA)
		addText(label, l, 430, r, 462, fBtn, cText, dtCenter)
	}
	addHit(l, 430, r, 462, fn)
}

func layoutInstall() {
	stexts, pills, hits = stexts[:0], pills[:0], hits[:0]
	closeBtn(winW, closeInstaller)
	verb := "Install"
	if isInstalled() {
		verb = "Update"
	}
	switch instPage {
	case 0:
		addText(verb+" Lightspot", sL, 26, sR, 62, fHead, cText, 0)
		addText("A fast, native launcher for Windows.", sL, 62, sR, 86, fBody, cDim, 0)
		lines := []string{"Installs to Program Files like any other app", "Choose your shortcut key and appearance",
			"Adds Lightspot to the Start menu and Apps & features", "Uninstall any time from Windows Settings", "Windows will ask for permission once"}
		for i, l := range lines {
			bullet(116+i*40, l)
		}
	case 1:
		addText("Choose options", sL, 26, sR, 62, fHead, cText, 0)
		addText("Where to install and what to add.", sL, 62, sR, 86, fBody, cDim, 0)
		card(sL, 108, sR, 164, false)
		addText("Install location", sL+14, 112, sR-130, 134, fLabel, cText, 0)
		addText(instDirSel, sL+14, 134, sR-130, 158, fSub, cDim, dtEndEllipsis)
		bl := sR - 14 - 90
		addPill(bl, 122, bl+90, 150, 4, whiteRGB, faceA)
		addRing(bl, 122, bl+90, 150, 4, 1, neutralRGB(), strokeA)
		addText("Browse…", bl, 122, bl+90, 150, fBtn, cText, dtCenter)
		addHit(bl, 122, bl+90, 150, browseFolder)
		toggleRow(176, "Start menu shortcut", "Find Lightspot in the Start menu", &instMenu, nil, false)
		toggleRow(228, "Desktop shortcut", "Add an icon to the desktop", &instDesk, nil, false)
		toggleRow(280, "Start at login", "Open Lightspot automatically when you sign in", &instAuto, nil, false)
	case 2:
		setupPage = 1 // the wizard's shortcut recorder
		layoutSetupBody()
	case 3:
		setupPage = 2 // the wizard's appearance page
		layoutSetupBody()
	case 4:
		addText("Installing…", sL, 26, sR, 62, fHead, cText, 0)
		note := "Approve the Windows permission prompt to continue."
		if instNote != "" {
			note = instNote
		}
		addText(note, sL, 62, sR, 86, fBody, cDim, 0)
		addPill(sL, 190, sR, 198, 4, neutralRGB(), 0.12)
		w := (sR - sL) * 35 / 100
		off := int(time.Now().UnixMilli()/8) % (sR - sL)
		l := sL + off - w/2
		a, b := max(l, sL), min(l+w, sR)
		if b > a {
			addPill(a, 190, b, 198, 4, primaryRGB(), 1)
		}
		addText("Copying files, creating shortcuts…", sL, 214, sR, 242, fBody, cDim, dtCenter)
	case 5:
		if instErr != "" {
			addText("Installation failed", sL, 26, sR, 62, fHead, cText, 0)
			addText("Nothing was changed.", sL, 62, sR, 86, fBody, cDim, 0)
			card(sL, 116, sR, 196, false)
			addText(instErr, sL+16, 124, sR-16, 188, fBody, rgb(255, 106, 92), 0)
		} else {
			addText("Lightspot is installed", sL, 26, sR, 62, fHead, cText, 0)
			addText("It is running now (look for the L in the tray) and starts with Windows.", sL, 62, sR, 86, fBody, cDim, 0)
			card(sL, 116, sR, 196, false)
			addText("Press "+strings.Join(shortcutParts(), " + ")+" to open it", sL+16, 116, sR-16, 196, fTitle, cText, dtCenter)
		}
	}

	// footer
	if instPage < 4 {
		addText("Run without installing", sL+110, 430, sL+310, 462, fSub, cFaint, 0)
		addHit(sL+110, 430, sL+310, 462, runPortable)
	}
	switch instPage {
	case 0:
		footerBtn(sR-100, sR, "Next", true, installNext)
	case 1, 2:
		footerBtn(sR-100, sR, "Next", true, installNext)
		footerBtn(sR-176, sR-108, "Back", false, installBack)
	case 3:
		footerBtn(sR-110, sR, verb, true, installNext)
		footerBtn(sR-186, sR-118, "Back", false, installBack)
	case 5:
		if instErr != "" {
			footerBtn(sR-110, sR, "Try again", true, installNext)
			footerBtn(sR-186, sR-118, "Close", false, closeInstaller)
		} else {
			footerBtn(sR-100, sR, "Finish", true, installNext)
		}
	}
	for i := 0; i < 6; i++ {
		if i == instPage {
			addPill(sL+i*16, 442, sL+i*16+14, 448, 3, primaryRGB(), 1)
		} else {
			addPill(sL+i*16+4, 442, sL+i*16+10, 448, 3, neutralRGB(), 0.3)
		}
	}
}

// notTopmost drops the always-on-top flag so other windows can appear above the wizard.
func notTopmost() {
	sys(pSetWindowPos, mainWnd, ^uintptr(1), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate) // HWND_NOTOPMOST = -2
}
