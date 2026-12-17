# Getting started

## Requirements

- Windows 10 or Windows 11 (64-bit). Mica backdrop needs Windows 11; Windows 10 gets a solid or acrylic look.

## Install

1. Download `Lightspot.exe` from the [latest release](https://github.com/fasthand-studio/Lightspot/releases/latest).
2. Double-click it. If Lightspot is not installed yet, the install wizard opens:
   - **Welcome**: what will happen.
   - **Options**: install folder (default `C:\Program Files\Lightspot`), Start menu shortcut, desktop shortcut, start at login.
   - **Shortcut**: shows the default (**Alt + Space**). Press *Record* to choose your own combination, including the Win key on its own.
   - **Appearance**: theme, accent colour and background material.
   - **Install**: one Windows permission prompt (UAC) is needed to write to Program Files.
3. When the install finishes, Lightspot starts right away and appears in the system tray. It starts with Windows from then on.

If the tray icon is hidden, click the `^` arrow next to the clock and drag the Lightspot icon onto the taskbar.

## First use

Press your shortcut (default **Alt + Space**), type, press **Enter**. Press **Esc** or click elsewhere to dismiss.
Open the settings any time from the tray icon, or type `lightspot settings`.

## Portable mode

Run `Lightspot.exe -portable` from any folder to use it without installing. Choose *Run without installing* in the wizard for the same effect.

## Command-line options

| Option | Effect |
|---|---|
| `-install` | Start the install wizard |
| `-portable` | Run this copy without installing |
| `-setup` | Open the settings window |
| `-uninstall` | Uninstall (asks whether to delete your settings) |
| `-autostart on` / `off` | Add or remove the start-at-login task |

## Update

Download the new `Lightspot.exe` and run it. The wizard offers **Update**, closes the running copy, replaces the files and starts the new version. Your settings are kept.

## Uninstall

Use *Settings → Apps → Installed apps → Lightspot → Uninstall*, or run `"C:\Program Files\Lightspot\Lightspot.exe" -uninstall`.
You are asked whether to also delete your settings in `%APPDATA%\Lightspot`.

## Where Lightspot keeps data

| Path | Contents |
|---|---|
| `%APPDATA%\Lightspot\settings.json` | Your settings |
| `%APPDATA%\Lightspot\queries.json` | What you picked for each query (for ranking) |
| `%APPDATA%\Lightspot\uwp-cache.json` | Cached list of Store apps |
| `%APPDATA%\Lightspot\crash.log` | Only written if something goes wrong |
