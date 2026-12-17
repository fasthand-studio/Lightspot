package main

import "strings"

// First-run setup wizard (also reachable any time as "Lightspot Settings" or from the tray).
// Layout is a display list in unscaled px; render.go draws it (text supersampled, shapes
// composited with real alpha) and click/keyboard handlers below act on it.

const (
	setupH    = 480
	pageCount = 5
)

type txt struct {
	s          string
	l, t, r, b int
	font, col  uintptr
	fl         uintptr
}
type pill struct {
	l, t, r, b, rad int
	c               [3]int
	a               float64
	ring            int
}
type hit struct {
	l, t, r, b int
	fn         func()
}

var (
	setupMode    bool
	setupPage    int
	setupFocus   int
	settingsMode bool // true: the Settings page (tabs + Done), false: first-run wizard
	setupRec     bool // the shortcut page is listening for a key combo
	setupMsg     string
	setupBad     bool
	stexts       []txt
	pills        []pill
	hits         []hit
	autostart0   bool
)

func addText(s string, l, t, r, b int, f, col uintptr, fl uintptr) {
	stexts = append(stexts, txt{s, l, t, r, b, f, col, fl | dtVCenter})
}
func addPill(l, t, r, b, rad int, c [3]int, a float64) {
	pills = append(pills, pill{l, t, r, b, rad, c, a, 0})
}
func addRing(l, t, r, b, rad, th int, c [3]int, a float64) {
	pills = append(pills, pill{l, t, r, b, rad, c, a, th})
}
func addHit(l, t, r, b int, fn func()) { hits = append(hits, hit{l, t, r, b, fn}) }
func neutralRGB() [3]int {
	if isDark {
		return [3]int{255, 255, 255}
	}
	return [3]int{0, 0, 0}
}
func mw(s string, f uintptr) int {
	return int(float64(textWidth(blackL.dc, s, f))/scale + .5)
}

const (
	sL, sR = 52, 628 // content edges (unscaled px, window is 680 wide)
)

var white = rgb(255, 255, 255)

var whiteRGB = [3]int{255, 255, 255}

// card: translucent "layer" with a hairline stroke, 6px radius (Argus onboarding rows).
func card(l, t, r, b int, focused bool) {
	addPill(l, t, r, b, 6, whiteRGB, layerA)
	if focused {
		addRing(l, t, r, b, 6, 2, primaryRGB(), 1)
	} else {
		addRing(l, t, r, b, 6, 1, neutralRGB(), strokeA)
	}
}

// seg draws a right-aligned segmented control (Argus "segments"): a face with a hairline,
// the selected segment raised with an accent underline. Returns nothing; adds hit targets.
func seg(right, cy int, labels []string, sel int, fns []func()) {
	h := 28
	ws := make([]int, len(labels))
	total := 4
	for i, l := range labels {
		ws[i] = mw(l, fBtn) + 22
		total += ws[i]
	}
	x := right - total
	t := cy - h/2
	addPill(x, t, right, t+h, 6, whiteRGB, faceA)
	addRing(x, t, right, t+h, 6, 1, neutralRGB(), strokeA)
	cx := x + 2
	for i, l := range labels {
		if i == sel {
			addPill(cx, t+2, cx+ws[i], t+h-2, 4, whiteRGB, checkedA)
			addPill(cx+6, t+h-4, cx+ws[i]-6, t+h-2, 1, primaryRGB(), 1)
			addText(l, cx, t, cx+ws[i], t+h, fBtn, cText, dtCenter)
		} else {
			addText(l, cx, t, cx+ws[i], t+h, fBody, cDim, dtCenter)
		}
		addHit(cx, t, cx+ws[i], t+h, fns[i])
		cx += ws[i]
	}
}

