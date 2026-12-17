package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"unsafe"
)

func init() { runtime.LockOSThread() } // hook + window + message loop share one thread

func msgBox(text string) { sys(pMessageBoxW, 0, wp(text), wp("Lightspot"), 0x40) }

func main() {
	tuneGC()
	os.MkdirAll(dataDir(), 0o755)
	if f, err := os.OpenFile(filepath.Join(dataDir(), "crash.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{}) // fatal runtime errors leave a trace
	}
	auto := flag.String("autostart", "", "on|off: start at every logon (elevated scheduled task, one UAC prompt)")
	autoDo := flag.String("autostart-do", "", "internal (elevated)")
	setup := flag.Bool("setup", false, "open the Settings window")
	portable := flag.Bool("portable", false, "run from this location without offering to install")
	install := flag.Bool("install", false, "install Lightspot to Program Files")
	iconSrv := flag.Bool("iconsrv", false, "internal: icon extraction helper")
	installDo := flag.Bool("install-do", false, "internal (elevated)")
	uninst := flag.Bool("uninstall", false, "remove Lightspot from this PC")
	uninstDo := flag.Bool("uninstall-do", false, "internal (elevated)")
	instDirF := flag.String("dir", "", "internal: install folder")
	instMenu := flag.Bool("startmenu", true, "internal")
	instDesk0 := flag.Bool("desktop", false, "internal")
	instAuto0 := flag.Bool("autorun", false, "internal")
	instResult := flag.String("result", "", "internal")
	instParent := flag.Int("parent", 0, "internal: install wizard process id")
	flag.Parse()
	exe, _ := os.Executable()

	switch {
	case *iconSrv:
		runIconServer()
		return
	case *installDo:
		doInstall(*instDirF, *instMenu, *instDesk0, *instAuto0, *instResult, *instParent)
		return
	case *install:
		elevate("-install-do")
		return
	case *uninstDo:
		doUninstall()
		return
	case *uninst:
		uninstall()
		return
	case *auto != "":
		sys(pShellExecuteW, 0, wp("runas"), wp(exe), wp("-autostart-do "+*auto), 0, 1)
		return
	case *autoDo == "on":
		runPS(autostartScript(exe))
		return
	case *autoDo == "off":
		runPS(`Unregister-ScheduledTask -TaskName Lightspot -Confirm:$false`)
		return
	}

	if !*portable && !*setup && !runningInstalled() {
		runInstaller() // the install wizard; "Run without installing" relaunches with -portable
		return
	}

	if _, _, e := pCreateMutexW.Call(0, 0, wp("Local\\LightspotSingleton")); e == syscall.Errno(183) {
		return
	}

	_, statErr := os.Stat(settingsPath())
	loadSettings()
	firstRun := statErr != nil || !cfg.Done
	useBlur = cfg.Material != "solid"

	sys(pSetProcessDpiCtx, ^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	loadUsage()
	loadCategories()
	loadRanking()
	loadQueryUsage()
	loadQuicklinks()
	go buildIndex()
	createWindow()
	go iconWorker()
	sys(user32.NewProc("AddClipboardFormatListener"), mainWnd)
	taskbarMsg = sys(pRegisterWindowMsgW, wp("TaskbarCreated"))
	trayAdd()
	setWinMode(cfg.WinKey)

	switch {
	case firstRun:
		openSetup(0)
	case *setup:
		openSettings(0)
	case !applyHotkey():
		openSettings(0)
		setupMsg, setupBad = "Your saved shortcut is in use by another app. Choose a different one.", true
	}
	trimMemory()

	var m msg
	for sys(pGetMessageW, ptr(unsafe.Pointer(&m)), 0, 0, 0) != 0 {
		sys(pTranslateMessage, ptr(unsafe.Pointer(&m)))
		sys(pDispatchMessageW, ptr(unsafe.Pointer(&m)))
	}
}

func runPS(script string) {
	c := exec.Command("powershell.exe", "-NoProfile", "-Command", script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Run()
}
