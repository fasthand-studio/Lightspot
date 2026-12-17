package main

import (
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// Rendering pipeline
//
//	content  : text + icons drawn by GDI twice (on black, on white); the two
//	           results give exact per-pixel alpha, so edges are perfectly clean
//	           on any background and any theme.
//	base     : highlight, separator, badges and caret composited in Go with
//	           anti-aliasing and real transparency.
//	final    : base + content (premultiplied BGRA). Transparent pixels show Mica.
//
// A 16 ms timer eases the window height, selection pill and caret so that
// typing feels fluid; content is re-rendered only when it actually changes.

var (
	pSetTimer  = user32.NewProc("SetTimer")
	pKillTimer = user32.NewProc("KillTimer")
)

const wmTimer = 0x0113

const ss = 2 // text supersampling factor

var (
	ssDraw bool
	fontSS = map[uintptr]uintptr{}
)

type layer struct {
	dc, bmp uintptr
	px      []byte
}

var (
	blackL, whiteL, finalL layer
	blackS, whiteS         layer // text is rendered at ss× and filtered down: smooth edges
	cbuf                   []byte
	lw, maxH               int
	contentDirty           = true
	opaque                 bool

	// theme
	isDark                                                  = true
	cText                                                   uintptr
	cDim                                                    uintptr
	cFaint                                                  uintptr
	layerA, faceA, hoverA, checkedA, strokeA, strokeStrongA float64
	defAccent, onAccentRGB                                  [3]int
	txR, txG, txB                                           int
	hlA                                                     float64
	bgR, bgG, bgB                                           int

	// animation
	curH, targetH       float64
	selY, selTarget     float64
	caretX, caretTarget float64
	lastType            time.Time
	lastTick            time.Time
	lastBlinkQ          = -1

	rows []rowGeom
)

// primaryRGB is the accent in use (system-style default or the user's pick).
func primaryRGB() [3]int {
	if c, ok := accentRGB(); ok {
		return c
	}
	return defAccent
}

func onAccentCol() uintptr {
	if _, ok := accentRGB(); ok {
		return rgb(255, 255, 255)
	}
	return rgb(onAccentRGB[0], onAccentRGB[1], onAccentRGB[2])
}

type rowGeom struct {
	by      int
	circle  bool
	r, g, b int
}

var badgeCols = [][3]int{{99, 102, 241}, {236, 72, 153}, {16, 185, 129}, {245, 158, 11}, {14, 165, 233}, {239, 68, 68}}

func newLayer(w, h int) layer {
	hdr := bmpInfoHeader{size: 40, width: int32(w), height: -int32(h), planes: 1, bpp: 32}
	sdc := sys(pGetDC, 0)
	var bits uintptr
	bmp := sys(pCreateDIBSect, sdc, ptr(unsafe.Pointer(&hdr)), 0, ptr(unsafe.Pointer(&bits)), 0, 0)
	dc := sys(pCreateCompatibleDC, sdc)
	sys(pSelectObject, dc, bmp)
	sys(pReleaseDC, 0, sdc)
	return layer{dc: dc, bmp: bmp, px: unsafe.Slice((*byte)(unsafe.Pointer(bits)), w*h*4)}
}

func initRender() {
	lw = S(winWidth())
	maxH = max(S(inputH)+maxRowsCap*S(rowH)+S(pad), S(panelH()))
	opaque = !micaSupported()
	applyTheme()
}

func applyTheme() {
	v, ok := regDword(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme")
	isDark = !(ok && v == 1)
	switch cfg.Theme {
	case "dark":
		isDark = true
	case "light":
		isDark = false
	}
	// Tokens from Argus resources/theme.json (Fluent, Mica-friendly).
	if isDark {
		txR, txG, txB = 241, 242, 246
		cText, cDim, cFaint = rgb(241, 242, 246), rgb(169, 173, 187), rgb(111, 115, 132)
		layerA, faceA, hoverA, checkedA, strokeA, strokeStrongA = 0.035, 0.06, 0.08, 0.12, 0.07, 0.12
		bgR, bgG, bgB = 32, 32, 32
		defAccent, onAccentRGB = [3]int{76, 194, 255}, [3]int{0, 33, 59}
	} else {
		txR, txG, txB = 27, 28, 34
		cText, cDim, cFaint = rgb(27, 28, 34), rgb(91, 95, 109), rgb(142, 146, 160)
		layerA, faceA, hoverA, checkedA, strokeA, strokeStrongA = 0.5, 0.72, 0.06, 1.0, 0.075, 0.14
		bgR, bgG, bgB = 243, 243, 243
		defAccent, onAccentRGB = [3]int{0, 103, 192}, [3]int{255, 255, 255}
	}
	hlA = 0.10
	if !isDark {
		hlA = 0.08
	}
	setDarkAttr(mainWnd, isDark)
	if mainWnd != 0 && micaSupported() {
		enableBackdrop(mainWnd)
	}
}

func rowTop(i int) int { return S(inputH) + S(pad)/2 + i*S(rowH) }

func updateTargets() {
	targetH = float64(height())
	selTarget = float64(rowTop(sel))
	x0, x1 := S(24), lw-S(24)
	q := string(query)
	if q == "" {
		caretTarget = float64(x0)
	} else if tw := textWidth(blackL.dc, q, fInput); tw > x1-x0 {
		caretTarget = float64(x1)
	} else {
		caretTarget = float64(x0 + tw)
	}
}

func snapAnim() { curH, selY, caretX = targetH, selTarget, caretTarget }

func ease(cur, target, k float64) (float64, bool) {
	if math.Abs(target-cur) < 0.5 {
		return target, cur != target
	}
	return cur + (target-cur)*k, true
}

func caretAlpha() float64 {
	since := time.Since(lastType)
	if since < 500*time.Millisecond {
		return 1
	}
	t := (since - 500*time.Millisecond).Seconds()
	return 0.5 + 0.5*math.Cos(t*2*math.Pi/1.2) // smooth fade, like a typing indicator
}

func tick() {
	if installMode && instBusy {
		contentDirty = true // animate the progress bar
	}
	now := time.Now()
	dt := now.Sub(lastTick).Seconds()
	if dt > 0.1 || dt <= 0 {
		dt = 0.016
	}
	lastTick = now
	k := 1 - math.Exp(-dt*20)
	if !cfg.Animations {
		k = 1
	}
	changed := false
	var c bool
	if curH, c = ease(curH, targetH, k); c {
		resizeWindow(int(curH + .5))
		changed = true
	}
	if selY, c = ease(selY, selTarget, k); c {
		changed = true
	}
	if caretX, c = ease(caretX, caretTarget, k*1.3); c {
		changed = true
	}
	if q := int(caretAlpha() * 24); q != lastBlinkQ {
		lastBlinkQ, changed = q, true
	}
	if contentDirty {
		renderContent()
		changed = true
	}
	if changed {
		compose()
		present()
	}
}

func paintWindow(hwnd uintptr) {
	var ps paintStruct
	sys(pBeginPaint, hwnd, ptr(unsafe.Pointer(&ps)))
	if !renderReady { // buffers are released while hidden; nothing to draw
		sys(pEndPaint, hwnd, ptr(unsafe.Pointer(&ps)))
		return
	}
	if contentDirty {
		renderContent()
	}
	compose()
	blit(ps.hdc)
	sys(pEndPaint, hwnd, ptr(unsafe.Pointer(&ps)))
}

func present() {
	if !renderReady {
		return
	}
	dc := sys(pGetDC, mainWnd)
	blit(dc)
	sys(pReleaseDC, mainWnd, dc)
}

func blit(dc uintptr) {
	h := min(int(curH+.5), maxH)
	sys(pBitBlt, dc, 0, 0, u(lw), u(h), finalL.dc, 0, 0, srcCopy)
}

// ---- content (text + icons) ----

func fill(dc uintptr, l, t, r, b int, c uintptr) {
	rc := rect{int32(l), int32(t), int32(r), int32(b)}
	sys(pFillRect, dc, ptr(unsafe.Pointer(&rc)), brush(c))
}

func text(dc uintptr, s string, l, t, r, b int, font, color uintptr, flags uintptr) {
	if ssDraw {
		l, t, r, b = l*ss, t*ss, r*ss, b*ss
		if f, ok := fontSS[font]; ok {
			font = f
		}
	}
	sys(pSelectObject, dc, font)
	sys(pSetTextColor, dc, color)
	rc := rect{int32(l), int32(t), int32(r), int32(b)}
	u16, _ := syscallUTF16(s)
	sys(pDrawTextW, dc, ptr(unsafe.Pointer(&u16[0])), ^uintptr(0), ptr(unsafe.Pointer(&rc)), flags|dtSingleLine|dtNoPrefix)
}

func textWidth(dc uintptr, s string, font uintptr) int {
	if s == "" {
		return 0
	}
	sys(pSelectObject, dc, font)
	u16, _ := syscallUTF16(s)
	var sz [2]int32
	sys(pGetTextExtentPoint32W, dc, ptr(unsafe.Pointer(&u16[0])), u(len(u16)-1), ptr(unsafe.Pointer(&sz)))
	return int(sz[0])
}

func contentH() int {
	if setupMode {
		return min(S(panelH()), maxH)
	}
	h := S(inputH)
	if len(items) > 0 {
		h += len(items)*S(rowH) + S(pad)
	}
	return min(h, maxH)
}

func renderContent() {
	contentDirty = false
	if setupMode {
		layoutSetup()
	}
	ch := contentH()
	rows = rows[:0]
	hs := make([]uintptr, len(items))
	for i, it := range items {
		hs[i] = iconFor(it.Icon)
		d := S(iconPx)
		g := rowGeom{by: rowTop(i) + (S(rowH)-d)/2, circle: hs[i] == 0}
		sum := 0
		for _, r := range it.Title {
			sum += int(r)
		}
		c := badgeCols[sum%len(badgeCols)]
		g.r, g.g, g.b = c[0], c[1], c[2]
		rows = append(rows, g)
	}

	// 1) icons at 1x: alpha from black/white renders
	for pass, L := range []*layer{&blackL, &whiteL} {
		bg := uintptr(0)
		if pass == 1 {
			bg = 0xFFFFFF
		}
		fill(L.dc, 0, 0, lw, ch, bg)
		drawIcons(L.dc, hs)
	}
	n := lw * ch
	bp, wpx := blackL.px, whiteL.px
	parallelRows(ch, func(y0, y1 int) {
		for i := y0 * lw; i < y1*lw; i++ {
			o := i * 4
			a := 255 - (int(wpx[o])-int(bp[o])+int(wpx[o+1])-int(bp[o+1])+int(wpx[o+2])-int(bp[o+2]))/3
			a = min(max(a, 0), 255)
			for c := 0; c < 3; c++ {
				cbuf[o+c] = byte(min(int(bp[o+c]), a))
			}
			cbuf[o+3] = byte(a)
		}
	})
	clear(cbuf[n*4:])

	// 2) text at ss×, filtered down, composited over the icons
	fill(blackS.dc, 0, 0, lw*ss, ch*ss, 0)
	fill(whiteS.dc, 0, 0, lw*ss, ch*ss, 0xFFFFFF)
	ssDraw = true
	drawTexts()
	ssDraw = false
	_ = hs
	sw := lw * ss
	bs, ws := blackS.px, whiteS.px
	parallelRows(ch, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < lw; x++ {
				var sc [3]int
				var sA int
				for dy := 0; dy < ss; dy++ {
					for dx := 0; dx < ss; dx++ {
						o := ((y*ss+dy)*sw + x*ss + dx) * 4
						a := 255 - (int(ws[o])-int(bs[o])+int(ws[o+1])-int(bs[o+1])+int(ws[o+2])-int(bs[o+2]))/3
						a = min(max(a, 0), 255)
						sA += a
						for c := 0; c < 3; c++ {
							sc[c] += min(int(bs[o+c]), a)
						}
					}
				}
				if sA == 0 {
					continue
				}
				k := ss * ss
				ta := sA / k
				o := (y*lw + x) * 4
				ia := 255 - ta
				for c := 0; c < 3; c++ {
					cbuf[o+c] = byte(min(sc[c]/k+int(cbuf[o+c])*ia/255, 255))
				}
				cbuf[o+3] = byte(min(ta+int(cbuf[o+3])*ia/255, 255))
			}
		}
	})
}

