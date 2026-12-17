package main

import (
	"os/exec"
	"strings"
	"unicode"
)

// Settings window: sidebar (search + sections) and a content pane of grouped rows.
// Drawn through the same display list as the wizard (stexts / pills / hits).

const (
	settingsW, settingsH = 820, 540
	sbW                  = 216
	cL, cR               = sbW + 28, settingsW - 28
	rowPx                = 56
)

type section struct {
	name, glyph, sub, kw string
	col                  [3]int
}

var sections = []section{
	{"Shortcut", "", "The keys that open Lightspot.", "shortcut hotkey keyboard record win key", [3]int{104, 112, 130}},
	{"General", "", "Startup, focus and results.", "general startup login hide focus results animations", [3]int{0, 120, 212}},
	{"Appearance", "", "Theme, colour and window material.", "appearance theme dark light accent color colour mica blur position", [3]int{138, 92, 246}},
	{"Search", "", "What Lightspot looks through.", "search files folders clipboard history web engine google", [3]int{22, 163, 98}},
	{"About", "", "Version, install location and maintenance.", "about version install uninstall reset folder", [3]int{226, 130, 20}},
}

var (
	setSec int
	setQ   []rune
)

func winWidth() int {
	if setupMode && settingsMode {
		return settingsW
	}
	return winW
}

func panelH() int {
	if setupMode && settingsMode {
		return settingsH
	}
	return setupH
}

func visibleSections() []int {
	q := strings.ToLower(strings.TrimSpace(string(setQ)))
	var out []int
	for i, s := range sections {
		if q == "" || strings.Contains(strings.ToLower(s.name+" "+s.kw), q) {
			out = append(out, i)
		}
	}
	return out
}

func selectSection(i int) {
	stopRec()
	setSec = i
	setupMsg, setupBad = "", false
	contentDirty = true
}

func settingsChar(r rune) {
	switch {
	case r == 8:
		if len(setQ) > 0 {
			setQ = setQ[:len(setQ)-1]
		}
	case r == 21 || r == 23:
		setQ = nil
	case r >= 32 && unicode.IsPrint(r) && len(setQ) < 30:
		setQ = append(setQ, r)
	default:
		return
	}
	contentDirty = true
}

func settingsKey(vk uintptr) {
	if setupRec && captureKey(vk) {
		return
	}
	vis := visibleSections()
	pos := -1
	for k, i := range vis {
		if i == setSec {
			pos = k
		}
	}
	switch vk {
	case 0x1B:
		if setupRec {
			stopRec()
		} else if len(setQ) > 0 {
			setQ = nil
		} else {
			finishSetup()
			return
		}
	case 0x0D:
		if len(setQ) > 0 && len(vis) > 0 {
			selectSection(vis[0])
			setQ = nil
		} else if !setupRec {
			finishSetup()
			return
		}
	case 0x26, 0x28, 0x09:
		if len(vis) == 0 {
			return
		}
		d := 1
		if vk == 0x26 {
			d = -1
		}
		selectSection(vis[((pos+d)%len(vis)+len(vis))%len(vis)])
	default:
		return
	}
	contentDirty = true
}

// ---- drawing helpers (unscaled px) ----

func grp(top, n int) {
	addPill(cL, top, cR, top+n*rowPx, 8, whiteRGB, layerA)
	addRing(cL, top, cR, top+n*rowPx, 8, 1, neutralRGB(), strokeA)
	for i := 1; i < n; i++ {
		addPill(cL+14, top+i*rowPx, cR-14, top+i*rowPx+1, 0, neutralRGB(), strokeA)
	}
}

func rowText(y int, title, desc string, rightW int) {
	if desc == "" {
		addText(title, cL+16, y, cR-rightW-24, y+rowPx, fLabel, cText, 0)
		return
	}
	addText(title, cL+16, y+8, cR-rightW-24, y+29, fLabel, cText, dtEndEllipsis)
	addText(desc, cL+16, y+29, cR-rightW-24, y+49, fSub, cDim, dtEndEllipsis)
}

func sw(y int, on *bool, extra func()) {
	l, t := cR-16-40, y+18
	if *on {
		addPill(l, t, l+40, t+20, 10, primaryRGB(), 1)
		kc := onAccentRGB
		if _, custom := accentRGB(); custom {
			kc = [3]int{255, 255, 255}
		}
		addPill(l+23, t+4, l+35, t+16, 6, kc, 1)
	} else {
		addRing(l, t, l+40, t+20, 10, 1, neutralRGB(), strokeStrongA+0.2)
		addPill(l+5, t+4, l+17, t+16, 6, neutralRGB(), 0.6)
	}
	addHit(cL, y, cR, y+rowPx, func() {
		*on = !*on
		if extra != nil {
			extra()
		}
	})
}

// button draws a right-aligned push button in a row and returns its left edge.
func button(y int, label string, rightPad int, fn func()) int {
	w := mw(label, fBtn) + 28
	l := cR - rightPad - w
	t := y + 13
	addPill(l, t, l+w, t+30, 4, whiteRGB, faceA)
	addRing(l, t, l+w, t+30, 4, 1, neutralRGB(), strokeA)
	addText(label, l, t, l+w, t+30, fBtn, cText, dtCenter)
	addHit(l, t, l+w, t+30, fn)
	return l
}

