package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Icon extraction runs in a separate helper process (Lightspot.exe -iconsrv).
// Windows' shell loads third-party icon/thumbnail handlers into whatever process asks for
// an icon, and a faulty one can crash that process. Keeping that risk in a disposable
// helper means a bad handler can never take the launcher down: the helper is restarted
// and the affected icon simply falls back to a letter tile.

// ---------- helper side ----------

func runIconServer() {
	runtime.LockOSThread()
	sys(pCoInitializeEx, 0, 2)
	in := bufio.NewReader(os.Stdin)
	out := bufio.NewWriterSize(os.Stdout, 1<<16)
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		src, w, h := extractIcon(strings.TrimRight(line, "\r\n"))
		var hdr [8]byte
		binary.LittleEndian.PutUint32(hdr[0:], uint32(w))
		binary.LittleEndian.PutUint32(hdr[4:], uint32(h))
		out.Write(hdr[:])
		if w > 0 {
			out.Write(src)
		}
		out.Flush()
	}
}

// extractIcon asks the shell for a 128 px icon and returns premultiplied BGRA pixels.
func extractIcon(key string) (src []byte, sw, sh int) {
	var ppv uintptr
	if sys(pSHCreateItemFromParsing, wp(key), 0, ptr(unsafe.Pointer(&iidImageFactory)), ptr(unsafe.Pointer(&ppv))) != 0 || ppv == 0 {
		return nil, 0, 0
	}
	vt := *(*uintptr)(unsafe.Pointer(ppv))
	release := *(*uintptr)(unsafe.Pointer(vt + 2*unsafe.Sizeof(vt)))
	getImage := *(*uintptr)(unsafe.Pointer(vt + 3*unsafe.Sizeof(vt)))
	defer syscall.SyscallN(release, ppv)
	const big = 128
	var hbm uintptr
	size := uintptr(uint32(big)) | uintptr(uint32(big))<<32
	if hr, _, _ := syscall.SyscallN(getImage, ppv, size, 0x4 /*SIIGBF_ICONONLY*/, ptr(unsafe.Pointer(&hbm))); hr != 0 || hbm == 0 {
		return nil, 0, 0
	}
	defer sys(pDeleteObject, hbm)

	var bm struct {
		typ, w, h, stride int32
		planes, bpp       uint16
		bits              uintptr
	}
	if sys(pGetObjectW, hbm, unsafe.Sizeof(bm), ptr(unsafe.Pointer(&bm))) == 0 || bm.w <= 0 || bm.h <= 0 || bm.w > 512 || bm.h > 512 {
		return nil, 0, 0
	}
	sw, sh = int(bm.w), int(bm.h)
	src = make([]byte, sw*sh*4)
	hdr := bmpInfoHeader{size: 40, width: int32(sw), height: -int32(sh), planes: 1, bpp: 32}
	dc := sys(pGetDC, 0)
	defer sys(pReleaseDC, 0, dc)
	if sys(pGetDIBits, dc, hbm, 0, u(sh), ptr(unsafe.Pointer(&src[0])), ptr(unsafe.Pointer(&hdr)), 0) == 0 {
		return nil, 0, 0
	}
	// shell bitmaps are usually straight alpha: premultiply when any channel exceeds alpha
	straight := false
	for i := 0; i < len(src); i += 4 {
		if src[i] > src[i+3] || src[i+1] > src[i+3] || src[i+2] > src[i+3] {
			straight = true
			break
		}
	}
	if straight {
		for i := 0; i < len(src); i += 4 {
			a := uint32(src[i+3])
			src[i] = byte(uint32(src[i]) * a / 255)
			src[i+1] = byte(uint32(src[i+1]) * a / 255)
			src[i+2] = byte(uint32(src[i+2]) * a / 255)
		}
	}
	return src, sw, sh
}

// ---------- launcher side ----------

type iconHelper struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func startIconHelper() *iconHelper {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	if p := os.Getenv("LIGHTSPOT_HELPER"); p != "" { // lets tests point at the real exe
		exe = p
	}
	c := exec.Command(exe, "-iconsrv")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	in, err := c.StdinPipe()
	if err != nil {
		return nil
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil
	}
	if c.Start() != nil {
		return nil
	}
	return &iconHelper{cmd: c, in: in, out: bufio.NewReaderSize(out, 1<<16)}
}

