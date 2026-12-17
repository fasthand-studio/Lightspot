package main

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
)

// The user's own default apps, read from Windows (never hard-coded): every file
// type under FileExts\*\UserChoice and every protocol under UrlAssociations\*\UserChoice.
// Apps that are the user's default for something get a ranking boost and a
// "Default for .pdf, https..." subtitle; typing a file type ("pdf", ".txt") shows its default app.

var (
	defMu          sync.RWMutex
	defaultExes    = map[string][]string{} // exe base name -> labels (".pdf", "https", ...)
	defaultByLabel = map[string]string{}   // label -> exe base name
)

func loadDefaults() {
	exes := map[string][]string{}
	byLabel := map[string]string{}
	cache := map[string]string{} // ProgId -> exe base
	resolve := func(progID string) string {
		if v, ok := cache[progID]; ok {
			return v
		}
		exe := exeFromCommand(regRead(syscall.HKEY_CLASSES_ROOT, progID+`\shell\open\command`, ""))
		base := ""
		if strings.HasSuffix(strings.ToLower(exe), ".exe") {
			base = strings.ToLower(strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)))
		}
		switch base { // generic host processes say nothing about which app is meant
		case "explorer", "rundll32", "dllhost", "wscript", "cscript", "msiexec":
			base = ""
		}
		cache[progID] = base
		return base
	}
	add := func(label, progID string) {
		if progID == "" {
			return
		}
		if exe := resolve(progID); exe != "" {
			exes[exe] = append(exes[exe], label)
			byLabel[strings.ToLower(label)] = exe
		}
	}
	const fe = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts`
	for _, ext := range regSubkeys(syscall.HKEY_CURRENT_USER, fe) {
		add(strings.ToLower(ext), regRead(syscall.HKEY_CURRENT_USER, fe+`\`+ext+`\UserChoice`, "ProgId"))
	}
	const ua = `Software\Microsoft\Windows\Shell\Associations\UrlAssociations`
	for _, p := range regSubkeys(syscall.HKEY_CURRENT_USER, ua) {
		add(strings.ToLower(p), regRead(syscall.HKEY_CURRENT_USER, ua+`\`+p+`\UserChoice`, "ProgId"))
	}
	for k := range exes {
		sort.Strings(exes[k])
	}
	defMu.Lock()
	defaultExes, defaultByLabel = exes, byLabel
	defMu.Unlock()
}

// entryKeys are the identifiers an entry can be matched on: its program name,
// or (for Store apps without one) its display name and name words.
func entryKeys(e Entry) []string {
	if e.Exe != "" {
		return []string{e.Exe}
	}
	l := strings.ToLower(e.Name)
	return append([]string{strings.ReplaceAll(l, " ", "")}, nameWords(l)...)
}

func defaultLabels(e Entry) []string {
	defMu.RLock()
	defer defMu.RUnlock()
	for _, k := range entryKeys(e) {
		if l := defaultExes[k]; len(l) > 0 {
			return l
		}
	}
	return nil
}

func defaultSub(labels []string) string {
	n := len(labels)
	if n > 3 {
		return "Default for " + strings.Join(labels[:3], ", ") + " +" + itoa(n-3)
	}
	return "Default for " + strings.Join(labels, ", ")
}

// defaultForExt: typing "pdf" / ".pdf" lists the app the user chose for that file type.
func defaultForExt(q string) []Item {
	ql := strings.ToLower(strings.TrimSpace(q))
	if len(ql) < 2 || len(ql) > 6 || strings.ContainsAny(ql, " /\\") {
		return nil
	}
	label := ql
	if !strings.HasPrefix(label, ".") {
		label = "." + label
	}
	defMu.RLock()
	exe := defaultByLabel[label]
	defMu.RUnlock()
	if exe == "" {
		return nil
	}
	var out []Item
	idxMu.RLock()
	for _, e := range entries {
		match := false
		for _, k := range entryKeys(e) {
			match = match || k == exe
		}
		if match {
			e := e
			out = append(out, Item{Title: e.Name, Sub: "Default app for " + label, Tag: "Default", Icon: e.IconKey(), Score: 2000, Run: func() { launch(e) }})
			if len(out) == 2 {
				break
			}
		}
	}
	idxMu.RUnlock()
	return out
}