// parallelRows splits [0,n) into bands processed concurrently.
func parallelRows(n int, fn func(y0, y1 int)) {
	w := min(runtime.NumCPU(), 8)
	if w < 2 || n < 64 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	step := (n + w - 1) / w
	for y := 0; y < n; y += step {
		wg.Add(1)
		go func(a, b int) {
			defer wg.Done()
			fn(a, min(b, n))
		}(y, y+step)
	}
	wg.Wait()
}

func drawIcons(dc uintptr, hs []uintptr) {
	d := S(iconPx)
	for i := range items {
		if hs[i] != 0 {
			drawIcon(dc, hs[i], S(iconX), rows[i].by, d)
		}
	}
}

// drawTexts renders every label; text() scales coordinates/fonts by ss while ssDraw is set.
func drawTexts() {
	dc := blackS.dc
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			dc = whiteS.dc
		}
		drawTextsOn(dc)
	}
}

func drawTextsOn(dc uintptr) {
	sys(pSetBkMode, dc, 1)
	if setupMode {
		for _, t := range stexts {
			text(dc, t.s, S(t.l), S(t.t), S(t.r), S(t.b), t.font, t.col, t.fl)
		}
		return
	}
	q := string(query)
	x0, x1 := S(24), lw-S(24)
	if q == "" {
		text(dc, "Search apps, calculate, run commands...", x0, 0, x1, S(inputH), fInput, cDim, dtVCenter)
	} else {
		fl := uintptr(dtVCenter)
		if textWidth(blackL.dc, q, fInput) > x1-x0 {
			fl |= dtRight
		}
		text(dc, q, x0, 0, x1, S(inputH), fInput, cText, fl)
		if g := ghost(); g != "" && fl&dtRight == 0 {
			tw := textWidth(blackL.dc, q, fInput)
			text(dc, g, x0+tw, 0, x1, S(inputH), fInput, cDim, dtVCenter)
		}
	}
	d := S(iconPx)
	for i, it := range items {
		top := rowTop(i)
		bot := top + S(rowH)
		g := rows[i]
		if g.circle {
			ini := "•"
			for _, r := range strings.TrimLeft(it.Title, "=> \"") + "?" {
				ini = strings.ToUpper(string(r))
				break
			}
			text(dc, ini, S(iconX), g.by, S(iconX)+d, g.by+d, fTitle, rgb(255, 255, 255), dtCenter|dtVCenter)
		}
		tx, tr := S(iconX)+d+S(14), lw-S(84)
		if it.Sub == "" {
			text(dc, it.Title, tx, top, tr, bot, fTitle, cText, dtVCenter|dtEndEllipsis)
		} else {
			text(dc, it.Title, tx, top+S(6), tr, top+S(28), fTitle, cText, dtVCenter|dtEndEllipsis)
			text(dc, it.Sub, tx, top+S(28), tr, bot-S(4), fSub, cDim, dtVCenter|dtEndEllipsis)
		}
		text(dc, it.Tag, lw-S(76), top, lw-S(20), bot, fTag, cDim, dtRight|dtVCenter)
	}
}

