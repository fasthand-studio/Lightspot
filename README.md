<p align="center">
  <img src="assets/logo.png" alt="Lightspot logo" width="120">
</p>

<h1 align="center">Lightspot</h1>

<p align="center">
  <b>A fast, native Spotlight / Raycast-style app launcher for Windows, written in pure Go.</b><br>
  Launch apps, search files, calculate, run commands and search the web from one keystroke.
</p>

<p align="center">
  <a href="https://github.com/fasthand-studio/Lightspot/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/fasthand-studio/Lightspot"></a>
  <img alt="Platform: Windows 10/11" src="https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0067c0">
  <img alt="Go 1.23+" src="https://img.shields.io/badge/Go-1.23%2B-00ADD8">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green"></a>
</p>

---

## What is Lightspot?

Lightspot is an open-source **keyboard launcher for Windows**, in the spirit of macOS Spotlight and Raycast.
Press a shortcut (default **Alt + Space**), type a few letters, press **Enter**. That's it.

It is built to stay out of your way:

- **Pure Go, no cgo, no web view, no runtime.** One small `.exe` (about 4 MB) that talks to the Windows API directly.
- **Low memory by design.** Render buffers exist only while the window is visible and are released shortly after it hides; the file index is dropped when idle.
- **Native look.** Windows 11 Mica / acrylic backdrop, Segoe UI Variable, real app icons, dark and light themes, system accent colours.
- **Smart, not hard-coded.** Categories, ranking rules and web shortcuts are plain JSON files you can extend.
- **Always on.** Installs like a normal app, starts with Windows and lives in the tray.

## Features

| | |
|---|---|
| **App launcher** | Finds Start menu apps, desktop apps and Microsoft Store (UWP) apps with their real icons. |
| **Smart categories** | Type `browser`, `editor`, `terminal`, `music`, `mail` or `chat` to list matching apps. Your default app and most-used app come first. |
| **Learns from you** | Remembers which result you pick for each query and ranks it first next time. |
| **Inline autocomplete** | The rest of the top result appears as faint text; press **Tab** (or **→**) to complete it. |
| **Calculator** | `2+3*4`, `sqrt(16)` and more, right in the search box. |
| **Web search** | `g`, `yt`, `gh`, `w`, `maps` followed by a term, or any text for your default search engine (Google, DuckDuckGo, ...). |
| **System commands** | Lock, Sleep, Restart, Shut Down, Sign Out, Task Manager, Control Panel, Empty Recycle Bin and more. |
| **Run commands** | `> command` runs it. URLs and file paths (`C:\`, `~\`) open directly. |
| **File search** | Optional indexing of Desktop, Documents, Downloads and folders you choose. |
| **Window switcher & clipboard** | `win <name>` jumps to an open window; optional in-memory clipboard history that is never written to disk. |
| **Right-click actions** | Open, Run as administrator, Open file location, Copy path, Copy name. |
| **Global shortcut** | Alt + Space by default; record any combination. The **Win key** can be used on its own as an opt-in. |
| **Settings app** | Raycast-style window with Shortcut, General, Appearance, Search and About sections. |
| **Real installer** | Installs to Program Files, adds Start menu entry and *Apps & features* uninstall. |

## Download and install

1. Download **`Lightspot.exe`** from the [latest release](https://github.com/fasthand-studio/Lightspot/releases/latest).
2. Run it. A short install wizard lets you pick the install folder, your shortcut and the look.
3. Lightspot starts immediately and from then on at every login. Press **Alt + Space** (or the shortcut you chose).

Windows SmartScreen may warn about an unsigned download; choose *More info → Run anyway*. You can verify the file against the `SHA256SUMS.txt` published with each release.
See [docs/getting-started.md](docs/getting-started.md) for details, portable mode and uninstalling.

## Usage at a glance

| Type | You get |
|---|---|
| `chrome` | The app, ready to launch |
| `browser` | All browsers, your default first |
| `2+3*4` | `14`, Enter copies it |
| `g how to cook rice` | Google search |
| `> ipconfig /all` | Runs the command |
| `C:\Users` | Opens the folder |
| `lock` / `sleep` / `restart` | System commands |
| `lightspot settings` | Opens Lightspot's settings |

Keys: **↑ ↓** move, **Tab / →** accept suggestion, **Enter** run, **Esc** close, **Ctrl+V / U / W** paste, clear, delete word.
Full guide: [docs/usage.md](docs/usage.md).

## Build from source

You only need [Go 1.23+](https://go.dev/dl/) on Windows.

```powershell
git clone https://github.com/fasthand-studio/Lightspot.git
cd Lightspot
go build -ldflags "-H=windowsgui -s -w" -trimpath -o Lightspot.exe .
```

The `.syso` file in the repository embeds the app icon, so the plain `go build` picks it up automatically.

## Documentation

- [Getting started](docs/getting-started.md): install, first run, portable mode, uninstall
- [Usage guide](docs/usage.md): every kind of query and key binding
- [Configuration](docs/configuration.md): `settings.json`, custom categories, quick links and ranking
- [The Windows key](docs/win-key.md): using Win as the launcher key
- [Architecture](docs/architecture.md): how Lightspot stays small and fast
- [FAQ and troubleshooting](docs/faq.md)
- [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

## Why Lightspot?

Windows has no built-in launcher as fast as Spotlight. Lightspot is a lightweight alternative to PowerToys Run, Flow Launcher, Wox and Raycast-style launchers: a single native binary, no background runtime, readable JSON configuration and a source tree small enough to understand in an afternoon.

## License

[MIT](LICENSE) © Fast Hand Studio

Created by [Hasibul Hasan](mailto:hello@hasibulhasan.online) · hello@hasibulhasan.online
