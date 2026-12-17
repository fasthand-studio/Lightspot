# Configuration

Everything lives in `%APPDATA%\Lightspot`. Most options are in the **Settings** window (tray icon → Settings, or type `lightspot settings`); the files below are for power users.

## settings.json

| Key | Values | Meaning |
|---|---|---|
| `hotMods`, `hotVK` | numbers | The shortcut (modifier flags and virtual-key code). Use the recorder in Settings instead of editing these. |
| `winKey` | `"off"` / `"tap"` | `tap` lets a lone Win key press open Lightspot. Default `off`. See [win-key.md](win-key.md). |
| `theme` | `system` / `dark` / `light` | Colour scheme |
| `accent` | `neutral` `blue` `purple` `pink` `green` `orange` | Accent colour |
| `material` | `mica` / `solid` | Window background |
| `position` | `top` / `center` | Where the window appears |
| `maxResults` | 4 to 8 | Number of rows |
| `hideOnBlur` | true / false | Close when you click elsewhere |
| `animations` | true / false | Smooth transitions |
| `fileSearch` | true / false | Index files |
| `clipboard` | true / false | In-memory clipboard history |
| `autostart` | true / false | Start at login |
| `searchEngine` | quick-link keyword, e.g. `g`, `ddg` | Engine for the web fallback |
| `fileRoots` | list of folders | Extra folders to index |

## Custom categories (`categories.json`)

Built-in categories ship inside the app. Put a file with the same format in `%APPDATA%\Lightspot\categories.json`; an entry with the same `label` replaces the built-in one.
A category with `"protocol": "https"` or `"mailto"` lists the apps Windows has registered for that protocol and marks your default. Other categories match by words in the app name.

## Quick links (`quicklinks.json`)

```json
[
  { "keyword": "ddg", "name": "DuckDuckGo", "url": "https://duckduckgo.com/?q={q}" }
]
```

`{q}` is replaced by your search term. Add your own keywords in `%APPDATA%\Lightspot\quicklinks.json`.
A logo is shown for an engine when a PNG named after its domain label exists in `assets/engines/` at build time (for example `google.png`); otherwise your browser's icon is used.

## Ranking (`ranking.json`)

Lists words that demote results such as documentation, help and uninstall shortcuts. Extend it in `%APPDATA%\Lightspot\ranking.json`.