// ---- compositing ----

func blendShape(l, t, r, b, rad int, cr, cg, cb int, alpha float64, ellipse bool) {
	f := finalL.px
	maxY := min(int(curH+.5), maxH)
	l0, t0, r0, b0 := max(l, 0), max(t, 0), min(r, lw), min(b, maxY)
	rf := float64(rad)
	for y := t0; y < b0; y++ {
		for x := l0; x < r0; x++ {
			cov := 1.0
			if rad > 0 {
				px, py := float64(x)+.5, float64(y)+.5
				cx := math.Min(math.Max(px, float64(l)+rf), float64(r)-rf)
				cy := math.Min(math.Max(py, float64(t)+rf), float64(b)-rf)
				cov = math.Min(math.Max(rf-math.Hypot(px-cx, py-cy)+.5, 0), 1)
			}
			a := alpha * cov
			if a <= 0 {
				continue
			}
			o := (y*lw + x) * 4
			ia := 1 - a
			f[o] = byte(float64(cb)*a + float64(f[o])*ia)
			f[o+1] = byte(float64(cg)*a + float64(f[o+1])*ia)
			f[o+2] = byte(float64(cr)*a + float64(f[o+2])*ia)
			f[o+3] = byte(255*a + float64(f[o+3])*ia)
		}
	}
}

