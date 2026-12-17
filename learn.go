package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// ---- ranking data (embedded, user-extensible) ----

//go:embed ranking.json
var defaultRanking []byte

var demoteWords map[string]bool

func loadRanking() {
	var r struct{ Demote []string }
	json.Unmarshal(defaultRanking, &r)
	demoteWords = map[string]bool{}
	for _, w := range r.Demote {
		demoteWords[strings.ToLower(w)] = true
	}
	if b, err := os.ReadFile(filepath.Join(dataDir(), "ranking.json")); err == nil {
		var u struct{ Demote []string }
		if json.Unmarshal(b, &u) == nil {
			for _, w := range u.Demote {
				demoteWords[strings.ToLower(w)] = true
			}
		}
	}
}

// demotePenalty pushes manuals, docs, uninstallers etc. below real apps.
func demotePenalty(name string) int {
	for _, wd := range nameWords(name) {
		if demoteWords[wd] {
			return 450
		}
	}
	return 0
}

// ---- learning: remembers which result you picked for which query ----

var queryUsage = map[string]map[string]int{} // query -> title -> count

func loadQueryUsage() {
	if b, err := os.ReadFile(filepath.Join(dataDir(), "queries.json")); err == nil {
		json.Unmarshal(b, &queryUsage)
	}
}

func learn(q, title string) {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return
	}
	usageMu.Lock()
	if queryUsage[q] == nil {
		queryUsage[q] = map[string]int{}
	}
	queryUsage[q][title]++
	b, _ := json.Marshal(queryUsage)
	usageMu.Unlock()
	go os.WriteFile(filepath.Join(dataDir(), "queries.json"), b, 0o644)
}

func learnedBoost(q, title string) int {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return 0
	}
	usageMu.Lock()
	defer usageMu.Unlock()
	boost := 0
	for sq, m := range queryUsage {
		if c := m[title]; c > 0 && strings.HasPrefix(sq, q) {
			if sq == q {
				boost += c * 150
			} else {
				boost += c * 50
			}
		}
	}
	return min(boost, 900)
}

// aliasScore: match the query against the program a shortcut launches (cmd.exe -> "cmd").
func aliasScore(q, exe string) int {
	if exe == "" {
		return -1
	}
	ql := strings.ToLower(q)
	switch {
	case exe == ql:
		return 900
	case len(ql) >= 2 && strings.HasPrefix(exe, ql):
		return 650
	}
	return -1
}

// ---- resolve .lnk targets via IShellLinkW ----

var (
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")

	clsidShellLink = [16]byte{0x01, 0x14, 0x02, 0x00, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}
	iidShellLinkW  = [16]byte{0xF9, 0x14, 0x02, 0x00, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}
	iidPersistFile = [16]byte{0x0B, 0x01, 0x00, 0x00, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}
)

func vtbl(obj uintptr, idx int) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vt + uintptr(idx)*unsafe.Sizeof(vt)))
}

// resolveLnk returns the lower-case executable base name a shortcut points to ("" if unknown).
// Must run on a COM-initialised thread.
func resolveLnk(path string) string {
	var sl uintptr
	if hr, _, _ := pCoCreateInstance.Call(ptr(unsafe.Pointer(&clsidShellLink)), 0, 1,
		ptr(unsafe.Pointer(&iidShellLinkW)), ptr(unsafe.Pointer(&sl))); hr != 0 || sl == 0 {
		return ""
	}
	defer syscall.SyscallN(vtbl(sl, 2), sl)
	var pf uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(sl, 0), sl, ptr(unsafe.Pointer(&iidPersistFile)), ptr(unsafe.Pointer(&pf))); hr != 0 || pf == 0 {
		return ""
	}
	defer syscall.SyscallN(vtbl(pf, 2), pf)
	if hr, _, _ := syscall.SyscallN(vtbl(pf, 5), pf, wp(path), 0); hr != 0 { // IPersistFile::Load
		return ""
	}
	buf := make([]uint16, 520)
	if hr, _, _ := syscall.SyscallN(vtbl(sl, 3), sl, ptr(unsafe.Pointer(&buf[0])), 520, 0, 0); hr != 0 { // GetPath
		return ""
	}
	// A shortcut with arguments is a script/launcher, not the program itself.
	args := make([]uint16, 520)
	if hr, _, _ := syscall.SyscallN(vtbl(sl, 10), sl, ptr(unsafe.Pointer(&args[0])), 520); hr == 0 && strings.TrimSpace(syscall.UTF16ToString(args)) != "" {
		return ""
	}
	p := syscall.UTF16ToString(buf)
	if !strings.HasSuffix(strings.ToLower(p), ".exe") {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
}

func initCOMThread() {
	runtime.LockOSThread()
	sys(pCoInitializeEx, 0, 2)
}
