package main

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ================= quicklinks / web search engines (data, user-extensible) =================

//go:embed quicklinks.json
var defaultQuicklinks []byte

type quicklink struct{ Keyword, Name, URL string }

var quicklinks []quicklink

func loadQuicklinks() {
	json.Unmarshal(defaultQuicklinks, &quicklinks)
	b, err := os.ReadFile(filepath.Join(dataDir(), "quicklinks.json"))
	if err != nil {
		return
	}
	var user []quicklink
	if json.Unmarshal(b, &user) != nil {
		return
	}
	for _, u := range user {
		replaced := false
		for i := range quicklinks {
			if strings.EqualFold(quicklinks[i].Keyword, u.Keyword) {
				quicklinks[i], replaced = u, true
			}
		}
		if !replaced {
			quicklinks = append(quicklinks, u)
		}
	}
}

func quicklinkFor(kw string) *quicklink {
	for i := range quicklinks {
		if strings.EqualFold(quicklinks[i].Keyword, kw) {
			return &quicklinks[i]
		}
	}
	return nil
}

func (ql *quicklink) open(q string) {
	shellExecute(strings.ReplaceAll(ql.URL, "{q}", url.QueryEscape(q)), "")
}

func defaultEngine() *quicklink {
	if ql := quicklinkFor(cfg.SearchEngine); ql != nil {
		return ql
	}
	if len(quicklinks) > 0 {
		return &quicklinks[0]
	}
	return &quicklink{"g", "Google", "https://www.google.com/search?q={q}"}
}

// ================= window switcher =================

var (
	pEnumWindows      = user32.NewProc("EnumWindows")
	pIsWindowVisible  = user32.NewProc("IsWindowVisible")
	pGetWindowTextW   = user32.NewProc("GetWindowTextW")
	pGetWindow        = user32.NewProc("GetWindow")
	pGetWindowLongW   = user32.NewProc("GetWindowLongW")
	pIsIconic         = user32.NewProc("IsIconic")
	pDwmGetWindowAttr = dwmapi.NewProc("DwmGetWindowAttribute")
	pOpenProcess      = kernel32.NewProc("OpenProcess")
	pCloseHandle      = kernel32.NewProc("CloseHandle")
	pQueryImageName   = kernel32.NewProc("QueryFullProcessImageNameW")

	enumOut *[]winInfo
	enumCB  = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if sys(pIsWindowVisible, hwnd) == 0 || hwnd == mainWnd || sys(pGetWindow, hwnd, 4) != 0 {
			return 1
		}
		if int32(sys(pGetWindowLongW, hwnd, u(-20)))&0x80 != 0 { // WS_EX_TOOLWINDOW
			return 1
		}
		var cloaked uint32
		sys(pDwmGetWindowAttr, hwnd, 14, ptr(unsafe.Pointer(&cloaked)), 4)
		if cloaked != 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n := sys(pGetWindowTextW, hwnd, ptr(unsafe.Pointer(&buf[0])), 256)
		if n == 0 {
			return 1
		}
		t := syscall.UTF16ToString(buf[:n])
		if t == "Program Manager" {
			return 1
		}
		*enumOut = append(*enumOut, winInfo{hwnd, t})
		return 1
	})
)

type winInfo struct {
	hwnd  uintptr
	title string
}

