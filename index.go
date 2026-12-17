package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Entry struct {
	Name    string
	Target  string
	AppID   bool
	Exe     string            // base name of the program the shortcut launches, e.g. "cmd"
	Handles map[string]string // protocol -> ProgId, for apps registered as https/mailto/... handlers
}

func (e Entry) Sub() string {
	if e.AppID {
		return "Store / system app"
	}
	if i := strings.Index(e.Target, `Start Menu\Programs\`); i >= 0 {
		if d := filepath.Dir(e.Target[i+len(`Start Menu\Programs\`):]); d != "." {
			return d
		}
	}
	return "Application"
}

var (
	idxMu   sync.RWMutex
	entries []Entry
	usage   = map[string]int{}
	usageMu sync.Mutex
)

func dataDir() string {
	d := filepath.Join(os.Getenv("APPDATA"), "Lightspot")
	os.MkdirAll(d, 0o755)
	return d
}

func loadUsage() {
	if b, err := os.ReadFile(filepath.Join(dataDir(), "usage.json")); err == nil {
		json.Unmarshal(b, &usage)
	}
}

func bumpUsage(name string) {
	usageMu.Lock()
	usage[strings.ToLower(name)]++
	b, _ := json.Marshal(usage)
	usageMu.Unlock()
	os.WriteFile(filepath.Join(dataDir(), "usage.json"), b, 0o644)
}

func runHidden(name string, args ...string) {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if c.Start() == nil {
		go c.Wait()
	}
}

func launch(e Entry) {
	go bumpUsage(e.Name)
	if e.AppID {
		shellExecute("explorer.exe", `shell:AppsFolder\`+e.Target)
	} else {
		shellExecute(e.Target, "")
	}
}

func topUsed(n int) []Item {
	idxMu.RLock()
	defer idxMu.RUnlock()
	var out []Item
	for _, e := range entries {
		if c := usage[strings.ToLower(e.Name)]; c > 0 {
			e := e
			out = append(out, Item{Title: e.Name, Sub: e.Sub(), Tag: "App", Icon: e.IconKey(), Path: e.path(), Score: c, Run: func() { launch(e) }})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// buildIndex scans Start Menu shortcuts synchronously (fast), then asks
// PowerShell for Store/UWP apps in the background and merges them in.
func buildIndex() {
	initCOMThread() // shortcut resolution needs COM on this (locked) thread
	roots := []string{
		filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`),
		filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`),
	}
	seen := map[string]bool{}
	var list []Entry
	for _, r := range roots {
		filepath.WalkDir(r, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext != ".lnk" && ext != ".url" && ext != ".appref-ms" {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), filepath.Ext(p))
			k := strings.ToLower(name)
			if seen[k] || strings.Contains(k, "uninstall") {
				return nil
			}
			seen[k] = true
			exe := ""
			if ext == ".lnk" {
				exe = resolveLnk(p)
			}
			list = append(list, Entry{Name: name, Target: p, Exe: exe})
			return nil
		})
	}
	for _, h := range protocolHandlers(protocolsNeeded()) {
		merged := false
		hl := strings.ToLower(h.Name)
		for k := range list {
			ln := strings.ToLower(list[k].Name)
			if ln == hl || strings.Contains(ln, hl) || strings.Contains(hl, ln) {
				if list[k].Handles == nil {
					list[k].Handles = map[string]string{}
				}
				for p, id := range h.Handles {
					list[k].Handles[p] = id
				}
				if list[k].Exe == "" && strings.HasSuffix(strings.ToLower(h.Target), ".exe") {
					list[k].Exe = strings.ToLower(strings.TrimSuffix(filepath.Base(h.Target), ".exe"))
				}
				merged = true
				break
			}
		}
		if !merged && !seen[hl] {
			seen[hl] = true
			if strings.HasSuffix(strings.ToLower(h.Target), ".exe") {
				h.Exe = strings.ToLower(strings.TrimSuffix(filepath.Base(h.Target), ".exe"))
			}
			list = append(list, h)
		}
	}
	idxMu.Lock()
	entries = list
	idxMu.Unlock()
	loadDefaults()

	// Store/UWP apps: cached for 24 h so we do not spawn PowerShell on every start.
	cache := filepath.Join(dataDir(), "uwp-cache.json")
	var out []byte
	var err error
	if st, e := os.Stat(cache); e == nil && time.Since(st.ModTime()) < 24*time.Hour && !forceRefresh {
		out, _ = os.ReadFile(cache)
	}
	forceRefresh = false
	if len(out) == 0 {
		out, err = func() ([]byte, error) {
			c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
				"[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-StartApps | ConvertTo-Json -Compress")
			c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
			return c.Output()
		}()
		if err != nil {
			trimMemory()
			return
		}
		os.WriteFile(cache, out, 0o644)
	}
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	var apps []struct{ Name, AppID string }
	if json.Unmarshal(out, &apps) != nil {
		var one struct{ Name, AppID string }
		if json.Unmarshal(out, &one) != nil {
			return
		}
		apps = append(apps, one)
	}
	idxMu.Lock()
	for _, a := range apps {
		k := strings.ToLower(a.Name)
		if a.Name == "" || seen[k] || strings.Contains(k, "uninstall") {
			continue
		}
		seen[k] = true
		entries = append(entries, Entry{Name: a.Name, Target: a.AppID, AppID: true})
	}
	idxMu.Unlock()
	trimMemory()
}

var forceRefresh bool

func commands() []Item {
	mk := func(title, sub string, run func()) Item { return Item{Title: title, Sub: sub, Tag: "Cmd", Run: run} }
	gl := func(it Item, cp, col string) Item { it.Icon = "glyph:" + cp + ":" + col; return it }
	own := func(it Item) Item { it.Icon = "embed:lightspot"; return it } // Lightspot's own commands wear its logo
	return []Item{
		gl(mk("Lock", "Lock this PC", func() { runHidden("rundll32.exe", "user32.dll,LockWorkStation") }), "E72E", "3B6FD4"),
		gl(mk("Sleep", "Suspend", func() { runHidden("rundll32.exe", "powrprof.dll,SetSuspendState", "0,1,0") }), "E708", "5B5BD6"),
		gl(mk("Restart", "In 15 s (use 'Cancel Shutdown' to abort)", func() { runHidden("shutdown", "/r", "/t", "15") }), "E777", "E08A1E"),
		gl(mk("Shut Down", "In 15 s (use 'Cancel Shutdown' to abort)", func() { runHidden("shutdown", "/s", "/t", "15") }), "E7E8", "D64545"),
		gl(mk("Cancel Shutdown", "shutdown /a", func() { runHidden("shutdown", "/a") }), "E711", "6B7280"),
		gl(mk("Sign Out", "Log off", func() { runHidden("shutdown", "/l") }), "F3B1", "6B7280"),
		gl(mk("Task Manager", "taskmgr", func() { shellExecute("taskmgr.exe", "") }), "E9D9", "2E9E6B"),
		gl(mk("Settings", "ms-settings:", func() { shellExecute("ms-settings:", "") }), "E713", "6B7280"),
		gl(mk("Control Panel", "control", func() { shellExecute("control.exe", "") }), "E9F5", "3B8FD4"),
		gl(mk("Empty Recycle Bin", "Clear-RecycleBin", func() {
			runHidden("powershell.exe", "-NoProfile", "-Command", "Clear-RecycleBin -Force")
		}), "E74D", "6B7280"),
		own(mk("Reload Index", "Rescan Start Menu and apps", func() { forceRefresh = true; go buildIndex() })),
		own(mk("Lightspot Settings", "Shortcut, theme and behavior", func() { openSettings(0) })),
		own(mk("Quit Lightspot", "Exit", func() { sys(pPostMessageW, mainWnd, wmClose, 0, 0) })),
	}
}

func (e Entry) IconKey() string {
	if e.AppID {
		return `shell:AppsFolder\` + e.Target
	}
	return e.Target
}
