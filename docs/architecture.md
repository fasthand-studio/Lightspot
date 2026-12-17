# Architecture

Lightspot is a single Go module with no third-party dependencies and no cgo. All Windows APIs are called through `syscall` lazy-loaded DLLs (user32, gdi32, shell32, dwmapi, ole32, advapi32).

## Key ideas

- **One UI thread.** The window, the optional keyboard hook and the message loop all run on one locked OS thread.
- **Own renderer.** Text is drawn with GDI on a black and a white layer to recover per-pixel alpha, supersampled for smooth edges. Shapes are composited in Go with anti-aliasing. The result is shown with a layered window over a Mica / acrylic backdrop.
- **Memory on demand.** Render buffers are allocated when the window shows and freed a few seconds after it hides. The file index is dropped after idle time and the GC is tuned for a small footprint.
- **Icons in a helper process.** Extracting icons loads third-party shell handlers. Lightspot runs this in a disposable child process (`-iconsrv`); if a handler crashes, only the helper dies and the icon falls back to a letter tile.
- **Data, not code.** Categories, ranking and quick links are JSON; user files override built-ins.
- **Self-installing.** The same executable is the installer, uninstaller and app.

## Source map

| File | Purpose |
|---|---|
| `main.go` | Flags, startup, single-instance lock |
| `ui.go`, `render.go`, `mem.go`, `effects.go` | Window, rendering, memory, backdrop, icon cache |
| `search.go`, `index.go`, `smart.go`, `learn.go`, `files.go`, `features.go` | Indexing, matching, ranking, learning, extras |
| `settings.go`, `settingspage.go`, `setup.go` | Settings model and windows |
| `install.go`, `install_ui.go` | Installer and uninstaller |
| `hook.go` | Optional Win-key hook |
| `icons_proc.go`, `engines.go` | Icon helper process, bundled and glyph icons |
| `assets/` | Logo and bundled search-engine logos |
