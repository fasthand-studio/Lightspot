package main

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Compact, lazy, self-expiring file index:
//   - names live in ONE byte slab with a uint32 offset table (~28 bytes/entry, no per-string headers)
//   - it is only built the first time you search files, not at startup
//   - it is dropped again after a few idle minutes, returning the memory to Windows

type fileIdx struct {
	names []byte
	offs  []uint32 // len = n+1
	dir   []uint32 // low 31 bits: index into dirs; high bit: entry is a directory
	dirs  []string
}

func (x *fileIdx) name(i int) []byte { return x.names[x.offs[i]:x.offs[i+1]] }

var (
	fileMu      sync.RWMutex
	fx          *fileIdx
	fileBuild   sync.Mutex
	fileLastUse time.Time

	pSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	pCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")

	// Known Folder GUIDs: respects OneDrive / redirected folders.
	knownFolderIDs = [][16]byte{
		{0x3A, 0xCC, 0xBF, 0xB4, 0x2C, 0xDB, 0x4C, 0x42, 0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}, // Desktop
		{0xD0, 0x9A, 0xD3, 0xFD, 0x8F, 0x23, 0xAF, 0x46, 0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}, // Documents
		{0x90, 0xE2, 0x4D, 0x37, 0x3F, 0x12, 0x65, 0x45, 0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B}, // Downloads
		{0x30, 0x81, 0xE2, 0x33, 0x1E, 0x4E, 0x76, 0x46, 0x83, 0x5A, 0x98, 0x39, 0x5C, 0x3B, 0xC3, 0xBB}, // Pictures
		{0x71, 0xD5, 0xD8, 0x4B, 0x19, 0x6D, 0xD3, 0x48, 0xBE, 0x97, 0x42, 0x22, 0x20, 0x08, 0x0E, 0x43}, // Music
		{0x1D, 0x9B, 0x98, 0x18, 0xB5, 0x99, 0x5B, 0x45, 0x84, 0x1C, 0xAB, 0x7C, 0x74, 0xE4, 0xDD, 0xFC}, // Videos
	}
	skipDirs = map[string]bool{"node_modules": true, "$recycle.bin": true, "appdata": true, "__pycache__": true,
		"system volume information": true, "venv": true}
)

func filesReady() bool { fileMu.RLock(); defer fileMu.RUnlock(); return fx != nil }

func knownFolder(id [16]byte) string {
	var p uintptr
	if hr, _, _ := pSHGetKnownFolderPath.Call(ptr(unsafe.Pointer(&id)), 0, 0, ptr(unsafe.Pointer(&p))); hr != 0 || p == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(p)
	var out []uint16
	for i := uintptr(0); i < 1024; i++ {
		c := *(*uint16)(unsafe.Pointer(p + i*2))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return syscall.UTF16ToString(out)
}

func buildFileIndex() {
	if !fileBuild.TryLock() {
		return
	}
	defer fileBuild.Unlock()
	roots := append([]string{}, cfg.FileRoots...)
	for _, id := range knownFolderIDs {
		if p := knownFolder(id); p != "" {
			roots = append(roots, p)
		}
	}
	x := &fileIdx{offs: []uint32{0}}
	dirIDs := map[string]uint32{}
	const maxEntries, maxDepth = 250000, 7
	for _, root := range roots {
		base := strings.Count(root, `\`)
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || len(x.dir) >= maxEntries {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			name := d.Name()
			if p != root && strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if skipDirs[strings.ToLower(name)] || strings.Count(p, `\`)-base > maxDepth {
					return fs.SkipDir
				}
				if p == root {
					return nil
				}
			}
			dp := filepath.Dir(p)
			id, ok := dirIDs[dp]
			if !ok {
				id = uint32(len(x.dirs))
				dirIDs[dp] = id
				x.dirs = append(x.dirs, dp)
			}
			if d.IsDir() {
				id |= 1 << 31
			}
			x.names = append(x.names, name...)
			x.offs = append(x.offs, uint32(len(x.names)))
			x.dir = append(x.dir, id)
			return nil
		})
	}
	dirIDs = nil
	x.names = append([]byte(nil), x.names...) // trim slack capacity
	fileMu.Lock()
	fx = x
	fileMu.Unlock()
	fileLastUse = time.Now()
	sys(pPostMessageW, mainWnd, wmFiles, 0, 0)
	trimMemory()
}

func dropFileIndex() {
	fileMu.Lock()
	fx = nil
	fileMu.Unlock()
}

// foldContains: case-insensitive substring for ASCII needles without allocating.
func foldContains(hay []byte, needle string) bool {
	n := len(needle)
	if n == 0 {
		return true
	}
	for i := 0; i+n <= len(hay); i++ {
		j := 0
		for ; j < n; j++ {
			c := hay[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 32
			}
			if c != needle[j] {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func fileItems(q string, limit int) []Item {
	if !cfg.FileSearch {
		return nil
	}
	toks := strings.Fields(strings.ToLower(q))
	if len(toks) == 0 {
		return nil
	}
	fileLastUse = time.Now()
	fileMu.RLock()
	x := fx
	if x == nil {
		fileMu.RUnlock()
		go buildFileIndex() // first use: build lazily, results appear when ready
		return nil
	}
	defer fileMu.RUnlock()
	type cand struct{ i, sc int }
	var cs []cand
	allASCII := true
	for _, t := range toks {
		allASCII = allASCII && isASCII(t)
	}
	for i := 0; i < len(x.dir); i++ {
		nm := x.name(i)
		ok := true
		for _, t := range toks {
			if allASCII {
				ok = foldContains(nm, t)
			} else {
				ok = strings.Contains(strings.ToLower(string(nm)), t)
			}
			if !ok {
				break
			}
		}
		if !ok {
			continue
		}
		ln := strings.ToLower(string(nm))
		sc := 300 - len(ln)
		if strings.HasPrefix(ln, toks[0]) {
			sc += 500
		} else {
			for _, wd := range strings.FieldsFunc(ln, isSep) {
				if strings.HasPrefix(wd, toks[0]) {
					sc += 250
					break
				}
			}
		}
		if x.dir[i]>>31 == 1 {
			sc += 40
		}
		cs = append(cs, cand{i, sc})
		if len(cs) > 4000 {
			break
		}
	}
	sort.SliceStable(cs, func(a, b int) bool { return cs[a].sc > cs[b].sc })
	if len(cs) > limit {
		cs = cs[:limit]
	}
	out := make([]Item, 0, len(cs))
	for _, c := range cs {
		name := string(x.name(c.i))
		dir := x.dirs[x.dir[c.i]&^(1<<31)]
		path := filepath.Join(dir, name)
		tag := "File"
		if x.dir[c.i]>>31 == 1 {
			tag = "Folder"
		}
		out = append(out, Item{Title: name, Sub: dir, Tag: tag, Icon: path, Path: path, Score: c.sc, Run: func() { shellExecute(path, "") }})
	}
	return out
}
