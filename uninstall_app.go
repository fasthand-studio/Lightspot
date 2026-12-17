package main

import (
	"os/exec"
	"strings"
	"syscall"
)

const appsFolderPrefix = `shell:AppsFolder\`

// canUninstall reports whether a result is an installed app that can be removed.
func canUninstall(it Item) bool {
	switch it.Tag {
	case "File", "Folder", "Web", "URL", "Cmd":
		return false
	}
	return strings.HasPrefix(it.Icon, appsFolderPrefix) || (it.Path != "" && it.Icon != "")
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func runPowerShell(script string) {
	c := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if c.Start() == nil {
		go c.Wait()
	}
}

// uninstallApp removes the chosen app: Store apps are removed after a confirmation;
// classic apps run their own uninstaller (found in the Windows uninstall registry keys);
// if no uninstaller is found, Settings > Installed apps opens instead.
func uninstallApp(it Item) {
	if strings.EqualFold(it.Title, "Lightspot") {
		go uninstall()
		return
	}
	go func() {
		if aumid := strings.TrimPrefix(it.Icon, appsFolderPrefix); aumid != it.Icon && strings.Contains(aumid, "!") {
			if ask("Uninstall "+it.Title+"?", false) != 6 { // IDYES
				return
			}
			fam := aumid[:strings.Index(aumid, "!")]
			runPowerShell("Get-AppxPackage | Where-Object { $_.PackageFamilyName -eq " + psQuote(fam) + " } | Remove-AppxPackage")
			return
		}
		runPowerShell(`$n = ` + psQuote(it.Title) + `
$keys = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*','HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
$apps = Get-ItemProperty $keys -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -and $_.UninstallString }
$m = $apps | Where-Object { $_.DisplayName -eq $n } | Select-Object -First 1
if (-not $m) { $m = $apps | Where-Object { $_.DisplayName -like "*$n*" -or $n -like "*$($_.DisplayName)*" } | Select-Object -First 1 }
if ($m) { Start-Process cmd.exe -ArgumentList '/c', $m.UninstallString } else { Start-Process 'ms-settings:appsfeatures' }`)
	}()
}
