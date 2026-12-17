package main

import (
	"bytes"
	"embed"
	"image/png"
	"math"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

//go:embed assets/engines/*.png
var engineLogos embed.FS

// engineIcon returns an icon key for a search engine whose logo is bundled in
// assets/engines (file name = a label of the engine's host, e.g. google.png), or the
// default browser's icon when there isn't one.
func engineIcon(ql *quicklink) string {
	if u, err := url.Parse(ql.URL); err == nil {
		for _, label := range strings.Split(u.Hostname(), ".") {
			if _, err := engineLogos.ReadFile("assets/engines/" + label + ".png"); err == nil {
				return "embed:" + label
			}
		}
	}
	return browserIcon()
}

// embeddedIconDIB decodes a bundled logo into an icon bitmap of the current icon size.
func embeddedIconDIB(key string) uintptr {
	b, err := engineLogos.ReadFile("assets/engines/" + strings.TrimPrefix(key, "embed:") + ".png")
	if err != nil {
		return 0
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return 0
	}
	r := img.Bounds()
	w, h := r.Dx(), r.Dy()
	src := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cr, cg, cb, ca := img.At(r.Min.X+x, r.Min.Y+y).RGBA() // premultiplied, 16-bit
			o := (y*w + x) * 4
			src[o], src[o+1], src[o+2], src[o+3] = byte(cb>>8), byte(cg>>8), byte(cr>>8), byte(ca>>8)
		}
	}
	return buildIconDIB(src, w, h, S(iconPx))
}

// glyphIconDIB draws a round tile with a Segoe Fluent Icons glyph: key is
// "glyph:<hex code point>:<hex RRGGBB tile colour>". Used for system commands that have
// no icon of their own.
func glyphIconDIB(key string) uintptr {
	parts := strings.Split(key, ":")
	if len(parts) != 3 {
		return 0
	}
	cp, err1 := strconv.ParseUint(parts[1], 16, 32)
	col, err2 := strconv.ParseUint(parts[2], 16, 32)
	if err1 != nil || err2 != nil {
		return 0
	}
	px := S(iconPx)
	hdr := bmpInfoHeader{size: 40, width: int32(px), height: -int32(px), planes: 1, bpp: 32}
	dc := sys(pGetDC, 0)
	defer sys(pReleaseDC, 0, dc)
	var bits uintptr
	dib := sys(pCreateDIBSect, dc, ptr(unsafe.Pointer(&hdr)), 0, ptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == 0 {
		return 0
	}
	buf := unsafe.Slice((*byte)(unsafe.Pointer(bits)), px*px*4)
	mem := sys(pCreateCompatibleDC, dc)
	old := sys(pSelectObject, mem, dib)
	font := sys(pCreateFontW, u(-px*11/20), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0, wp(faceIcon))
	oldF := sys(pSelectObject, mem, font)
	sys(pSetBkMode, mem, 1)
	sys(pSetTextColor, mem, 0xFFFFFF)
	rc := [4]int32{0, 0, int32(px), int32(px)}
	txt, _ := syscall.UTF16FromString(string(rune(cp)))
	sys(pDrawTextW, mem, ptr(unsafe.Pointer(&txt[0])), 1, ptr(unsafe.Pointer(&rc)), 1|4|0x20)
	cov := make([]byte, px*px)
	for i := range cov {
		cov[i] = buf[i*4+1]
	}
	sys(pSelectObject, mem, oldF)
	sys(pDeleteObject, font)
	sys(pSelectObject, mem, old)
	sys(pDeleteDC, mem)
	tr, tg, tb := float64(col>>16&255), float64(col>>8&255), float64(col&255)
	r := float64(px) / 2
	for y := 0; y < px; y++ {
		for x := 0; x < px; x++ {
			a := clampF(r-math.Hypot(float64(x)+.5-r, float64(y)+.5-r)+.5, 0, 1) // AA disc
			g := float64(cov[y*px+x]) / 255
			rr, gg, bb := tr+(255-tr)*g, tg+(255-tg)*g, tb+(255-tb)*g
			o := (y*px + x) * 4
			buf[o], buf[o+1], buf[o+2], buf[o+3] = byte(bb*a+.5), byte(gg*a+.5), byte(rr*a+.5), byte(a*255+.5)
		}
	}
	return dib
}

func clampF(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