func keycaps(parts []string, cy int, small bool) {
	h, f, gap := 52, fHead, 26
	if small {
		h, f, gap = 32, fLabel, 20
	}
	total := 0
	ws := make([]int, len(parts))
	for i, p := range parts {
		ws[i] = max(mw(p, f)+int(float64(h)*0.6), h)
		total += ws[i]
	}
	total += gap * (len(parts) - 1)
	x := 340 - total/2
	if small {
		x = sL + 12
	}
	for i, p := range parts {
		addPill(x, cy, x+ws[i], cy+h, 4, whiteRGB, faceA)
		addRing(x, cy, x+ws[i], cy+h, 4, 1, neutralRGB(), strokeStrongA)
		addPill(x+3, cy+h-1, x+ws[i]-3, cy+h, 0, neutralRGB(), strokeStrongA)
		addText(p, x, cy, x+ws[i], cy+h, f, cText, dtCenter)
		x += ws[i]
		if i < len(parts)-1 {
			addText("+", x, cy, x+gap, cy+h, fBody, cDim, dtCenter)
			x += gap
		}
	}
}

// toggleRow: a card with label + detail on the left and a 40x20 Fluent switch on the right.
func toggleRow(y int, title, desc string, on *bool, extra func(), focused bool) {
	card(sL, y, sR, y+44, focused)
	addText(title, sL+14, y+3, sR-70, y+24, fLabel, cText, 0)
	addText(desc, sL+14, y+22, sR-70, y+40, fSub, cDim, 0)
	l, t := sR-14-40, y+12
	if *on {
		c := primaryRGB()
		addPill(l, t, l+40, t+20, 10, c, 1)
		kc := [3]int{onAccentRGB[0], onAccentRGB[1], onAccentRGB[2]}
		if _, custom := accentRGB(); custom {
			kc = whiteRGB
		}
		addPill(l+23, t+4, l+35, t+16, 6, kc, 1)
	} else {
		addRing(l, t, l+40, t+20, 10, 1, neutralRGB(), strokeStrongA+0.2)
		addPill(l+5, t+4, l+17, t+16, 6, neutralRGB(), 0.6)
	}
	addHit(sL, y, sR, y+44, func() {
		*on = !*on
		if extra != nil {
			extra()
		}
	})
}

// bullet: Argus-style accent dot + text line.
func bullet(y int, s string) {
	addPill(sL+6, y+13, sL+11, y+18, 3, primaryRGB(), 1)
	addText(s, sL+26, y, sR, y+31, fBody, cText, 0)
}

var (
	themeOpts    = []string{"system", "dark", "light"}
	materialOpts = []string{"mica", "solid"}
	positionOpts = []string{"top", "center"}
)