func windowExe(hwnd uintptr) string {
	var pid uint32
	sys(pGetWindowThreadProcess, hwnd, ptr(unsafe.Pointer(&pid)))
	h := sys(pOpenProcess, 0x1000, 0, u(int(pid)))
	if h == 0 {
		return ""
	}
	defer sys(pCloseHandle, h)
	buf := make([]uint16, 520)
	n := uint32(len(buf))
	if sys(pQueryImageName, h, 0, ptr(unsafe.Pointer(&buf[0])), ptr(unsafe.Pointer(&n))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func windowItems(filter string) []Item {
	var list []winInfo
	enumOut = &list
	sys(pEnumWindows, enumCB, 0)
	var out []Item
	for _, w := range list {
		sc := 1
		if filter != "" {
			if sc = fuzzy(filter, w.title); sc < 0 {
				continue
			}
		}
		h := w.hwnd
		exe := windowExe(h)
		app := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
		out = append(out, Item{Title: w.title, Sub: app, Tag: "Window", Icon: exe, Score: sc, Run: func() {
			if sys(pIsIconic, h) != 0 {
				sys(pShowWindow, h, 9)
			}
			forceForeground(h)
		}})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > maxRows {
		out = out[:maxRows]
	}
	if len(out) == 0 {
		out = append(out, Item{Title: "No matching windows", Tag: "Window"})
	}
	return out
}

// ================= clipboard history (memory only) =================

var (
	clipMu   sync.Mutex
	clipHist []string

	pEmptyClipboard   = user32.NewProc("EmptyClipboard")
	pSetClipboardData = user32.NewProc("SetClipboardData")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
)

func onClipboard() {
	if !cfg.Clipboard {
		return
	}
	var t string
	for i := 0; i < 4 && t == ""; i++ {
		if t = readClipboard(); t == "" {
			time.Sleep(12 * time.Millisecond)
		}
	}
	t = strings.TrimSpace(t)
	if t == "" || len(t) > 20000 {
		return
	}
	clipMu.Lock()
	defer clipMu.Unlock()
	for i, h := range clipHist {
		if h == t {
			clipHist = append(clipHist[:i], clipHist[i+1:]...)
			break
		}
	}
	clipHist = append([]string{t}, clipHist...)
	if len(clipHist) > 50 {
		clipHist = clipHist[:50]
	}
}

func setClipboard(s string) {
	u16, _ := syscall.UTF16FromString(s)
	if sys(pOpenClipboard, 0) == 0 {
		return
	}
	defer sys(pCloseClipboard)
	sys(pEmptyClipboard)
	h := sys(pGlobalAlloc, 2, u(len(u16)*2))
	if h == 0 {
		return
	}
	p := sys(pGlobalLock, h)
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u16)), u16)
	sys(pGlobalUnlock, h)
	sys(pSetClipboardData, cfUnicodeText, h)
}

func clipItems(filter string) []Item {
	if !cfg.Clipboard {
		return []Item{{Title: "Clipboard history is off", Sub: "Press Enter to turn it on in settings", Tag: "Clip", Run: func() { openSettings(3) }}}
	}
	clipMu.Lock()
	defer clipMu.Unlock()
	var out []Item
	for _, h := range clipHist {
		if filter != "" && !strings.Contains(strings.ToLower(h), strings.ToLower(filter)) {
			continue
		}
		h := h
		line := strings.Join(strings.Fields(h), " ")
		out = append(out, Item{Title: line, Sub: itoa(len(h)) + " characters · Enter copies it back", Tag: "Clip", Run: func() { setClipboard(h) }})
		if len(out) >= maxRows {
			break
		}
	}
	if len(out) == 0 {
		out = append(out, Item{Title: "Clipboard history is empty", Sub: "Copy some text and it will show up here", Tag: "Clip"})
	}
	return out
}

// ================= unit conversion =================

type unitDef struct {
	names []string
	f     float64 // to base unit
}

