package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type Item struct {
	Title, Sub, Tag, Icon string
	Score                 int
	Run                   func()
	Replace               string // if set, Enter puts this into the query instead of running
	Path                  string // file/app path: enables the right-click actions
}

var maxRows = 8

const maxRowsCap = 8

var (
	urlRe  = regexp.MustCompile(`^(https?://\S+|[\w-]+(\.[\w-]+)*\.[a-zA-Z]{2,}(/\S*)?)$`)
	pathRe = regexp.MustCompile(`^([a-zA-Z]:[\\/]|\\\\|~[\\/])`)
)

func isSep(r rune) bool { return r == ' ' || r == '-' || r == '_' || r == '.' }

// fuzzy returns -1 for no match, otherwise a score (higher is better).
func fuzzy(q, s string) int {
	ql, sl := strings.ToLower(q), strings.ToLower(s)
	switch {
	case sl == ql:
		return 1000
	case strings.HasPrefix(sl, ql):
		return 800 - len(sl)
	}
	words := strings.FieldsFunc(sl, isSep)
	for _, wd := range words {
		if strings.HasPrefix(wd, ql) {
			return 600 - len(sl)
		}
	}
	if len(ql) >= 2 {
		ini := ""
		for _, wd := range words {
			ini += wd[:1]
		}
		if strings.HasPrefix(ini, ql) {
			return 500 - len(sl)
		}
	}
	if strings.Contains(sl, ql) {
		return 300 - len(sl)
	}
	qr, rs := []rune(ql), []rune(sl)
	qi, score, prev := 0, 0, -2
	for i, r := range rs {
		if qi < len(qr) && r == qr[qi] {
			score += 10
			if prev == i-1 {
				score += 10
			}
			qi++
			prev = i
		}
	}
	if qi < len(qr) {
		return -1
	}
	if score -= len(rs) / 2; score < 1 {
		score = 1
	}
	return score
}

func splitKW(q string) (string, string) {
	if i := strings.IndexByte(q, ' '); i >= 0 {
		return strings.ToLower(q[:i]), strings.TrimSpace(q[i+1:])
	}
	return strings.ToLower(q), ""
}

func search(q string) []Item {
	q = strings.TrimSpace(q)
	if q == "" {
		return topUsed(maxRows)
	}
	if strings.HasPrefix(q, ">") {
		if cmd := strings.TrimSpace(q[1:]); cmd != "" {
			return []Item{{Title: "Run: " + cmd, Sub: "Open in a command prompt", Tag: "Shell",
				Run: func() { shellExecute("cmd.exe", "/k "+cmd) }}}
		}
	}
	kw, rest := splitKW(q)
	switch kw {
	case "f":
		if rest != "" {
			if !cfg.FileSearch {
				return []Item{{Title: "File search is off", Sub: "Press Enter to turn it on in settings", Tag: "File", Run: func() { openSettings(3) }}}
			}
			if r := fileItems(rest, maxRows); len(r) > 0 {
				return r
			}
			if !filesReady() {
				return []Item{{Title: "Indexing your files...", Sub: "Results appear in a moment", Tag: "File"}}
			}
			return []Item{{Title: "No files found", Tag: "File"}}
		}
	case "win", "sw":
		return windowItems(rest)
	case "clip", "cb":
		return clipItems(rest)
	}
	if ql := quicklinkFor(kw); ql != nil && rest != "" {
		return []Item{{Title: ql.Name + ": " + rest, Sub: "Search " + ql.Name, Tag: "Web", Icon: engineIcon(ql), Run: func() { ql.open(rest) }}}
	}

	var out []Item
	if v, ok := calc(q); ok {
		s := formatNum(v)
		out = append(out, Item{Title: "= " + s, Sub: q + "   (Enter to use result)", Tag: "Calc", Replace: s})
	}
	if r, desc, ok := convertUnits(q); ok {
		out = append(out, Item{Title: "= " + r, Sub: desc + "   (Enter to use result)", Tag: "Convert", Replace: r})
	}
	if pathRe.MatchString(q) {
		p := q
		if strings.HasPrefix(p, "~") {
			p = os.Getenv("USERPROFILE") + p[1:]
		}
		if _, err := os.Stat(p); err == nil {
			out = append(out, Item{Title: p, Sub: "Open path", Tag: "File", Icon: p, Run: func() { shellExecute(p, "") }})
		}
	} else if urlRe.MatchString(q) {
		target := q
		if !strings.Contains(q, "://") {
			target = "https://" + q
		}
		out = append(out, Item{Title: q, Sub: "Open in browser", Tag: "URL", Icon: browserIcon(), Run: func() { shellExecute(target, "") }})
	}
	out = append(out, defaultForExt(q)...)
	if c := categoryFor(q); c != nil {
		out = append(out, categoryItems(c)...)
	}

	// apps + commands; weak subsequence-only hits are dropped when real matches exist
	var strong, weak []Item
	appTitles := map[string]bool{}
	idxMu.RLock()
	for _, e := range entries {
		sc := fuzzy(q, e.Name)
		if a := aliasScore(q, e.Exe); a >= 0 {
			if fz := fuzzy(q, e.Name); fz >= 0 {
				a += 100
			}
			if a -= len(e.Name); a > sc {
				sc = a
			}
		}
		if sc < 0 {
			continue
		}
		e := e
		isWeak := sc < 250
		sub := e.Sub()
		if labels := defaultLabels(e); len(labels) > 0 { // the user's own default apps come first
			sc += 150
			sub = defaultSub(labels)
		}
		sc += min(usage[strings.ToLower(e.Name)], 20)*8 - demotePenalty(e.Name)
		it := Item{Title: e.Name, Sub: sub, Tag: "App", Icon: e.IconKey(), Path: e.path(), Score: sc, Run: func() { launch(e) }}
		appTitles[strings.ToLower(e.Name)] = true
		if isWeak {
			weak = append(weak, it)
		} else {
			strong = append(strong, it)
		}
	}
	idxMu.RUnlock()
	for _, c := range commands() {
		if appTitles[strings.ToLower(c.Title)] {
			continue // the app of the same name already covers it
		}
		if sc := fuzzy(q, c.Title); sc >= 0 {
			c.Score = sc - 20
			if sc < 250 {
				weak = append(weak, c)
			} else {
				strong = append(strong, c)
			}
		}
	}
	scored := strong
	if len(scored) == 0 {
		scored = weak
	}
	for i := range scored {
		scored[i].Score += learnedBoost(q, scored[i].Title)
	}
	seen := map[string]bool{}
	for _, it := range out {
		seen[it.Title] = true
	}
	filtered := scored[:0]
	for _, it := range scored {
		if !seen[it.Title] {
			filtered = append(filtered, it)
		}
	}
	scored = filtered
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].Score > scored[j].Score })

	var fl []Item
	if cfg.FileSearch && len(q) >= 3 && filesReady() {
		fl = fileItems(q, 3)
	}
	if len(out) > maxRows-1 {
		out = out[:maxRows-1]
	}
	room := maxRows - len(out) - 1 - len(fl)
	if room < 0 {
		room = 0
	}
	if len(scored) > room {
		scored = scored[:room]
	}
	out = append(out, scored...)
	out = append(out, fl...)
	eng := defaultEngine()
	out = append(out, Item{Title: "Search the web for \"" + q + "\"", Sub: eng.Name, Tag: "Web", Icon: engineIcon(eng), Run: func() { eng.open(q) }})
	return out
}

func formatNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'g', 12, 64)
}

// ---- calculator: recursive descent ----

type parser struct {
	s       string
	i       int
	complex bool
}

func calc(s string) (float64, bool) {
	hasDigit := false
	for _, r := range s {
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasDigit && !strings.Contains(strings.ToLower(s), "pi") {
		return 0, false
	}
	p := &parser{s: strings.ToLower(s)}
	v, err := p.expr()
	p.ws()
	if err != nil || p.i != len(p.s) || !p.complex || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func (p *parser) ws() {
	for p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++
	}
}
func (p *parser) peek() byte {
	p.ws()
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *parser) expr() (float64, error) {
	v, err := p.term()
	for err == nil {
		c := p.peek()
		if c != '+' && c != '-' {
			break
		}
		p.i++
		p.complex = true
		var r float64
		if r, err = p.term(); err == nil {
			if c == '+' {
				v += r
			} else {
				v -= r
			}
		}
	}
	return v, err
}

func (p *parser) term() (float64, error) {
	v, err := p.pow()
	for err == nil {
		c := p.peek()
		if c != '*' && c != '/' && c != '%' {
			break
		}
		p.i++
		p.complex = true
		var r float64
		if r, err = p.pow(); err == nil {
			switch c {
			case '*':
				v *= r
			case '/':
				v /= r
			default:
				v = math.Mod(v, r)
			}
		}
	}
	return v, err
}

func (p *parser) pow() (float64, error) {
	v, err := p.unary()
	if err == nil && p.peek() == '^' {
		p.i++
		p.complex = true
		var r float64
		if r, err = p.pow(); err == nil {
			v = math.Pow(v, r)
		}
	}
	return v, err
}

func (p *parser) unary() (float64, error) {
	if p.peek() == '-' {
		p.i++
		v, err := p.unary()
		return -v, err
	}
	return p.primary()
}

func (p *parser) primary() (float64, error) {
	c := p.peek()
	switch {
	case c == '(':
		p.i++
		v, err := p.expr()
		if err != nil || p.peek() != ')' {
			return 0, fmt.Errorf("paren")
		}
		p.i++
		return v, nil
	case c >= '0' && c <= '9' || c == '.':
		st := p.i
		for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.') {
			p.i++
		}
		return strconv.ParseFloat(p.s[st:p.i], 64)
	case c >= 'a' && c <= 'z':
		st := p.i
		for p.i < len(p.s) && p.s[p.i] >= 'a' && p.s[p.i] <= 'z' {
			p.i++
		}
		name := p.s[st:p.i]
		switch name {
		case "pi":
			p.complex = true
			return math.Pi, nil
		case "e":
			p.complex = true
			return math.E, nil
		}
		fn := map[string]func(float64) float64{"sqrt": math.Sqrt, "sin": math.Sin, "cos": math.Cos,
			"tan": math.Tan, "log": math.Log10, "ln": math.Log, "abs": math.Abs, "floor": math.Floor,
			"ceil": math.Ceil, "round": math.Round}[name]
		if fn == nil || p.peek() != '(' {
			return 0, fmt.Errorf("unknown")
		}
		p.i++
		v, err := p.expr()
		if err != nil || p.peek() != ')' {
			return 0, fmt.Errorf("paren")
		}
		p.i++
		p.complex = true
		return fn(v), nil
	}
	return 0, fmt.Errorf("syntax")
}
