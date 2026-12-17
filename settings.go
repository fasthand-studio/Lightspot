package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Settings are persisted to %APPDATA%\Lightspot\settings.json. Missing keys keep
// their defaults, so new versions can add options without breaking old files.
type Settings struct {
	Done         bool     `json:"done"` // first-run setup completed
	HotMods      uint32   `json:"hotMods"`
	HotVK        uint32   `json:"hotVK"`
	WinKey       string   `json:"winKey"`   // tap (lone Win tap is the shortcut) | off
	Theme        string   `json:"theme"`    // system | dark | light
	Accent       string   `json:"accent"`   // neutral | blue | purple | pink | green | orange
	Material     string   `json:"material"` // mica | solid
	Position     string   `json:"position"` // top | center
	MaxResults   int      `json:"maxResults"`
	HideOnBlur   bool     `json:"hideOnBlur"`
	Animations   bool     `json:"animations"`
	FileSearch   bool     `json:"fileSearch"`
	Clipboard    bool     `json:"clipboard"` // in-memory history only, never written to disk
	Autostart    bool     `json:"autostart"`
	SearchEngine string   `json:"searchEngine"` // quicklink keyword used for the web fallback
	FileRoots    []string `json:"fileRoots"`    // extra folders to index, besides Desktop/Documents/...
}

func defaultSettings() Settings {
	return Settings{HotMods: modAlt, HotVK: vkSpace, WinKey: "off", Theme: "system", Accent: "neutral",
		Material: "mica", Position: "top", MaxResults: 8, HideOnBlur: true, Animations: true,
		FileSearch: true, SearchEngine: "g"}
}

var cfg = defaultSettings()

func settingsPath() string { return filepath.Join(dataDir(), "settings.json") }

func loadSettings() {
	if b, err := os.ReadFile(settingsPath()); err == nil {
		json.Unmarshal(b, &cfg)
	}
	cfg.MaxResults = min(max(cfg.MaxResults, 4), 8)
	maxRows = cfg.MaxResults
	if cfg.WinKey != "tap" {
		cfg.WinKey = "off" // the Win key is opt-in: the user records it on the shortcut page
	}
	if cfg.HotVK == 0 {
		cfg.HotMods, cfg.HotVK = modAlt, vkSpace
	}
}

func saveSettings() {
	b, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(settingsPath(), b, 0o644)
}

// ---- accent colours ----

var accents = []struct {
	key, label string
	rgb        [3]int
}{
	{"neutral", "Neutral", [3]int{99, 102, 241}},
	{"blue", "Blue", [3]int{0, 120, 212}},
	{"purple", "Purple", [3]int{139, 92, 246}},
	{"pink", "Pink", [3]int{236, 72, 153}},
	{"green", "Green", [3]int{16, 185, 129}},
	{"orange", "Orange", [3]int{245, 158, 11}},
}

// accentRGB returns the colour for the active accent; ok is false for "neutral".
func accentRGB() (c [3]int, ok bool) {
	for _, a := range accents {
		if a.key == cfg.Accent {
			return a.rgb, a.key != "neutral"
		}
	}
	return accents[0].rgb, false
}

// ---- hotkey helpers ----

var pUnregisterHotKey = user32.NewProc("UnregisterHotKey")

const (
	modCtrl  = 0x2
	modShift = 0x4
	modWin   = 0x8
)

func vkName(vk uint32) string {
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		return string(rune(vk))
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("F%d", vk-0x6F)
	}
	names := map[uint32]string{0x20: "Space", 0x0D: "Enter", 0x09: "Tab", 0x1B: "Esc", 0x25: "Left", 0x26: "Up",
		0x27: "Right", 0x28: "Down", 0xC0: "`", 0xBD: "-", 0xBB: "=", 0xBC: ",", 0xBE: ".", 0xBF: "/", 0xDC: "\\",
		0xDB: "[", 0xDD: "]", 0xBA: ";", 0xDE: "'", 0x2D: "Insert", 0x2E: "Delete", 0x24: "Home", 0x23: "End"}
	if n, ok := names[vk]; ok {
		return n
	}
	return fmt.Sprintf("Key %#x", vk)
}

func hotkeyParts(mods, vk uint32) []string {
	var p []string
	if mods&modCtrl != 0 {
		p = append(p, "Ctrl")
	}
	if mods&modAlt != 0 {
		p = append(p, "Alt")
	}
	if mods&modShift != 0 {
		p = append(p, "Shift")
	}
	if mods&modWin != 0 {
		p = append(p, "Win")
	}
	return append(p, vkName(vk))
}

func hotkeyString() string { return strings.Join(hotkeyParts(cfg.HotMods, cfg.HotVK), " + ") }

func applyHotkey() bool {
	sys(pUnregisterHotKey, mainWnd, 1)
	if cfg.WinKey == "tap" {
		return true // the shortcut is the Win key itself (handled by the keyboard hook)
	}
	return sys(pRegisterHotKey, mainWnd, 1, u(int(cfg.HotMods))|modNoRepeat, u(int(cfg.HotVK))) != 0
}

// testHotkey checks whether a combination can be registered (i.e. is free).
func testHotkey(mods, vk uint32) bool {
	if sys(pRegisterHotKey, mainWnd, 2, u(int(mods))|modNoRepeat, u(int(vk))) == 0 {
		return false
	}
	sys(pUnregisterHotKey, mainWnd, 2)
	return true
}

// ---- applying settings live ----

func applyMaterial() {
	opaque = !micaSupported()
	if mainWnd == 0 {
		return
	}
	if micaSupported() {
		enableBackdrop(mainWnd)
		return
	}
	bt := uint32(1) // DWMSBT_NONE
	sys(pDwmSetWindowAttribute, mainWnd, 38, ptr(unsafePtr(&bt)), 4)
	margins := [4]int32{}
	sys(pDwmExtendFrame, mainWnd, ptr(unsafePtr(&margins)))
}

func applyAppearance() {
	useBlur = cfg.Material != "solid"
	maxRows = min(max(cfg.MaxResults, 4), 8)
	applyTheme()
	applyMaterial()
	contentDirty = true
}