func idx(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return 0
}
func title(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// closeBtn draws a close (x) button in the top-right corner of a window w px wide.
func closeBtn(w int, fn func()) {
	addText("\uE711", w-44, 12, w-12, 44, fIcon, cDim, dtCenter)
	addHit(w-44, 12, w-12, 44, fn)
}

func layoutSetup() {
	if installMode {
		layoutInstall()
		return
	}
	if settingsMode {
		layoutSettings()
		return
	}
	stexts, pills, hits = stexts[:0], pills[:0], hits[:0]
	closeBtn(winW, finishSetup)
	layoutSetupBody()
	p := setupPage
	// footer: page dots (6x6, accent for current), hint, Back + accent primary button (32px, 4px radius)
	for i := 0; i < pageCount; i++ {
		if i == p {
			addPill(sL+i*16, 442, sL+i*16+14, 448, 3, primaryRGB(), 1)
		} else {
			addPill(sL+i*16+4, 442, sL+i*16+10, 448, 3, neutralRGB(), 0.3)
		}
	}
	nextL, nextLbl := sR-110, "Next"
	switch p {
	case 0:
		nextL, nextLbl = sR-130, "Get started"
	case pageCount - 1:
		nextL, nextLbl = sR-210, "Start using Lightspot"
	}
	if p > 0 {
		bl := nextL - 76
		addPill(bl, 430, bl+68, 462, 4, whiteRGB, faceA)
		addRing(bl, 430, bl+68, 462, 4, 1, neutralRGB(), strokeA)
		addText("Back", bl, 430, bl+68, 462, fBtn, cText, dtCenter)
		addHit(bl, 430, bl+68, 462, setupBack)
	}
	if p < pageCount-1 {
		addText("Enter next  ·  Backspace back  ·  Esc skip", sL+110, 430, nextL-90, 462, fSub, cFaint, 0)
	}
	addPill(nextL, 430, sR, 462, 4, primaryRGB(), 1)
	addText(nextLbl, nextL, 430, sR, 462, fBtn, onAccentCol(), dtCenter)
	addHit(nextL, 430, sR, 462, setupNext)
}

// shortcutParts is what the shortcut currently is, as key caps.
func shortcutParts() []string {
	if cfg.WinKey == "tap" {
		return []string{"Win"}
	}
	return hotkeyParts(cfg.HotMods, cfg.HotVK)
}

// stopRec ends recording and puts the Win-key hook back to what the settings say.
func stopRec() {
	setupRec = false
	setWinMode(cfg.WinKey)
	if settingsMode && mainWnd != 0 {
		applyHotkey() // the shortcut works again once recording ends
	}
}

func setTab(t int) {
	stopRec()
	setupPage = min(max(t, 1), 3)
	setupFocus, setupMsg, setupBad = 0, "", false
	contentDirty = true
}

func setupNext() {
	stopRec()
	if settingsMode {
		finishSetup()
		return
	}
	if setupPage >= pageCount-1 {
		finishSetup()
		return
	}
	setupPage++
	setupFocus, setupMsg, setupBad, setupRec = 0, "", false, false
	contentDirty = true
}

func setupBack() {
	stopRec()
	if settingsMode {
		return
	}
	if setupPage > 0 {
		setupPage--
		setupFocus, setupMsg, setupBad, setupRec = 0, "", false, false
		contentDirty = true
	}
}

// openSettings opens the Settings page on a tab (1 shortcut, 2 appearance, 3 behavior).
func openSettings(tab int) {
	settingsMode = true
	setSec, setQ = min(max(tab, 0), len(sections)-1), nil
	openPage(1)
}

func openSetup(page int) {
	settingsMode = false
	openPage(page)
}

func openPage(page int) {
	setupMode, setupPage, setupFocus, setupRec = true, page, 0, false
	setupMsg, setupBad = "", false
	autostart0 = cfg.Autostart
	sys(pUnregisterHotKey, mainWnd, 1) // so the current shortcut can be re-captured
	show()
}

func finishSetup() {
	settingsMode = false
	cfg.Done = true
	saveSettings()
	setupMode = false
	setWinMode(cfg.WinKey)
	if !applyHotkey() {
		// saved shortcut is taken: stay in setup on the shortcut page
		setupMode, setupPage, settingsMode, setSec = true, 1, true, 0
		setupMsg, setupBad = "That shortcut is in use by another app. Pick a different one.", true
		contentDirty = true
		return
	}
	if cfg.Autostart != autostart0 {
		arg := "-autostart-do off"
		if cfg.Autostart {
			arg = "-autostart-do on"
		}
		exe, _ := osExecutable()
		sys(pShellExecuteW, 0, wp("runas"), wp(exe), wp(arg), 0, 1)
	}
	if cfg.FileSearch && !filesReady() {
		go buildFileIndex()
	}
	hide()
}

func keyDown(vk int) bool { return int16(sys(pGetKeyState, u(vk))) < 0 }

func isModVK(vk uintptr) bool {
	return vk == 0x10 || vk == 0x11 || vk == 0x12 || vk == 0x5B || vk == 0x5C || (vk >= 0xA0 && vk <= 0xA5)
}

// captureKey handles keys while the shortcut recorder is listening; true = consumed.
func captureKey(vk uintptr) bool {
	var mods uint32
	if keyDown(0x11) {
		mods |= modCtrl
	}
	if keyDown(0x12) {
		mods |= modAlt
	}
	if keyDown(0x10) {
		mods |= modShift
	}
	if keyDown(0x5B) || keyDown(0x5C) {
		mods |= modWin
	}
	if vk == 0x1B {
		stopRec()
		contentDirty = true
		return true
	}
	if !isModVK(vk) && (mods != 0 || (vk >= 0x70 && vk <= 0x87)) {
		if testHotkey(mods, uint32(vk)) {
			cfg.HotMods, cfg.HotVK, cfg.WinKey = mods, uint32(vk), "off"
			setupMsg, setupBad = hotkeyString()+" will open Lightspot.", false
			stopRec()
			if settingsMode {
				applyHotkey()
			}
		} else {
			setupMsg, setupBad = hotkeyStringOf(mods, uint32(vk))+" is already used by Windows or another app. Try another.", true
			stopRec()
		}
		contentDirty = true
		return true
	}
	return false
}

func setupKey(vk uintptr) {
	if installMode {
		installKey(vk)
		return
	}
	if settingsMode {
		settingsKey(vk)
		return
	}
	if setupRec && captureKey(vk) {
		return
	}
	dirty := true
	switch vk {
	case 0x1B:
		finishSetup()
		return
	case 0x0D:
		setupNext()
		return
	case 0x09: // Tab: next section in Settings
		if settingsMode {
			setTab(setupPage%3 + 1)
		}
		return
	case 0x08:
		setupBack()
		return
	case 0x26, 0x28: // up / down
		d := 1
		if vk == 0x26 {
			d = -1
		}
		switch setupPage {
		case 2:
			setupFocus = (setupFocus + d + 4) % 4
		case 3:
			setupFocus = (setupFocus + d + 6) % 6
		}
	case 0x25, 0x27, 0x20: // left / right / space
		d := 1
		if vk == 0x25 {
			d = -1
		}
		switch setupPage {
		case 2:
			stepChoice(d)
		case 3:
			stepToggle(d, vk == 0x20)
		default:
			if settingsMode {
				if vk == 0x27 {
					setTab(setupPage + 1)
				} else if vk == 0x25 {
					setTab(setupPage - 1)
				}
				return
			}
			if vk == 0x27 {
				setupNext()
			} else if vk == 0x25 {
				setupBack()
			}
			return
		}
	default:
		dirty = false
	}
	if dirty {
		contentDirty = true
	}
}

func hotkeyStringOf(mods, vk uint32) string { return strings.Join(hotkeyParts(mods, vk), " + ") }

func cycle(list []string, cur string, d int) string {
	return list[(idx(list, cur)+d+len(list))%len(list)]
}

func stepChoice(d int) {
	switch setupFocus {
	case 0:
		cfg.Theme = cycle(themeOpts, cfg.Theme, d)
	case 1:
		keys := make([]string, len(accents))
		for i, a := range accents {
			keys[i] = a.key
		}
		cfg.Accent = cycle(keys, cfg.Accent, d)
	case 2:
		cfg.Material = cycle(materialOpts, cfg.Material, d)
	case 3:
		cfg.Position = cycle(positionOpts, cfg.Position, d)
	}
	applyAppearance()
}

func stepToggle(d int, space bool) {
	switch setupFocus {
	case 0:
		cfg.HideOnBlur = !cfg.HideOnBlur
	case 1:
		cfg.Animations = !cfg.Animations
	case 2:
		cfg.FileSearch = !cfg.FileSearch
		if cfg.FileSearch {
			go buildFileIndex()
		}
	case 3:
		cfg.Clipboard = !cfg.Clipboard
	case 4:
		cfg.Autostart = !cfg.Autostart
	case 5:
		if !space {
			cfg.MaxResults = min(max(cfg.MaxResults+d, 4), 8)
			applyAppearance()
		}
	}
}

func setupClick(px, py int) {
	x, y := int(float64(px)/scale), int(float64(py)/scale)
	for i := len(hits) - 1; i >= 0; i-- {
		h := hits[i]
		if x >= h.l && x < h.r && y >= h.t && y < h.b {
			h.fn()
			contentDirty = true
			return
		}
	}
}

// layoutSetupBody draws the title and content of wizard page setupPage (no footer).
func layoutSetupBody() {
	titles := []string{"Welcome to Lightspot", "Your shortcut", "Appearance", "Behavior", "You're all set"}
	subs := []string{"A fast, native launcher for Windows.", "Record the keys that open Lightspot.",
		"Changes apply instantly.", "Fine-tune how it works.", "Everything is saved. Change it anytime."}
	p := setupPage
	if settingsMode {
		addText("Settings", sL, 20, sR-330, 66, fHead, cText, 0)
		fns := make([]func(), 3)
		for i := range fns {
			i := i
			fns[i] = func() { setTab(i + 1) }
		}
		seg(sR, 44, []string{"Shortcut", "Appearance", "Behavior"}, p-1, fns)
	} else {
		addText(titles[p], sL, 26, sR, 62, fHead, cText, 0)
		addText(subs[p], sL, 62, sR, 86, fBody, cDim, 0)
	}

	switch p {
	case 0:
		lines := []string{"Launch apps, files and folders instantly", "Math and unit conversion: try \"12 km to mi\"",
			"Quicklinks and web search: try \"yt lofi\"", "Clipboard history and a window switcher", "Learns what you use most"}
		for i, l := range lines {
			bullet(116+i*40, l)
		}
	case 1:
		card(sL, 112, sR, 232, setupRec) // accent ring while listening
		if setupRec {
			addPill(sL+14, 126, sL+14+8, 134, 4, [3]int{255, 80, 80}, 1)
			addText("Recording… press your shortcut (Esc cancels)", sL+28, 118, sR-130, 142, fSub, cDim, 0)
		}
		recL, recT := sR-14-104, 122
		addPill(recL, recT, recL+104, recT+30, 4, whiteRGB, faceA)
		addRing(recL, recT, recL+104, recT+30, 4, 1, neutralRGB(), strokeA)
		if setupRec {
			addPill(recL+12, recT+11, recL+20, recT+19, 4, [3]int{255, 80, 80}, 1)
			addText("Stop", recL+14, recT, recL+104, recT+30, fBtn, cText, dtCenter)
		} else {
			addPill(recL+12, recT+11, recL+20, recT+19, 4, [3]int{255, 80, 80}, 1)
			addText("Record", recL+14, recT, recL+104, recT+30, fBtn, cText, dtCenter)
		}
		addHit(recL, recT, recL+104, recT+30, func() {
			setupMsg, setupBad = "", false
			if setupRec {
				stopRec()
			} else {
				setupRec = true
				setWinMode("tap") // listen for a lone Win tap too
			}
		})
		keycaps(shortcutParts(), 150, false)
		col := cDim
		msg := "Click Record, then press the shortcut you want (Ctrl, Alt, Shift or Win + a key)."
		if setupRec {
			msg = "Listening… press the shortcut you want."
		}
		if setupMsg != "" {
			msg = setupMsg
			col = cText
			if setupBad {
				col = rgb(255, 106, 92)
			}
		}
		addText(msg, sL, 250, sR, 278, fBody, col, dtCenter)
		addText("Default shortcut: Alt + Space.  Tap the Win key while recording to use it on its own.", sL, 286, sR, 312, fSub, cFaint, dtCenter)
		seg(sR, 350, []string{"Reset to Alt + Space"}, -1, []func(){func() {
			cfg.HotMods, cfg.HotVK, cfg.WinKey = modAlt, vkSpace, "off"
			stopRec()
			setupMsg, setupBad = "Back to Alt + Space.", false
		}})
	case 2:
		labels := []string{"Theme", "Accent colour", "Material", "Position"}
		descs := []string{"Follow Windows or pick one", "Selection and focus colour", "Translucent Mica or solid", "Where the window opens"}
		for i := range labels {
			y := 108 + i*66
			card(sL, y, sR, y+58, setupFocus == i)
			addText(labels[i], sL+14, y+8, sL+200, y+30, fLabel, cText, 0)
			addText(descs[i], sL+14, y+30, sL+240, y+50, fSub, cDim, 0)
		}
		cy := func(i int) int { return 108 + i*66 + 29 }
		names, fns, sel := []string{}, []func(){}, 0
		for k, o := range themeOpts {
			o := o
			names, fns = append(names, title(o)), append(fns, func() { cfg.Theme = o; applyAppearance() })
			if cfg.Theme == o {
				sel = k
			}
		}
		seg(sR-14, cy(0), names, sel, fns)
		x := sR - 14 - len(accents)*32
		for _, a := range accents {
			a := a
			if cfg.Accent == a.key {
				addRing(x-3, cy(1)-14, x+27, cy(1)+16, 15, 2, neutralRGB(), 0.8)
			}
			addPill(x, cy(1)-11, x+24, cy(1)+13, 12, a.rgb, 1)
			if a.key == "neutral" {
				addPill(x+8, cy(1)-3, x+16, cy(1)+5, 4, whiteRGB, 0.9)
			}
			addHit(x-4, cy(1)-16, x+28, cy(1)+18, func() { cfg.Accent = a.key; applyAppearance() })
			x += 32
		}
		names, fns, sel = []string{"Mica", "Solid"}, []func(){}, idx(materialOpts, cfg.Material)
		for _, o := range materialOpts {
			o := o
			fns = append(fns, func() { cfg.Material = o; applyAppearance() })
		}
		seg(sR-14, cy(2), names, sel, fns)
		names, fns, sel = []string{"Upper third", "Centered"}, []func(){}, idx(positionOpts, cfg.Position)
		for _, o := range positionOpts {
			o := o
			fns = append(fns, func() { cfg.Position = o })
		}
		seg(sR-14, cy(3), names, sel, fns)
	case 3:
		f := func(i int) bool { return setupFocus == i }
		toggleRow(104, "Hide when focus is lost", "Close Lightspot when you click elsewhere", &cfg.HideOnBlur, nil, f(0))
		toggleRow(152, "Animations", "Smooth caret, selection and resize", &cfg.Animations, nil, f(1))
		toggleRow(200, "Search files and folders", "Desktop, Documents, Downloads, Pictures, Music, Videos", &cfg.FileSearch, func() {
			if cfg.FileSearch {
				go buildFileIndex()
			}
		}, f(2))
		toggleRow(248, "Clipboard history", "Kept in memory only, never saved. Type \"clip\" to browse", &cfg.Clipboard, nil, f(3))
		toggleRow(296, "Start at login", "Asks for administrator permission once", &cfg.Autostart, nil, f(4))
		card(sL, 344, sR, 388, f(5))
		addText("Results shown", sL+14, 344, sL+200, 388, fLabel, cText, 0)
		names, fns, sel := []string{}, []func(){}, 0
		for k, n := range []int{4, 5, 6, 7, 8} {
			n := n
			names, fns = append(names, itoa(n)), append(fns, func() { cfg.MaxResults = n; applyAppearance() })
			if cfg.MaxResults == n {
				sel = k
			}
		}
		seg(sR-14, 366, names, sel, fns)
	case 4:
		addText("Open Lightspot with", sL, 108, sR, 136, fBody, cDim, 0)
		keycaps(shortcutParts(), 142, true)
		tips := []string{"Type to search apps, files, math and units",
			"Try: \"browser\", \"clip\", \"win\", \"f report\", \"yt cats\"",
			"Reopen settings: type \"lightspot settings\" or use the tray icon"}
		for i, t := range tips {
			bullet(204+i*38, t)
		}
	}

	if settingsMode {
		addText("Changes apply right away  ·  Tab switches section  ·  Enter or Esc closes", sL, 430, sR-130, 462, fSub, cFaint, 0)
		addPill(sR-110, 430, sR, 462, 4, primaryRGB(), 1)
		addText("Done", sR-110, 430, sR, 462, fBtn, onAccentCol(), dtCenter)
		addHit(sR-110, 430, sR, 462, finishSetup)
		return
	}
}