var unitDims = map[string][]unitDef{
	"length": {{[]string{"mm", "millimeter", "millimeters"}, 0.001}, {[]string{"cm", "centimeter", "centimeters"}, 0.01},
		{[]string{"m", "meter", "meters", "metre", "metres"}, 1}, {[]string{"km", "kilometer", "kilometers", "kilometre", "kilometres"}, 1000},
		{[]string{"in", "inch", "inches"}, 0.0254}, {[]string{"ft", "foot", "feet"}, 0.3048}, {[]string{"yd", "yard", "yards"}, 0.9144},
		{[]string{"mi", "mile", "miles"}, 1609.344}},
	"mass": {{[]string{"mg"}, 1e-6}, {[]string{"g", "gram", "grams"}, 0.001}, {[]string{"kg", "kilogram", "kilograms"}, 1},
		{[]string{"t", "tonne", "tonnes"}, 1000}, {[]string{"oz", "ounce", "ounces"}, 0.028349523}, {[]string{"lb", "lbs", "pound", "pounds"}, 0.45359237},
		{[]string{"st", "stone"}, 6.35029318}},
	"volume": {{[]string{"ml", "milliliter", "milliliters"}, 0.001}, {[]string{"l", "liter", "liters", "litre", "litres"}, 1},
		{[]string{"gal", "gallon", "gallons"}, 3.785411784}, {[]string{"qt", "quart", "quarts"}, 0.946352946}, {[]string{"pt", "pint", "pints"}, 0.473176473},
		{[]string{"cup", "cups"}, 0.2365882365}, {[]string{"floz"}, 0.0295735296}, {[]string{"tbsp"}, 0.0147867648}, {[]string{"tsp"}, 0.00492892159}},
	"data": {{[]string{"b", "byte", "bytes"}, 1}, {[]string{"kb"}, 1e3}, {[]string{"mb"}, 1e6}, {[]string{"gb"}, 1e9}, {[]string{"tb"}, 1e12},
		{[]string{"kib"}, 1024}, {[]string{"mib"}, 1 << 20}, {[]string{"gib"}, 1 << 30}, {[]string{"tib"}, 1 << 40}},
	"time": {{[]string{"ms"}, 0.001}, {[]string{"s", "sec", "second", "seconds"}, 1}, {[]string{"min", "minute", "minutes"}, 60},
		{[]string{"h", "hr", "hour", "hours"}, 3600}, {[]string{"d", "day", "days"}, 86400}, {[]string{"wk", "week", "weeks"}, 604800}},
	"speed": {{[]string{"m/s"}, 1}, {[]string{"km/h", "kph", "kmh"}, 1.0 / 3.6}, {[]string{"mph"}, 0.44704}, {[]string{"kn", "knot", "knots"}, 0.514444}},
	"area": {{[]string{"m2"}, 1}, {[]string{"km2"}, 1e6}, {[]string{"ha", "hectare", "hectares"}, 1e4}, {[]string{"acre", "acres"}, 4046.8564224},
		{[]string{"ft2"}, 0.09290304}},
}

var unitRe = regexp.MustCompile(`(?i)^\s*(-?[\d.,]+)\s*([a-z°/0-9]+)\s+(?:to|in|as|into|->)\s+([a-z°/0-9]+)\s*$`)

func findUnit(name string) (dim string, u unitDef, ok bool) {
	n := strings.ToLower(name)
	for d, defs := range unitDims {
		for _, def := range defs {
			for _, nm := range def.names {
				if nm == n {
					return d, def, true
				}
			}
		}
	}
	return "", unitDef{}, false
}

func tempUnit(n string) string {
	switch strings.ToLower(strings.TrimPrefix(n, "°")) {
	case "c", "celsius":
		return "c"
	case "f", "fahrenheit":
		return "f"
	case "k", "kelvin":
		return "k"
	}
	return ""
}

func convertUnits(q string) (string, string, bool) {
	m := unitRe.FindStringSubmatch(q)
	if m == nil {
		return "", "", false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil {
		return "", "", false
	}
	if a, b := tempUnit(m[2]), tempUnit(m[3]); a != "" && b != "" {
		c := v
		switch a {
		case "f":
			c = (v - 32) * 5 / 9
		case "k":
			c = v - 273.15
		}
		r := c
		switch b {
		case "f":
			r = c*9/5 + 32
		case "k":
			r = c + 273.15
		}
		return fmtUnit(r), m[1] + " " + m[2] + " → " + strings.ToUpper(b), true
	}
	d1, u1, ok1 := findUnit(m[2])
	d2, u2, ok2 := findUnit(m[3])
	if !ok1 || !ok2 || d1 != d2 {
		return "", "", false
	}
	return fmtUnit(v * u1.f / u2.f), m[1] + " " + m[2] + " → " + m[3], true
}

func fmtUnit(v float64) string {
	s := strconv.FormatFloat(v, 'f', 6, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		s = "0"
	}
	return s
}