func (h *iconHelper) close() {
	h.in.Close()
	h.cmd.Process.Kill()
	go h.cmd.Wait()
}

type iconResult struct {
	src  []byte
	w, h int
	ok   bool
}

func (h *iconHelper) get(key string) (src []byte, w, ht int, ok bool) {
	ch := make(chan iconResult, 1)
	go func() {
		if _, err := io.WriteString(h.in, key+"\n"); err != nil {
			ch <- iconResult{}
			return
		}
		var hdr [8]byte
		if _, err := io.ReadFull(h.out, hdr[:]); err != nil {
			ch <- iconResult{}
			return
		}
		w, ht := int(binary.LittleEndian.Uint32(hdr[0:])), int(binary.LittleEndian.Uint32(hdr[4:]))
		if w <= 0 || ht <= 0 || w > 512 || ht > 512 {
			ch <- iconResult{ok: true} // the shell had no icon for this item
			return
		}
		buf := make([]byte, w*ht*4)
		if _, err := io.ReadFull(h.out, buf); err != nil {
			ch <- iconResult{}
			return
		}
		ch <- iconResult{src: buf, w: w, h: ht, ok: true}
	}()
	select {
	case r := <-ch:
		return r.src, r.w, r.h, r.ok
	case <-time.After(5 * time.Second):
		return nil, 0, 0, false
	}
}

// buildIconDIB box-filters src (premultiplied BGRA) down to px x px as a 32-bit DIB.
func buildIconDIB(src []byte, sw, sh, px int) uintptr {
	if len(src) < sw*sh*4 || sw <= 0 || sh <= 0 {
		return 0
	}
	out := bmpInfoHeader{size: 40, width: int32(px), height: -int32(px), planes: 1, bpp: 32}
	dc := sys(pGetDC, 0)
	defer sys(pReleaseDC, 0, dc)
	var bits uintptr
	dib := sys(pCreateDIBSect, dc, ptr(unsafe.Pointer(&out)), 0, ptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == 0 {
		return 0
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(bits)), px*px*4)
	for y := 0; y < px; y++ {
		y0, y1 := y*sh/px, (y+1)*sh/px
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < px; x++ {
			x0, x1 := x*sw/px, (x+1)*sw/px
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var acc [4]uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					o := (yy*sw + xx) * 4
					acc[0] += uint32(src[o])
					acc[1] += uint32(src[o+1])
					acc[2] += uint32(src[o+2])
					acc[3] += uint32(src[o+3])
				}
			}
			n := uint32((y1 - y0) * (x1 - x0))
			o := (y*px + x) * 4
			dst[o], dst[o+1], dst[o+2], dst[o+3] = byte(acc[0]/n), byte(acc[1]/n), byte(acc[2]/n), byte(acc[3]/n)
		}
	}
	return dib
}

func iconWorker() {
	var helper *iconHelper
	for {
		select {
		case key := <-iconReq:
			var dib uintptr
			local := strings.HasPrefix(key, "embed:") || strings.HasPrefix(key, "glyph:")
			if strings.HasPrefix(key, "embed:") {
				dib = embeddedIconDIB(key)
			} else if strings.HasPrefix(key, "glyph:") {
				dib = glyphIconDIB(key)
			} else if helper == nil {
				helper = startIconHelper()
			}
			if helper != nil && !local {
				src, w, h, ok := helper.get(key)
				if !ok { // helper crashed or hung: drop it, this icon falls back to a letter tile
					helper.close()
					helper = nil
				} else if w > 0 {
					dib = buildIconDIB(src, w, h, S(iconPx))
				}
			}
			iconMu.Lock()
			icons[key] = dib
			iconOrd = append(iconOrd, key)
			iconMu.Unlock()
			evictIcons(64)
			sys(pPostMessageW, mainWnd, wmIcon, 0, 0)
		case <-time.After(20 * time.Second):
			if helper != nil { // idle: give the memory back
				helper.close()
				helper = nil
			}
		}
	}
}
