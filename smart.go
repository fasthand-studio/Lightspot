package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

// Category search: typing "browser", "mail", "editor"... lists matching apps
// with the one you use most (or your system default) on top.
//
// Nothing is hard-coded per machine:
//   - categories with a "protocol" (https, mailto) find apps through the same
//     registry data Windows' Default Apps page uses (RegisteredApplications),
//     and the default comes from the user's own UserChoice setting;
//   - other categories match by app-name words listed in categories.json.
//
// Users can add/override categories in %APPDATA%\Lightspot\categories.json
// (same format; an entry with an existing "label" replaces the built-in one).

//go:embed categories.json
var defaultCategories []byte

type category struct {
	Label    string   `json:"label"`
	Keywords []string `json:"keywords"`
	Apps     []string `json:"apps"`
	Protocol string   `json:"protocol"`
	Exclude  []string `json:"exclude"`
}

var categories []category

func loadCategories() {
	json.Unmarshal(defaultCategories, &categories)
	b, err := os.ReadFile(filepath.Join(dataDir(), "categories.json"))
	if err != nil {
		return
	}
	var user []category
	if json.Unmarshal(b, &user) != nil {
		return
	}
	for _, u := range user {
		replaced := false
		for i := range categories {
			if strings.EqualFold(categories[i].Label, u.Label) {
				categories[i], replaced = u, true
			}
		}
		if !replaced {
			categories = append(categories, u)
		}
	}
}

func categoryFor(q string) *category {
	ql := strings.ToLower(strings.TrimSpace(q))
	if len(ql) < 3 {
		return nil
	}
	for i := range categories {
		for _, k := range categories[i].Keywords {
			if strings.HasPrefix(strings.ToLower(k), ql) {
				return &categories[i]
			}
		}
	}
	return nil
}

func nameWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return isSep(r) || r == '(' || r == ')' })
}

func (c *category) matches(e Entry) bool {
	low := strings.ToLower(e.Name + " " + e.Target)
	for _, x := range c.Exclude {
		if x != "" && strings.Contains(low, strings.ToLower(x)) {
			return false
		}
	}
	if c.Protocol != "" && e.Handles[c.Protocol] != "" {
		return true
	}
	for _, wd := range nameWords(e.Name) {
		for _, a := range c.Apps {
			if wd == strings.ToLower(a) {
				return true
			}
		}
	}
	return false
}

