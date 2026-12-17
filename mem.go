package main

import (
	"runtime/debug"
	"time"
)

// Memory discipline: while hidden Lightspot holds almost nothing.
//   - render buffers (~25 MB when visible) are allocated on show and freed 4 s after hide
//   - the file index is built on first use and dropped after 3 idle minutes
//   - after freeing, the Go heap is returned to Windows and the working set is trimmed

const wmFiles = wmApp + 4

var pSetProcWorkingSet = kernel32.NewProc("SetProcessWorkingSetSize")

func tuneGC() {
	debug.SetGCPercent(20)
	debug.SetMemoryLimit(48 << 20)
}

func trimMemory() {
	debug.FreeOSMemory()
	sys(pSetProcWorkingSet, ^uintptr(0), ^uintptr(0), ^uintptr(0))
}

func (l *layer) free() {
	if l.dc != 0 {
		sys(pDeleteDC, l.dc)
		sys(pDeleteObject, l.bmp)
	}
	*l = layer{}
}

var renderReady bool

func allocRender() {
	if renderReady && lw != S(winWidth()) {
		freeRender() // the Settings window is wider than the launcher
	}
	if renderReady {
		return
	}
	lw = S(winWidth())
	maxH = max(S(inputH)+maxRowsCap*S(rowH)+S(pad), S(panelH()))
	blackL, whiteL, finalL = newLayer(lw, maxH), newLayer(lw, maxH), newLayer(lw, maxH)
	blackS, whiteS = newLayer(lw*ss, maxH*ss), newLayer(lw*ss, maxH*ss)
	cbuf = make([]byte, lw*maxH*4)
	renderReady = true
}

func freeRender() {
	if !renderReady {
		return
	}
	blackL.free()
	whiteL.free()
	finalL.free()
	blackS.free()
	whiteS.free()
	cbuf = nil
	renderReady = false
	evictIcons(0)
}

const (
	timerIdle  = 2
	timerFiles = 3
)

// onHidden schedules the clean-up; onShown cancels it.
func onHidden() {
	sys(pSetTimer, mainWnd, timerIdle, 4000, 0)
}

func onShown() {
	sys(pKillTimer, mainWnd, timerIdle)
	sys(pKillTimer, mainWnd, timerFiles)
}

func idleTimer(id uintptr) {
	switch id {
	case timerIdle:
		sys(pKillTimer, mainWnd, timerIdle)
		if !visible {
			freeRender()
			trimMemory()
			if filesReady() {
				sys(pSetTimer, mainWnd, timerFiles, 60000, 0)
			}
		}
	case timerFiles:
		if !visible && time.Since(fileLastUse) > 3*time.Minute {
			sys(pKillTimer, mainWnd, timerFiles)
			dropFileIndex()
			trimMemory()
		}
	}
}
