# FAQ and troubleshooting

**Is it safe? Why does SmartScreen warn me?**
The release executable is not code-signed, so Windows shows a warning for new downloads. The full source is in this repository and each release lists a SHA-256 checksum.

**Lightspot doesn't open when I press the shortcut.**
Check that it is running (tray icon, possibly under the `^` arrow). Another program may already use Alt + Space; record a different shortcut in Settings → Shortcut.

**I can't see the tray icon.**
Windows 11 hides new tray icons. Click `^` next to the clock and drag the icon onto the taskbar.

**The Win key opens the Start menu.**
The Win key is opt-in. See [win-key.md](win-key.md).

**An app is missing from results.**
Type `reload index` to rescan. Store apps are cached for 24 hours.

**Does it send my data anywhere?**
No. There is no telemetry or network use apart from opening the web search you ask for. Clipboard history stays in memory.

**Where are logs?**
Only unexpected errors are written to `%APPDATA%\Lightspot\crash.log`.

**How do I reset everything?**
Quit Lightspot and delete `%APPDATA%\Lightspot`, or use *Settings → About → Reset*.

**Which Windows versions work?**
Windows 10 and 11, 64-bit. Mica is Windows 11 only.