// capsRight draws key caps right-aligned ending at x.
func capsRight(x, cy int, parts []string) {
	ws := make([]int, len(parts))
	total := 0
	for i, p := range parts {
		ws[i] = max(mw(p, fLabel)+18, 28)
		total += ws[i] + 6
	}
	l := x - total + 6
	for i, p := range parts {
		addPill(l, cy-14, l+ws[i], cy+14, 4, whiteRGB, faceA)
		addRing(l, cy-14, l+ws[i], cy+14, 4, 1, neutralRGB(), strokeStrongA)
		addText(p, l, cy-14, l+ws[i], cy+14, fLabel, cText, dtCenter)
		l += ws[i] + 6
	}
}

func layoutSettings() {
	stexts, pills, hits = stexts[:0], pills[:0], hits[:0]

	// ---- sidebar ----
	addPill(0, 0, sbW, settingsH, 0, neutralRGB(), 0.04)
	addPill(sbW-1, 0, sbW, settingsH, 0, neutralRGB(), strokeA)
	addPill(12, 14, sbW-12, 44, 6, whiteRGB, faceA)
	addRing(12, 14, sbW-12, 44, 6, 1, neutralRGB(), strokeA)
	addText("", 20, 14, 40, 44, fIcon, cFaint, dtCenter)
	if len(setQ) == 0 {
		addText("Search settings…", 46, 14, sbW-20, 44, fBody, cFaint, 0)
	} else {
		addText(string(setQ), 46, 14, sbW-20, 44, fBody, cText, dtEndEllipsis)
	}
	vis := visibleSections()
	for k, i := range vis {
		i := i
		s := sections[i]
		y := 58 + k*36
		f := fBody
		if i == setSec {
			addPill(8, y, sbW-8, y+32, 6, neutralRGB(), 0.10)
			f = fLabel
		}
		addPill(18, y+4, 42, y+28, 6, s.col, 1)
		addText(s.glyph, 18, y+4, 42, y+28, fIcon, white, dtCenter)
		addText(s.name, 54, y, sbW-12, y+32, f, cText, 0)
		addHit(8, y, sbW-8, y+32, func() { selectSection(i) })
	}
	if len(vis) == 0 {
		addText("No matching settings", 18, 64, sbW-12, 92, fBody, cFaint, 0)
	}

	closeBtn(settingsW, finishSetup)

	// ---- header ----
	s := sections[setSec]
	cx := (cL + cR) / 2
	addPill(cx-24, 24, cx+24, 72, 12, s.col, 1)
	addText(s.glyph, cx-24, 24, cx+24, 72, fIconL, white, dtCenter)
	addText(s.name, cL, 78, cR, 102, fTitle, cText, dtCenter)
	addText(s.sub, cL, 102, cR, 124, fSub, cDim, dtCenter)

	top := 140
	switch setSec {
	case 0:
		grp(top, 2)
		desc := "Click Record, then press your keys (tap Win to use it)"
		col := cDim
		if setupRec {
			desc = "Listening… press your shortcut (Esc cancels)"
		} else if setupMsg != "" {
			desc = setupMsg
			if setupBad {
				col = rgb(255, 106, 92)
			}
		}
		_ = col
		rowText(top, "Open Lightspot", desc, 250)
		lbl := "Record"
		if setupRec {
			lbl = "Stop"
		}
		l := button(top, lbl, 16, func() {
			setupMsg, setupBad = "", false
			if setupRec {
				stopRec()
			} else {
				setupRec = true
				sys(pUnregisterHotKey, mainWnd, 1) // free the current combo so it can be recorded again
				setWinMode("tap")
			}
		})
		if setupRec {
			addPill(l-18, top+24, l-10, top+32, 4, [3]int{255, 80, 80}, 1)
		} else {
			capsRight(l-12, top+28, shortcutParts())
		}
		rowText(top+rowPx, "Reset to default", "Alt + Space", 120)
		button(top+rowPx, "Reset", 16, func() {
			cfg.HotMods, cfg.HotVK, cfg.WinKey = modAlt, vkSpace, "off"
			stopRec()
			applyHotkey()
			setupMsg, setupBad = "Back to Alt + Space.", false
		})
	case 1:
		grp(top, 4)
		rowText(top, "Hide when focus is lost", "Close Lightspot when you click elsewhere", 80)
		sw(top, &cfg.HideOnBlur, nil)
		rowText(top+rowPx, "Start at login", "Start with Windows (asks for permission once)", 80)
		sw(top+rowPx, &cfg.Autostart, nil)
		rowText(top+2*rowPx, "Animations", "Smooth caret, selection and resize", 80)
		sw(top+2*rowPx, &cfg.Animations, nil)
		rowText(top+3*rowPx, "Results shown", "How many rows to list", 260)
		names, fns, sel := []string{}, []func(){}, 0
		for k, n := range []int{4, 5, 6, 7, 8} {
			n := n
			names, fns = append(names, itoa(n)), append(fns, func() { cfg.MaxResults = n; applyAppearance() })
			if cfg.MaxResults == n {
				sel = k
			}
		}
		seg(cR-16, top+3*rowPx+28, names, sel, fns)
	case 2:
		grp(top, 4)
		rowText(top, "Theme", "Follow Windows or pick one", 260)
		names, fns, sel := []string{}, []func(){}, 0
		for k, o := range themeOpts {
			o := o
			names, fns = append(names, title(o)), append(fns, func() { cfg.Theme = o; applyAppearance() })
			if cfg.Theme == o {
				sel = k
			}
		}
		seg(cR-16, top+28, names, sel, fns)
		rowText(top+rowPx, "Accent colour", "Selection and focus colour", 220)
		x := cR - 16 - len(accents)*32 + 8
		cy := top + rowPx + 28
		for _, a := range accents {
			a := a
			if cfg.Accent == a.key {
				addRing(x-3, cy-14, x+27, cy+16, 15, 2, neutralRGB(), 0.8)
			}
			addPill(x, cy-11, x+24, cy+13, 12, a.rgb, 1)
			addHit(x-4, cy-16, x+28, cy+18, func() { cfg.Accent = a.key; applyAppearance() })
			x += 32
		}
		rowText(top+2*rowPx, "Material", "Translucent Mica (acrylic on light) or solid", 220)
		names, fns = []string{"Mica", "Solid"}, []func(){}
		for _, o := range materialOpts {
			o := o
			fns = append(fns, func() { cfg.Material = o; applyAppearance() })
		}
		seg(cR-16, top+2*rowPx+28, names, fns2sel(idx(materialOpts, cfg.Material)), fns)
		rowText(top+3*rowPx, "Position", "Where the window opens", 220)
		names, fns = []string{"Upper third", "Centered"}, []func(){}
		for _, o := range positionOpts {
			o := o
			fns = append(fns, func() { cfg.Position = o })
		}
		seg(cR-16, top+3*rowPx+28, names, fns2sel(idx(positionOpts, cfg.Position)), fns)
	case 3:
		grp(top, 3)
		rowText(top, "Search files and folders", "Desktop, Documents, Downloads, Pictures, Music, Videos", 80)
		sw(top, &cfg.FileSearch, func() {
			if cfg.FileSearch {
				go buildFileIndex()
			}
		})
		rowText(top+rowPx, "Clipboard history", "Kept in memory only, never saved. Type \"clip\" to browse", 80)
		sw(top+rowPx, &cfg.Clipboard, nil)
		rowText(top+2*rowPx, "Web search engine", "Used when nothing else matches", 260)
		var names []string
		var fns []func()
		sel := 0
		for _, k := range []string{"g", "ddg"} {
			if ql := quicklinkFor(k); ql != nil {
				k := k
				if cfg.SearchEngine == k {
					sel = len(names)
				}
				names, fns = append(names, ql.Name), append(fns, func() { cfg.SearchEngine = k })
			}
		}
		if len(names) > 0 {
			seg(cR-16, top+2*rowPx+28, names, sel, fns)
		}
	case 4:
		grp(top, 5)
		rowText(top, "Version", "", 160)
		addText(appVersion, cL+200, top, cR-16, top+rowPx, fBody, cDim, dtRight)
		loc := "Not installed (portable)"
		if isInstalled() {
			loc = installDir()
		}
		rowText(top+rowPx, "Install location", "", 360)
		addText(loc, cL+190, top+rowPx, cR-16, top+2*rowPx, fBody, cDim, dtRight|dtEndEllipsis)
		rowText(top+2*rowPx, "Settings folder", "Settings, usage and learned choices", 120)
		button(top+2*rowPx, "Open", 16, func() {
			exec.Command("explorer.exe", dataDir()).Start()
		})
		rowText(top+3*rowPx, "Reset all settings", "Back to the defaults", 120)
		button(top+3*rowPx, "Reset", 16, func() {
			done := cfg.Done
			cfg = defaultSettings()
			cfg.Done = done
			stopRec()
			applyAppearance()
			applyHotkey()
			setupMsg = "Settings reset."
		})
		rowText(top+4*rowPx, "Uninstall Lightspot", "Removes the app from this PC", 140)
		if isInstalled() {
			button(top+4*rowPx, "Uninstall…", 16, func() { hide(); saveSettings(); go uninstall() })
		} else {
			addText("Not installed", cL+200, top+4*rowPx, cR-16, top+5*rowPx, fBody, cFaint, dtRight)
		}
	}

	// ---- footer ----
	addText("Changes apply instantly  ·  Esc closes", cL, settingsH-48, cR-110, settingsH-16, fSub, cFaint, 0)
	addPill(cR-90, settingsH-48, cR, settingsH-16, 4, primaryRGB(), 1)
	addText("Done", cR-90, settingsH-48, cR, settingsH-16, fBtn, onAccentCol(), dtCenter)
	addHit(cR-90, settingsH-48, cR, settingsH-16, finishSetup)
}

func fns2sel(i int) int { return i }