func compose() {
	f := finalL.px
	rowsPx := min(int(curH+.5), maxH)
	n := rowsPx * lw
	if opaque {
		for i := 0; i < n; i++ {
			o := i * 4
			f[o], f[o+1], f[o+2], f[o+3] = byte(bgB), byte(bgG), byte(bgR), 255
		}
	} else {
		clear(f[:n*4])
	}
	W := lw
	if setupMode {
		for _, p := range pills {
			if p.ring > 0 {
				blendRing(S(p.l), S(p.t), S(p.r), S(p.b), S(p.rad), max(1, S(p.ring)), p.c[0], p.c[1], p.c[2], p.a)
			} else {
				blendShape(S(p.l), S(p.t), S(p.r), S(p.b), S(p.rad), p.c[0], p.c[1], p.c[2], p.a, true)
			}
		}
	} else if len(items) > 0 {
		hr, hg, hb := 255, 255, 255
		if !isDark {
			hr, hg, hb = 0, 0, 0
		}
		sy := int(selY + .5)
		ha := hlA * 1.2
		if ac, ok := accentRGB(); ok {
			hr, hg, hb, ha = ac[0], ac[1], ac[2], 0.32
		}
		blendShape(S(8), sy, W-S(8), sy+S(rowH), S(10), hr, hg, hb, ha, false)
		blendShape(0, S(inputH), W, S(inputH)+1, 0, txR, txG, txB, 0.12, false)
		d := S(iconPx)
		for _, g := range rows {
			if g.circle {
				blendShape(S(iconX), g.by, S(iconX)+d, g.by+d, d/2, g.r, g.g, g.b, 1, true)
			}
		}
	}
	// caret: glides toward the text end and fades smoothly
	if !setupMode {
		cx := int(caretX + .5)
		hh := S(15)
		blendShape(cx+S(2), S(inputH)/2-hh, cx+S(2)+max(S(2), 2), S(inputH)/2+hh, 1, txR, txG, txB, caretAlpha(), false)
	}
	cb := cbuf
	for i := 0; i < n; i++ {
		o := i * 4
		ca := cb[o+3]
		if ca == 0 {
			continue
		}
		if ca == 255 {
			f[o], f[o+1], f[o+2], f[o+3] = cb[o], cb[o+1], cb[o+2], 255
			continue
		}
		ia := uint32(255 - ca)
		f[o] = cb[o] + byte(uint32(f[o])*ia/255)
		f[o+1] = cb[o+1] + byte(uint32(f[o+1])*ia/255)
		f[o+2] = cb[o+2] + byte(uint32(f[o+2])*ia/255)
		f[o+3] = ca + byte(uint32(f[o+3])*ia/255)
	}
}

