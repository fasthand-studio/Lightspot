package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Native install: Lightspot copies itself to %ProgramFiles%\Lightspot, adds a Start Menu
// shortcut and an Apps & features (Add/Remove programs) entry, and can uninstall itself.
// No third-party installer is needed; the same Lightspot.exe is the installer.
//
//	Lightspot.exe                 not installed -> offers to install (Yes / run once / cancel)
//	Lightspot.exe -portable       run from where it is, never ask
//	Lightspot.exe -uninstall      remove it (also reachable from Settings > Apps & features)

const uninstSub = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Lightspot`

func defaultInstallDir() string { return filepath.Join(os.Getenv("ProgramFiles"), "Lightspot") }

// installDir is where Lightspot is installed (from its Apps & features entry), else the default.
func installDir() string {
	if v := regRead(syscall.HKEY_LOCAL_MACHINE, uninstSub, "InstallLocation"); v != "" {
		return v
	}
	return defaultInstallDir()
}
func installedExe() string { return filepath.Join(installDir(), "Lightspot.exe") }
func desktopLnk() string   { return filepath.Join(os.Getenv("PUBLIC"), `Desktop\Lightspot.lnk`) }

const (
	appVersion = "1.0.0"
	uninstKey  = `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\Lightspot`
)

func startMenuLnk() string {
	return filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs\Lightspot.lnk`)
}

func runningInstalled() bool {
	exe, err := os.Executable()
	return err == nil && strings.EqualFold(filepath.Clean(exe), installedExe())
}

// isInstalled needs the Apps & features entry as well as the file: a folder left over
// from an uninstall (e.g. an exe that was still running) does not count.
func isInstalled() bool {
	if regRead(syscall.HKEY_LOCAL_MACHINE, uninstSub, "InstallLocation") == "" {
		return false
	}
	_, err := os.Stat(installedExe())
	return err == nil
}

func isAdmin() bool {
	r, _, _ := shell32.NewProc("IsUserAnAdmin").Call()
	return r != 0
}

// ask shows a Yes/No(/Cancel) box and returns 6 (Yes), 7 (No) or 2 (Cancel).
func ask(text string, cancel bool) uintptr {
	fl := uintptr(0x4 | 0x20) // MB_YESNO | MB_ICONQUESTION
	if cancel {
		fl = 0x3 | 0x20 // MB_YESNOCANCEL
	}
	return sys(pMessageBoxW, 0, wp(text), wp("Lightspot"), fl)
}

// elevate re-runs this exe as administrator with args (one UAC prompt).
func elevate(args string) {
	exe, _ := os.Executable()
	sys(pShellExecuteW, 0, wp("runas"), wp(exe), wp(args), 0, 1)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	var out *os.File
	for i := 0; i < 20; i++ { // the old copy may take a moment to release the file
		if out, err = os.Create(dst); err == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// killOthers stops every other running Lightspot (an older copy, the tray app, icon helpers)
// except this process and the install wizard that started it (keep). A running copy would
// otherwise hold the single-instance lock and the new one would exit at once.
func killOthers(keep int) {
	runPS(fmt.Sprintf(`Get-Process -Name Lightspot -ErrorAction SilentlyContinue | Where-Object {$_.Id -ne %d -and $_.Id -ne %d} | Stop-Process -Force`, os.Getpid(), keep))
	time.Sleep(700 * time.Millisecond)
}

func regAdd(name, typ, val string) {
	c := exec.Command("reg", "add", uninstKey, "/v", name, "/t", typ, "/d", val, "/f")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Run()
}

func autostartScript(exe string) string {
	return `$a=New-ScheduledTaskAction -Execute '` + exe + `';` +
		`$t=New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME;` +
		`$p=New-ScheduledTaskPrincipal -UserId $env:USERNAME -LogonType Interactive -RunLevel Highest;` +
		`$s=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -Priority 3;` +
		`Register-ScheduledTask -TaskName Lightspot -Action $a -Trigger $t -Principal $p -Settings $s -Force`
}

// doInstall runs elevated. It reports success or the error text in resultFile (if given).
func doInstall(dir string, startMenu, desktop, autorun bool, resultFile string, parent int) {
	err := installTo(dir, startMenu, desktop, autorun, parent)
	if resultFile != "" {
		msg := "ok"
		if err != nil {
			msg = err.Error()
		}
		os.WriteFile(resultFile, []byte(msg), 0o644)
	} else if err != nil {
		msgBox(err.Error())
	}
}

func installTo(dir string, startMenu, desktop, autorun bool, parent int) error {
	if !isAdmin() {
		return fmt.Errorf("administrator permission is needed to install")
	}
	if dir == "" {
		dir = defaultInstallDir()
	}
	self, _ := os.Executable()
	dst := filepath.Join(dir, "Lightspot.exe")
	if !strings.EqualFold(filepath.Clean(self), dst) {
		killOthers(parent)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("could not create %s: %v", dir, err)
		}
		if err := copyFile(self, dst); err != nil {
			return fmt.Errorf("could not copy Lightspot: %v", err)
		}
	}
	mkLnk := func(path string) {
		runPS(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('` + path + `');` +
			`$s.TargetPath='` + dst + `';$s.WorkingDirectory='` + dir + `';$s.Description='Lightspot launcher';$s.Save()`)
	}
	if startMenu {
		mkLnk(startMenuLnk())
	} else {
		os.Remove(startMenuLnk())
		os.Remove(desktopLnk())
	}
	if desktop {
		mkLnk(desktopLnk())
	}
	regAdd("DisplayName", "REG_SZ", "Lightspot")
	regAdd("DisplayVersion", "REG_SZ", appVersion)
	regAdd("Publisher", "REG_SZ", "Lightspot")
	regAdd("InstallLocation", "REG_SZ", dir)
	regAdd("DisplayIcon", "REG_SZ", dst)
	regAdd("UninstallString", "REG_SZ", `"`+dst+`" -uninstall`)
	regAdd("NoModify", "REG_DWORD", "1")
	regAdd("NoRepair", "REG_DWORD", "1")
	regAdd("EstimatedSize", "REG_DWORD", "4000")
	if autorun {
		runPS(autostartScript(dst))
	} else {
		// an existing autostart task must at least point at the installed copy
		runPS(`if (Get-ScheduledTask -TaskName Lightspot -ErrorAction SilentlyContinue) {` + autostartScript(dst) + `}`)
	}
	return nil
}

// uninstall asks, then elevates (non-elevated part so the question and the settings
// folder belong to the real user).
func uninstall() {
	if ask("Remove Lightspot from this PC?", false) != 6 {
		return
	}
	if ask("Also delete your Lightspot settings and history?", false) == 6 {
		os.RemoveAll(filepath.Join(os.Getenv("APPDATA"), "Lightspot"))
	}
	elevate("-uninstall-do")
}

// doUninstall runs elevated.
func doUninstall() {
	dir := installDir() // read before the registry entry is removed
	killOthers(0)
	runPS(`Unregister-ScheduledTask -TaskName Lightspot -Confirm:$false -ErrorAction SilentlyContinue`)
	os.Remove(startMenuLnk())
	os.Remove(desktopLnk())
	c := exec.Command("reg", "delete", uninstKey, "/f")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Run()
	// the exe may be running from the folder being removed: keep trying after we exit
	d := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
		`1..30 | ForEach-Object { Start-Sleep -Seconds 1; Remove-Item -LiteralPath '`+dir+`' -Recurse -Force -ErrorAction SilentlyContinue; if (-not (Test-Path -LiteralPath '`+dir+`')) { break } }`)
	d.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	d.Start()
}