func categoryItems(c *category) []Item {
	defID := ""
	if c.Protocol != "" {
		defID = defaultProgID(c.Protocol)
	}
	var out []Item
	idxMu.RLock()
	for _, e := range entries {
		if !c.matches(e) {
			continue
		}
		e := e
		n := usage[strings.ToLower(e.Name)]
		sc := n*100 + 1
		sub := "Installed " + strings.ToLower(c.Label)
		if n > 0 {
			sub = "Used " + itoa(n) + "x"
		}
		if c.Protocol != "" && sameProg(e.Handles[c.Protocol], defID) {
			sc += 50
			sub = "Default " + strings.ToLower(c.Label) + " · " + sub
		}
		out = append(out, Item{Title: e.Name, Sub: sub, Tag: c.Label, Icon: e.IconKey(), Path: e.path(), Score: sc, Run: func() { launch(e) }})
	}
	idxMu.RUnlock()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > 0 && out[0].Score >= 100 {
		out[0].Sub = "Most used · " + strings.TrimPrefix(out[0].Sub, "Default "+strings.ToLower(c.Label)+" · ")
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// ---- registry helpers ----

var pRegEnumValueW = syscall.NewLazyDLL("advapi32.dll").NewProc("RegEnumValueW")

func regRead(hive syscall.Handle, path, name string) string {
	var h syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(hive, p, 0, syscall.KEY_READ, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	var np *uint16
	if name != "" {
		np, _ = syscall.UTF16PtrFromString(name)
	}
	var typ, size uint32 = 0, 2048
	buf := make([]uint16, size/2)
	if syscall.RegQueryValueEx(h, np, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func regValueNames(hive syscall.Handle, path string) []string {
	var h syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(hive, p, 0, syscall.KEY_READ, &h) != nil {
		return nil
	}
	defer syscall.RegCloseKey(h)
	var out []string
	for i := uintptr(0); ; i++ {
		buf := make([]uint16, 512)
		n := uint32(len(buf))
		if r, _, _ := pRegEnumValueW.Call(uintptr(h), i, ptr(unsafe.Pointer(&buf[0])), ptr(unsafe.Pointer(&n)), 0, 0, 0, 0); r != 0 {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}

func regDword(path, name string) (uint32, bool) {
	var h syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, p, 0, syscall.KEY_READ, &h) != nil {
		return 0, false
	}
	defer syscall.RegCloseKey(h)
	n, _ := syscall.UTF16PtrFromString(name)
	var typ, size uint32 = 0, 4
	var v uint32
	if syscall.RegQueryValueEx(h, n, nil, &typ, (*byte)(unsafe.Pointer(&v)), &size) != nil {
		return 0, false
	}
	return v, true
}

func exeFromCommand(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if strings.HasPrefix(cmd, `"`) {
		if j := strings.Index(cmd[1:], `"`); j >= 0 {
			cmd = cmd[1 : j+1]
		}
	} else if j := strings.Index(strings.ToLower(cmd), ".exe"); j >= 0 {
		cmd = cmd[:j+4]
	}
	for {
		i := strings.Index(cmd, "%")
		if i < 0 {
			break
		}
		j := strings.Index(cmd[i+1:], "%")
		if j < 0 {
			break
		}
		cmd = cmd[:i] + os.Getenv(cmd[i+1:i+1+j]) + cmd[i+j+2:]
	}
	return cmd
}

func sameProg(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a != "" && b != "" && (a == b || strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

// defaultProgID is the user's chosen handler for a protocol (https, mailto...).
func defaultProgID(proto string) string {
	return regRead(syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\`+proto+`\UserChoice`, "ProgId")
}

var hexSuffix = regexp.MustCompile(`[-_ ][0-9A-Fa-f]{12,}$`)

// protocolHandlers returns every installed app registered for one of the
// protocols, exactly the list Windows' Default Apps settings is built from.
func protocolHandlers(protos []string) []Entry {
	var out []Entry
	byExe := map[string]int{}
	for _, hive := range []syscall.Handle{syscall.HKEY_LOCAL_MACHINE, syscall.HKEY_CURRENT_USER} {
		for _, regName := range regValueNames(hive, `SOFTWARE\RegisteredApplications`) {
			capPath := regRead(hive, `SOFTWARE\RegisteredApplications`, regName)
			if capPath == "" {
				continue
			}
			handles := map[string]string{}
			var exe string
			for _, pr := range protos {
				id := regRead(hive, capPath+`\URLAssociations`, pr)
				if id == "" {
					continue
				}
				e := exeFromCommand(regRead(syscall.HKEY_CLASSES_ROOT, id+`\shell\open\command`, ""))
				if _, err := os.Stat(e); err != nil {
					continue
				}
				handles[pr], exe = id, e
			}
			if len(handles) == 0 {
				continue
			}
			name := regRead(hive, capPath, "ApplicationName")
			if name == "" || strings.HasPrefix(name, "@") {
				name = hexSuffix.ReplaceAllString(regName, "")
			}
			key := strings.ToLower(exe)
			if i, ok := byExe[key]; ok {
				for k, v := range handles {
					out[i].Handles[k] = v
				}
				continue
			}
			byExe[key] = len(out)
			out = append(out, Entry{Name: name, Target: exe, Handles: handles})
		}
	}
	return out
}

func protocolsNeeded() []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range categories {
		if c.Protocol != "" && !seen[c.Protocol] {
			seen[c.Protocol] = true
			out = append(out, c.Protocol)
		}
	}
	return out
}

func regSubkeys(hive syscall.Handle, path string) []string {
	var h syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(hive, p, 0, syscall.KEY_READ, &h) != nil {
		return nil
	}
	defer syscall.RegCloseKey(h)
	var out []string
	for i := uint32(0); ; i++ {
		buf := make([]uint16, 256)
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(h, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}

// browserIcon returns the icon key of the user's default web browser ("" if unknown),
// so web-search and URL rows show the real browser instead of a letter tile.
func browserIcon() string {
	id := defaultProgID("https")
	if id == "" {
		id = defaultProgID("http")
	}
	if id == "" {
		return ""
	}
	idxMu.RLock()
	defer idxMu.RUnlock()
	for _, e := range entries {
		if sameProg(e.Handles["https"], id) || sameProg(e.Handles["http"], id) {
			return e.IconKey()
		}
	}
	return ""
}