func rrCov(px, py, l, t, r, b, rad float64) float64 {
	if rad <= 0 {
		if px >= l && px <= r && py >= t && py <= b {
			return 1
		}
		return 0
	}
	rad = math.Min(rad, math.Min(r-l, b-t)/2)
	cx := math.Min(math.Max(px, l+rad), r-rad)
	cy := math.Min(math.Max(py, t+rad), b-rad)
	return math.Min(math.Max(rad-math.Hypot(px-cx, py-cy)+.5, 0), 1)
}

// blendRing draws a th-px anti-aliased outline (Fluent hairline strokes).
func blendRing(l, t, r, b, rad, th int, cr, cg, cb int, alpha float64) {
	f := finalL.px
	maxY := min(int(curH+.5), maxH)
	fl, ft, fr, fb, frad, fth := float64(l), float64(t), float64(r), float64(b), float64(rad), float64(th)
	for y := max(t, 0); y < min(b, maxY); y++ {
		for x := max(l, 0); x < min(r, lw); x++ {
			px, py := float64(x)+.5, float64(y)+.5
			cov := rrCov(px, py, fl, ft, fr, fb, frad) - rrCov(px, py, fl+fth, ft+fth, fr-fth, fb-fth, frad-fth)
			a := alpha * math.Max(cov, 0)
			if a <= 0 {
				continue
			}
			o := (y*lw + x) * 4
			ia := 1 - a
			f[o] = byte(float64(cb)*a + float64(f[o])*ia)
			f[o+1] = byte(float64(cg)*a + float64(f[o+1])*ia)
			f[o+2] = byte(float64(cr)*a + float64(f[o+2])*ia)
			f[o+3] = byte(255*a + float64(f[o+3])*ia)
		}
	}
}
