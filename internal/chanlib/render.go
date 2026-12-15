package chanlib

// Drawing chan records for a person: console (colors, links), plain text, html. Rules: ../SPEC.md, "Display".
// A port of chan_render.py; three stages, the same in every language:
//
//	records  --Layout-->  doc  --Render-->  text (plain or ANSI + OSC 8)  |  html

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ── options ──────────────────────────────────────────────────────────────────

// Opts are the drawing options. Width 0 means no wrapping (the default off a terminal). Color and Links are what the text
// form may emit. Link is the template of the OSC 8 / href target (`{abs} {path} {line} {col} {host}`), default
// `file://{host}{abs}`. Indent is how far note/help/stack sit under their error (0 = the old n3 form). Base is a path
// prefix removed from places. Cwd and Host are what relative paths and `{host}` resolve against (empty: the process's).
// Columns are the widths of the `info` lines drawn so far; keep one from a record to the next to have their values under each other.
type Opts struct {
	Width     int
	Color     bool
	Links     bool
	Link      string
	Indent    int
	Window    int
	MaxFrames int
	Base      string
	Cwd       string
	Host      string
	Columns   *Columns
}

// Columns is the width of each value of the `info` lines that show the same things (the same texts of arguments, in the same order): it
// only grows. A value wider than maxColumn does not push the others.
type Columns struct{ widths map[string][]int }

const maxColumn = 40

// See takes the widths of a record into account, and gives those to draw it with (nil when it is not an `info`).
func (c *Columns) See(r *Record) []int {
	if r.IsRaw || r.Name != "info" {
		return nil
	}
	args := r.Get("arg")
	texts := make([]string, len(args))
	for i, a := range args {
		texts[i] = val(a)
	}
	key := strings.Join(texts, "\n")
	if c.widths == nil {
		c.widths = map[string][]int{}
	}
	w, ok := c.widths[key]
	if !ok {
		w = make([]int, len(args))
		c.widths[key] = w
	}
	for i, a := range args {
		if n := runeLen(shownOf(a)); n <= maxColumn {
			w[i] = max(w[i], n)
		}
	}
	return w
}

// DefaultOpts is what a nil *Opts means.
func DefaultOpts() *Opts { return &Opts{Indent: 2, Window: 100, MaxFrames: 12, Columns: &Columns{}} }

// ParseOpts reads `key=value` lines (the vectors' `opts` files) on top of the defaults.
func ParseOpts(text string) (*Opts, error) {
	o := DefaultOpts()
	return o, o.Apply(text)
}

// Apply reads `key=value` lines and sets the keys they name (the vectors' `opts.<variant>` files go on top of `opts`).
func (o *Opts) Apply(text string) error {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if isBlank(line) || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("opts: no `=` in %q", line)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "width", "indent", "window", "max_frames":
			n := 0
			if v != "" {
				var err error
				if n, err = strconv.Atoi(v); err != nil {
					return fmt.Errorf("opts: %s: %v", k, err)
				}
			}
			switch k {
			case "width":
				o.Width = n
			case "indent":
				o.Indent = n
			case "window":
				o.Window = n
			case "max_frames":
				o.MaxFrames = n
			}
		case "color":
			o.Color = isTrue(v)
		case "links":
			o.Links = isTrue(v)
		case "link":
			o.Link = v
		case "base":
			o.Base = v
		case "cwd":
			o.Cwd = v
		case "host":
			o.Host = v
		}
	}
	return nil
}

func isTrue(v string) bool { return v == "1" || v == "yes" || v == "true" || v == "always" }

// ── the doc ──────────────────────────────────────────────────────────────────

// Span is a piece of text with a style (none, or b dim err warn info ok caret bar) and maybe a link `file:line:col`.
// A bar span carries its fraction (0..1) in Frac; a pop span (a value of an `info`), the number of its panel in Pop.
type Span struct {
	Text  string
	Style string
	Link  string
	Frac  float64
	Pop   int
}

// Kinds of doc items.
const (
	KindLine = "line" // one line of the monospace grid
	KindFold = "fold" // a summary line and what hides under it (a viewer may fold it; the text form flattens it)
	KindRaw  = "raw"  // a line that is not in the format, passed through untouched
	KindInfo = "info" // an `info`: its whole line (Spans) and its stack (Children), as a fold; html draws Info
)

// DocItem is a line (Spans), a fold (Spans = its summary, Children, Open) or a raw line (Text).
type DocItem struct {
	Kind     string
	Spans    []Span
	Children []DocItem
	Open     bool
	Text     string
	Info     *Info
}

// Info is what html draws of an `info`: the values, what goes to the right, and a panel per value.
type Info struct {
	Left, Right []Span
	Pops        []Pop
}

// Pop is the panel of a value: the value as shown, what that is made of, and its raw data.
type Pop struct {
	Title, Type, Shown string
	Num                string // its number, when something refers to it
	Parts, Raw         []DocItem
	Group              string
}

// Doc is what Layout makes of records.
type Doc []DocItem

// Mediums.
const (
	MediumText = "text"
	MediumHTML = "html"
)

var styleCode = map[string]string{"b": "1", "dim": "2", "err": "1;31", "warn": "1;33", "info": "1;36", "ok": "1;32", "caret": "1;31"}

var severity = map[string]string{"error": "err", "warning": "warn", "note": "info"}

func plain(text string) Span         { return Span{Text: text} }
func styled(text, style string) Span { return Span{Text: text, Style: style} }
func line(spans []Span) DocItem      { return DocItem{Kind: KindLine, Spans: spans} }
func rawItem(text string) DocItem    { return DocItem{Kind: KindRaw, Text: text} }
func spaces(n int) string            { return strings.Repeat(" ", max(n, 0)) }
func runeLen(s string) int           { return utf8.RuneCountInString(s) }
func fold(head []Span, children []DocItem, open bool) DocItem {
	return DocItem{Kind: KindFold, Spans: head, Children: children, Open: open}
}

// concat makes a new slice (the first slice may be shared, never written to).
func concat(a []Span, b ...Span) []Span {
	out := make([]Span, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}

func spansLen(spans []Span) int {
	n := 0
	for _, s := range spans {
		n += runeLen(s.Text)
	}
	return n
}

// ── reading a record ─────────────────────────────────────────────────────────

func val(it *Item) string {
	if it == nil {
		return ""
	}
	return it.Value
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }

// shownOf is the value of an argument of `info`, on one line.
func shownOf(arg *Item) string { return oneLine(val(arg.First("sem"))) }

// At is a place: the end is the column after the last one; with no end the span is one character.
type At struct {
	Path                       string
	Line, Col, EndLine, EndCol int
}

// (`\n?$` is Python's `$`, which also matches before a final newline.)
var atRE = regexp.MustCompile(`^(.*?):(\d+):(\d+)(?:-(?:(\d+):)?(\d+))?\n?$`)

// ParseAt reads `path:line:col`, `path:line:col-col`, `path:line:col-line:col`; nil when v is not a place.
func ParseAt(v string) *At {
	m := atRE.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	l1, _ := strconv.Atoi(m[2])
	c1, _ := strconv.Atoi(m[3])
	l2, c2 := l1, c1+1
	if m[4] != "" {
		l2, _ = strconv.Atoi(m[4])
	}
	if m[5] != "" {
		c2, _ = strconv.Atoi(m[5])
	}
	return &At{m[1], l1, c1, l2, c2}
}

func (a *At) link() string { return fmt.Sprintf("%s:%d:%d", a.Path, a.Line, a.Col) }

var srcRE = regexp.MustCompile(`^[\s\x1c-\x1f\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]*(\d+) \| ?(.*)\n?$`)

type srcRow struct {
	num  int
	text string
}

func sourceRows(it *Item) []srcRow {
	var rows []srcRow
	for _, s := range it.Get("source") {
		if m := srcRE.FindStringSubmatch(s.Value); m != nil {
			n, _ := strconv.Atoi(m[1])
			rows = append(rows, srcRow{n, m[2]})
		}
	}
	return rows
}

// ── the stages ───────────────────────────────────────────────────────────────

func where(a *At, opts *Opts) string {
	w := a.link()
	if opts.Base != "" && strings.HasPrefix(w, opts.Base) {
		return w[len(opts.Base):]
	}
	return w
}

// wrap makes prefix spans + text, folded at the width (on spaces) when it is known; continuation lines start with `hang` spaces.
func wrap(prefix []Span, text, style string, opts *Opts, hang int) []DocItem {
	var out []DocItem
	for k, para := range strings.Split(text, "\n") {
		pre := prefix
		if k > 0 {
			pre = []Span{plain(spaces(hang))}
		}
		plen := spansLen(pre)
		if opts.Width == 0 || plen+runeLen(para) <= opts.Width {
			out = append(out, line(concat(pre, styled(para, style))))
			continue
		}
		cur := ""
		for _, w := range strings.Split(para, " ") {
			if cur != "" && plen+runeLen(cur)+1+runeLen(w) > opts.Width {
				out = append(out, line(concat(pre, styled(cur, style))))
				pre, plen, cur = []Span{plain(spaces(hang))}, hang, w
			} else if cur == "" {
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, line(concat(pre, styled(cur, style))))
	}
	return out
}

// pySlice is Python's r[a:b] (negative indexes count from the end, out of range is clamped).
func pySlice(r []rune, a, b int) []rune {
	clamp := func(i int) int {
		if i < 0 {
			i += len(r)
		}
		return max(0, min(i, len(r)))
	}
	a, b = clamp(a), clamp(b)
	if a >= b {
		return nil
	}
	return r[a:b]
}

// excerpt draws the lines of `span` (not the context) with a caret line under each; `pad` spaces in front.
func excerpt(rows []srcRow, span *At, pad int, opts *Opts) []DocItem {
	var own []srcRow
	for _, r := range rows {
		if span.Line <= r.num && r.num <= span.EndLine {
			own = append(own, r)
		}
	}
	if len(own) == 0 {
		return nil
	}
	gutter := len(strconv.Itoa(span.EndLine))
	window := opts.Window
	if opts.Width != 0 {
		window = max(20, opts.Width-pad-gutter-5)
	}
	shown := make([]*srcRow, 0, 5) // (nil is the `...` between the first 3 lines and the last)
	if len(own) <= 4 {
		for i := range own {
			shown = append(shown, &own[i])
		}
	} else {
		shown = append(shown, &own[0], &own[1], &own[2], nil, &own[len(own)-1])
	}
	var out []DocItem
	for _, r := range shown {
		if r == nil {
			out = append(out, line([]Span{styled(spaces(pad)+spaces(gutter)+" | ...", "dim")}))
			continue
		}
		text := []rune(r.text)
		frm := 0
		if r.num == span.Line {
			frm = span.Col - 1
		}
		to := len(text)
		if r.num == span.EndLine {
			to = span.EndCol - 1
		}
		if to <= frm {
			to = frm + 1
		}
		cut, lead, tail, view := 0, "", "", text
		if len(text) > window {
			if frm > window/2 {
				cut = frm - window/2
			}
			view = pySlice(text, cut, cut+window)
			if cut+window < len(text) {
				tail = "..."
			}
			if cut != 0 {
				lead = "..."
			}
		}
		out = append(out, line([]Span{styled(spaces(pad)+fmt.Sprintf("%*d", gutter, r.num)+" | "+lead+string(view)+tail, "dim")}))
		var under strings.Builder
		under.WriteString(spaces(len(lead)))
		for _, c := range pySlice(text, cut, frm) {
			if c == '\t' {
				under.WriteByte('\t')
			} else {
				under.WriteByte(' ')
			}
		}
		out = append(out, line([]Span{
			styled(spaces(pad)+spaces(gutter)+" | "+under.String(), "dim"),
			styled(strings.Repeat("^", max(0, min(to-frm, window))), "caret"),
		}))
	}
	return out
}

// framesDoc is the calls, innermost first; past MaxFrames the middle is counted.
func framesDoc(frames []*Item, ind string, opts *Opts) []DocItem {
	frame := func(f *Item) []DocItem {
		fat := ParseAt(val(f.First("at")))
		spans := []Span{plain(ind + "  ")}
		if fat != nil {
			spans = append(spans, Span{Text: where(fat, opts), Link: fat.link()}, plain("  "))
		}
		spans = append(spans, styled(f.Value, "dim"))
		fl := []DocItem{line(spans)}
		for _, row := range sourceRows(f) {
			if fat != nil && row.num == fat.Line && strings.Trim(row.text, " \t") != "" {
				text := []rune(strings.TrimLeft(row.text, " \t"))
				fl = append(fl, line([]Span{plain(ind + "      "), styled(string(pySlice(text, 0, 100)), "dim")}))
			}
		}
		return fl
	}
	n := len(frames)
	var body []DocItem
	if n <= opts.MaxFrames {
		for _, f := range frames {
			body = append(body, frame(f)...)
		}
	} else {
		headN := opts.MaxFrames / 2
		for _, f := range frames[:headN] {
			body = append(body, frame(f)...)
		}
		body = append(body, line([]Span{styled(ind+fmt.Sprintf("  ... %d more calls", n-opts.MaxFrames), "dim")}))
		for _, f := range frames[n-(opts.MaxFrames-headN):] {
			body = append(body, frame(f)...)
		}
	}
	return body
}

// aimed is a value shown, or what it designates when it is a pointer.
func aimed(sem *Item) *Item {
	for sem != nil {
		t := sem.First("target")
		if t == nil {
			break
		}
		sem = t.First("sem")
	}
	return sem
}

func numberOf(sem *Item, name string) string {
	if sem == nil {
		return ""
	}
	return val(sem.First(name))
}

// columnsOf gives the names of the attributes of the items of a list ( or a map ), when they are all objects of the same shape: drawn as a table.
func columnsOf(sem *Item) []string {
	var names []string
	rows, form := sem.Get("part"), numberOf(sem, "form")
	if len(rows) < 2 || (form != "list" && form != "map") {
		return nil
	}
	for _, r := range rows {
		var own []string
		if sub := aimed(r.First("sem")); sub != nil && len(sub.Get("cut")) == 0 {
			for _, q := range sub.Get("part") {
				own = append(own, val(q))
			}
		}
		if len(own) == 0 || slices.Contains(own, "") || val(r) != "" || (names != nil && !slices.Equal(names, own)) || val(r.First("type")) != val(rows[0].First("type")) {
			return nil
		}
		names = own
	}
	return names
}

// partsDoc is what a value shows of itself: each part with its name, its key or its rank, its text and type -- and, under it, its own parts
// ( its text goes when it is open: style `sum` ). One shown before is a reference to it ( styles `ref:N`, `id:N` ).
func partsDoc(sem *Item, depth int) []DocItem {
	type cell struct {
		text string
		at   *Item
		cut  bool
	}
	var out []DocItem
	if sem = aimed(sem); sem == nil {
		return nil
	}
	pad, ps, cols := spaces(2*depth), sem.Get("part"), columnsOf(sem)
	labels, first := make([]string, len(ps)), 0
	for i, p := range ps {
		if key := p.First("key"); key != nil {
			labels[i] = shownOf(key)
		} else if labels[i] = val(p); labels[i] == "" {
			labels[i] = fmt.Sprintf("[%d]", i)
		}
		first = max(first, runeLen(labels[i]))
	}
	cells, wide := make([][]cell, len(ps)), make([]int, len(cols))
	if len(cols) > 0 {
		for k, c := range cols {
			wide[k] = runeLen(c)
		}
		for i, p := range ps {
			for k, q := range aimed(p.First("sem")).Get("part") {
				c := cell{shownOf(q), aimed(q.First("sem")), false}
				if runeLen(c.text) > 40 {
					c.text, c.cut = string([]rune(c.text)[:39])+"…", true
				}
				cells[i] = append(cells[i], c)
				wide[k] = max(wide[k], runeLen(c.text))
			}
		}
		h := pad + spaces(first)
		for k, c := range cols {
			h += "  " + c + spaces(wide[k]-runeLen(c))
		}
		if ty := val(ps[0].First("type")); ty != "" {
			h += "  " + ty
		}
		out = append(out, line([]Span{styled(h, "dim")}))
	}
	for i, p := range ps {
		sub, key := aimed(p.First("sem")), p.First("key")
		labelStyle := "b"
		if n := numberOf(sub, "id"); n != "" {
			labelStyle = "id:" + n
		}
		head, own := []Span{plain(pad), styled(labels[i], labelStyle)}, partsDoc(sub, depth+1)
		if len(cols) > 0 {
			end := first - runeLen(labels[i])
			var more []DocItem // what the row does not say already
			for k, c := range cells[i] {
				style := ""
				if n := numberOf(c.at, "ref"); n != "" {
					style = "ref:" + n
				} else if n := numberOf(c.at, "id"); n != "" {
					style = "id:" + n
				}
				head = append(head, plain(spaces(end+2)), styled(c.text, style))
				end = wide[k] - runeLen(c.text)
				if c.cut || (c.at != nil && len(c.at.Get("part")) > 0) {
					more = append(more, own[k])
				}
			}
			own = more
		} else {
			if len(own) > 0 {
				head = append(head, styled(": "+shownOf(p), "sum"))
			} else if n := numberOf(sub, "ref"); n != "" {
				head = append(head, plain(": "), styled(shownOf(p), "ref:"+n))
			} else {
				head = append(head, plain(": "+shownOf(p)))
			}
			if ty := val(p.First("type")); ty != "" {
				head = append(head, styled("  "+ty, "dim"))
			}
		}
		var body []DocItem
		if key != nil {
			if inside := partsDoc(key.First("sem"), depth+2); len(inside) > 0 {
				body = append(body, fold([]Span{plain(pad + "  "), styled("key", "dim")}, inside, false))
			}
		}
		body = append(body, own...)
		if len(body) > 0 {
			out = append(out, fold(head, body, false))
		} else {
			out = append(out, line(head))
		}
	}
	for _, x := range sem.Get("cut") {
		out = append(out, line([]Span{styled(pad+"... "+val(x), "dim")}))
	}
	return out
}

// rawDoc is the data of a value as it is in memory: its type, its place, its number -- or its parts, its live variant, what it points at.
func rawDoc(it *Item, label string, depth int) []DocItem {
	pad := spaces(2 * depth)
	var meta []string
	if ty := val(it.First("type")); ty != "" {
		meta = append(meta, ty)
	}
	if bits := val(it.First("bits")); bits != "" {
		meta = append(meta, bits+" bits")
	}
	if off := val(it.First("offset")); off != "" {
		meta = append(meta, "@"+off)
	}
	head := []Span{plain(pad), styled(label, "b")}
	if len(meta) > 0 {
		head = append(head, styled("  "+strings.Join(meta, " · "), "dim"))
	}
	if value := val(it.First("value")); value != "" {
		head = append(head, plain(" = "+oneLine(value)))
	}
	var body []DocItem
	for _, x := range it.Get("part") {
		body = append(body, rawDoc(x, val(x), depth+1)...)
	}
	for _, x := range it.Get("variant") {
		body = append(body, rawDoc(x, "variant "+val(x), depth+1)...)
	}
	for _, t := range it.Get("target") {
		var sub []DocItem
		for i, x := range t.Get("item") {
			sub = append(sub, rawDoc(x, fmt.Sprintf("[%d]", i), depth+2)...)
		}
		for _, x := range t.Get("cut") {
			sub = append(sub, line([]Span{styled(pad+"    ... "+val(x), "dim")}))
		}
		th := []Span{plain(pad + "  "), styled("-> "+val(t), "dim")}
		if len(sub) > 0 {
			body = append(body, fold(th, sub, depth < 1))
		} else {
			body = append(body, line(th))
		}
	}
	for _, x := range it.Get("cut") {
		body = append(body, line([]Span{styled(pad+"  ... "+val(x), "dim")}))
	}
	if len(body) > 0 {
		return []DocItem{fold(head, body, depth < 2)}
	}
	return []DocItem{line(head)}
}

// infoDoc is one line: `a -> 12, b + 1 -> 42`, each value as wide as those of the lines before; the place and the hour at the right end.
func infoDoc(r *Record, opts *Opts) []DocItem {
	cols := opts.Columns
	if cols == nil {
		cols = &Columns{}
	}
	widths, args := cols.See(r), r.Get("arg")
	hour := val(r.First("time"))
	info := &Info{}
	for i, a := range args {
		shown := shownOf(a)
		if val(a) != "" {
			text := shown
			if text == "" {
				text = `""`
			}
			info.Left = append(info.Left, styled(strings.ReplaceAll(val(a), "\n", " ")+" -> ", "dim"), Span{Text: text, Style: "pop", Pop: len(info.Pops)})
			p := Pop{Title: val(a), Type: val(a.First("type")), Shown: val(a.First("sem")), Group: fmt.Sprintf("%s/%s/%d", hour, val(r.First("elapsed")), i)}
			if sem := a.First("sem"); sem != nil {
				p.Parts, p.Num = partsDoc(sem, 1), ""
				if at := aimed(sem); at != nil {
					p.Num = val(at.First("id"))
				}
			}
			if raw := a.First("raw"); raw != nil {
				p.Raw = rawDoc(raw, "", 0)
			}
			info.Pops = append(info.Pops, p)
		} else { // (a text written as it is)
			info.Left = append(info.Left, plain(shown))
		}
		if i+1 < len(args) {
			info.Left = append(info.Left, plain(","+spaces(1+max(0, widths[i]-runeLen(shown)))))
		}
	}
	if at := ParseAt(val(r.First("at"))); at != nil {
		info.Right = append(info.Right, Span{Text: where(at, opts), Link: at.link()})
	}
	if hour != "" {
		h := string(pySlice([]rune(hour[strings.LastIndexByte(hour, 'T')+1:]), 0, 12))
		if len(info.Right) > 0 {
			h = "  " + h
		}
		info.Right = append(info.Right, styled(h, "dim"))
	}
	whole := info.Left
	if len(info.Right) > 0 {
		room := opts.Width
		if room == 0 {
			room = opts.Window
		}
		whole = concat(concat(whole, plain(spaces(max(2, room-spansLen(info.Left)-spansLen(info.Right))))), info.Right...)
	}
	it := DocItem{Kind: KindInfo, Spans: whole, Info: info}
	if frames := r.Get("frame"); len(frames) > 1 {
		it.Children = framesDoc(frames, "", opts)
	}
	return []DocItem{it}
}

func errorDoc(r *Record, opts *Opts) []DocItem {
	sev := severity[r.Name]
	code, msg, ind := val(&r.Item), val(r.First("message")), spaces(opts.Indent)
	at, rows := ParseAt(val(r.First("at"))), sourceRows(&r.Item)
	var head []Span
	if at != nil {
		head = append(head, Span{Text: where(at, opts), Link: at.link()}, plain(": "))
	}
	head = append(head, styled(r.Name, sev))
	if code != "" {
		head = append(head, styled("["+code+"]", "dim"))
	}
	head = append(head, styled(": ", "b"))
	doc := wrap(head, msg, "b", opts, 4)
	first := doc[0]
	doc = doc[1:]
	if at != nil {
		doc = append(doc, excerpt(rows, at, 2, opts)...)
	}
	for _, n := range r.Get("note") {
		nat, nrows := ParseAt(val(n.First("at"))), sourceRows(n)
		here := nat != nil && at != nil && nat.Path == at.Path && nat.Line == at.Line && nat.EndLine == at.Line
		lines := wrap([]Span{plain(ind), styled("note", "info"), plain(": ")}, val(n), "dim", opts, opts.Indent+6)
		var tail []Span
		if here {
			tail = []Span{styled(fmt.Sprintf(" (column %d)", nat.Col), "dim")}
		} else if nat != nil {
			tail = []Span{styled(" (", "dim"), {Text: where(nat, opts), Link: nat.link()}, styled(")", "dim")}
		}
		if tail != nil {
			last := &lines[len(lines)-1]
			last.Spans = concat(last.Spans, tail...)
		}
		if nat != nil && !here { // (a note with an extract of its own folds in html: its line, then its extract)
			doc = append(doc, fold(lines[0].Spans, append(lines[1:], excerpt(nrows, nat, 2+opts.Indent, opts)...), true))
		} else {
			doc = append(doc, lines...)
		}
	}
	if h := r.First("help"); h != nil {
		doc = append(doc, wrap([]Span{plain(ind), styled("help", "ok"), plain(": ")}, val(h), "dim", opts, opts.Indent+6)...)
	}
	if frames := r.Get("frame"); len(frames) > 1 { // (one frame is the place already said)
		doc = append(doc, fold([]Span{plain(ind), styled("call stack (innermost first):", "dim")}, framesDoc(frames, ind, opts), false))
	}
	if len(doc) > 0 {
		return []DocItem{fold(first.Spans, doc, true)}
	}
	return []DocItem{first}
}

var (
	ratioRE   = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*/\s*(\d+(?:\.\d+)?)$`)
	percentRE = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*%$`)
	numberRE  = regexp.MustCompile(`^\d*\.?\d+$`)
)

// fraction reads `done`: `2/200`, `50%` or `0.3` -> 0..1.
func fraction(done string) (float64, bool) {
	done = strings.TrimSpace(done)
	var f float64
	if m := ratioRE.FindStringSubmatch(done); m != nil {
		num, _ := strconv.ParseFloat(m[1], 64)
		den, _ := strconv.ParseFloat(m[2], 64)
		if den == 0 {
			return 0, false
		}
		f = num / den
	} else if m := percentRE.FindStringSubmatch(done); m != nil {
		f, _ = strconv.ParseFloat(m[1], 64)
		f /= 100
	} else if numberRE.MatchString(done) {
		f, _ = strconv.ParseFloat(done, 64)
	} else {
		return 0, false
	}
	return math.Max(0, math.Min(1, f)), true
}

const barWidth = 20

func stepDoc(r *Record) []DocItem {
	done := strings.TrimSpace(val(r.First("done")))
	frac, hasFrac := 0.0, false
	if done != "" {
		frac, hasFrac = fraction(done)
	}
	spans := []Span{styled("step", "info")}
	if r.Value != "" {
		spans = append(spans, plain(": "), styled(r.Value, "b"))
	}
	if hasFrac {
		full := int(math.RoundToEven(frac * barWidth)) // (Python's round: half to even)
		spans = append(spans, plain("  ["), Span{Text: strings.Repeat("#", full) + strings.Repeat("-", barWidth-full), Style: "bar", Frac: frac}, plain("]"))
	}
	if done != "" {
		spans = append(spans, plain("  "+done))
	}
	var facts []string
	for _, f := range r.Fields {
		if f.Name == "done" || f.Name == "v" {
			continue
		}
		vals := make([]string, len(f.Items))
		for i, x := range f.Items {
			vals[i] = val(x)
		}
		facts = append(facts, f.Name+"="+strings.Join(vals, ", "))
	}
	if len(facts) > 0 {
		spans = append(spans, styled("  "+strings.Join(facts, "  "), "dim"))
	}
	return []DocItem{line(spans)}
}

func treeDoc(it *Item, name, tag string, depth int) []DocItem {
	lines := strings.Split(it.Value, "\n")
	head := []Span{plain(spaces(2 * depth)), styled(name, "b")}
	if tag != "" {
		head = append(head, styled("["+tag+"]", "dim"))
	}
	if lines[0] != "" {
		head = append(head, plain(": "+lines[0]))
	}
	pad := spaces(2 * (depth + 1))
	var children []DocItem
	for _, r := range lines[1:] {
		children = append(children, line([]Span{plain(pad + r)}))
	}
	for _, f := range it.Fields {
		for _, x := range f.Items {
			children = append(children, treeDoc(x, f.Name, "", depth+1)...)
		}
	}
	if len(children) > 0 {
		return []DocItem{fold(head, children, depth == 0)}
	}
	return []DocItem{line(head)}
}

// Layout draws one record as doc items. A nil opts means DefaultOpts().
func Layout(rec Record, opts *Opts) Doc {
	if opts == nil {
		opts = DefaultOpts()
	}
	if rec.IsRaw {
		return Doc{rawItem(rec.Raw)}
	}
	if _, ok := severity[rec.Name]; ok {
		return errorDoc(&rec, opts)
	}
	if rec.Name == "step" {
		return stepDoc(&rec)
	}
	if rec.Name == "info" {
		return infoDoc(&rec, opts)
	}
	if rec.Name == "stdout" && len(rec.Fields) == 0 {
		var doc Doc
		for _, l := range strings.Split(rec.Value, "\n") {
			doc = append(doc, rawItem(l))
		}
		return doc
	}
	return treeDoc(&rec.Item, rec.Name, rec.Tag, 0)
}

// ── serializers ──────────────────────────────────────────────────────────────

// quote is Python's urllib.parse.quote (safe="/").
func quote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// expand fills `{name}` in a template (`{{` and `}}` are literal braces; an unknown name stays as written).
func expand(tpl string, vars map[string]string) string {
	var b strings.Builder
	for i := 0; i < len(tpl); i++ {
		switch {
		case strings.HasPrefix(tpl[i:], "{{"):
			b.WriteByte('{')
			i++
		case strings.HasPrefix(tpl[i:], "}}"):
			b.WriteByte('}')
			i++
		case tpl[i] == '{':
			end := strings.IndexByte(tpl[i:], '}')
			if end < 0 {
				b.WriteByte('{')
			} else if v, ok := vars[tpl[i+1:i+end]]; ok {
				b.WriteString(v)
				i += end
			} else {
				b.WriteByte('{')
			}
		default:
			b.WriteByte(tpl[i])
		}
	}
	return b.String()
}

func linkURI(link string, opts *Opts) string {
	m := atRE.FindStringSubmatch(link)
	if m == nil {
		return link
	}
	p := m[1]
	abs := p
	if !strings.HasPrefix(p, "/") {
		cwd := opts.Cwd
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		abs = path.Join(cwd, p)
	}
	host := opts.Host
	if host == "" {
		host, _ = os.Hostname()
	}
	tpl := opts.Link
	if tpl == "" {
		tpl = "file://{host}{abs}"
	}
	return expand(tpl, map[string]string{"abs": quote(abs), "path": p, "line": m[2], "col": m[3], "host": host})
}

// merge joins neighbouring spans of the same style and link (a bar or a pop never merges) and drops the empty ones.
func merge(spans []Span) []Span {
	var out []Span
	for _, s := range spans {
		if n := len(out); n > 0 && out[n-1].Style == s.Style && out[n-1].Link == s.Link && s.Style != "bar" && s.Style != "pop" {
			out[n-1].Text += s.Text
		} else if s.Text != "" {
			out = append(out, s)
		}
	}
	return out
}

// flat turns folds into their summary line followed by what is under them.
func flat(doc []DocItem, out []DocItem) []DocItem {
	for _, it := range doc {
		if it.Kind == KindFold || it.Kind == KindInfo {
			out = append(out, line(it.Spans))
			out = flat(it.Children, out)
		} else {
			out = append(out, it)
		}
	}
	return out
}

func spanText(s Span, opts *Opts) string {
	text := s.Text
	code, ok := styleCode[s.Style]
	if s.Link != "" { // (a position is underlined)
		if ok {
			code += ";4"
		} else {
			code, ok = "4", true
		}
	}
	if ok && opts.Color {
		text = "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	if opts.Links && s.Link != "" {
		text = "\x1b]8;;" + linkURI(s.Link, opts) + "\x1b\\" + text + "\x1b]8;;\x1b\\"
	}
	return text
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func spanHTML(s Span, opts *Opts) string {
	if s.Style == "bar" {
		return `<progress class="bar" value="` + strconv.FormatFloat(s.Frac, 'f', 3, 64) + `" max="1" title="` + htmlEscaper.Replace(s.Text) + `"></progress>`
	}
	h := htmlEscaper.Replace(s.Text)
	if n, ok := strings.CutPrefix(s.Style, "ref:"); ok { // (a click goes to the value shown before)
		h = `<button class="ref" type="button" onclick="let d=this.closest('.panel').querySelector('[data-id=&quot;` + htmlEscaper.Replace(n) + `&quot;]');if(d){for(let e=d;e=e.parentElement.closest('.sem details.cfold');)e.open=true;d.scrollIntoView({block:'nearest'});d.classList.add('hit');setTimeout(()=>d.classList.remove('hit'),900)}">` + h + `</button>`
	} else if n, ok := strings.CutPrefix(s.Style, "id:"); ok {
		h = `<span class="s-b" data-id="` + htmlEscaper.Replace(n) + `">` + h + `</span>`
	} else if s.Style != "" && s.Style != "pop" {
		h = `<span class="s-` + s.Style + `">` + h + `</span>`
	}
	if s.Link != "" {
		href := ""
		if opts.Link != "" {
			href = ` href="` + htmlEscaper.Replace(linkURI(s.Link, opts)) + `"`
		}
		h = `<a class="at" data-at="` + htmlEscaper.Replace(s.Link) + `"` + href + `>` + h + `</a>`
	}
	return h
}

func spansHTML(spans []Span, opts *Opts) string {
	var b strings.Builder
	for _, s := range merge(spans) {
		b.WriteString(spanHTML(s, opts))
	}
	return b.String()
}

const closeHTML = `<button class="close" type="button" title="close" onclick="this.closest('details').open=false">&#215;</button>`

const stackHTML = `<svg class="ico" viewBox="0 0 16 16" role="img" aria-label="call stack"><path d="M3.2 5.2A5.5 5.5 0 1 1 2.5 8M3 2.2v3.2h3.2M8 5v3.2l2.2 1.4"/></svg>`

// infoHTML draws the values (a click opens the panel of one, another closes it, as its cross does), then what stays at the right.
func infoHTML(it DocItem, opts *Opts, b *strings.Builder) {
	esc := htmlEscaper.Replace
	open := func(what, title string) {
		b.WriteString(`<details class="pop"><summary>` + what + `</summary><div class="panel"><div class="title">` + closeHTML + title + `</div>`)
	}
	b.WriteString(`<div class="l info"><span class="vals">`)
	for _, s := range merge(it.Info.Left) {
		if s.Style != "pop" {
			b.WriteString(spanHTML(s, opts))
			continue
		}
		p := it.Info.Pops[s.Pop]
		id := ""
		if p.Num != "" {
			id = ` data-id="` + esc(p.Num) + `"`
		}
		open(esc(s.Text), `<b`+id+`>`+esc(p.Title)+`</b> <span class="s-dim">`+esc(p.Type)+`</span>`)
		if len(p.Raw) > 0 {
			tab := `<label><input type="radio" name="` + esc(p.Group) + `"`
			b.WriteString(`<div class="tabs">` + tab + ` checked>sem</label>` + tab + `>raw</label></div>`)
		}
		text := ""
		if len(p.Parts) == 0 {
			text = esc(p.Shown)
		}
		b.WriteString(`<div class="view sem">` + text)
		htmlItems(p.Parts, opts, b)
		b.WriteString(`</div>`)
		if len(p.Raw) > 0 {
			b.WriteString(`<div class="view data">`)
			htmlItems(p.Raw, opts, b)
			b.WriteString(`</div>`)
		}
		b.WriteString(`</div></details>`)
	}
	b.WriteString(`</span><span class="right">`)
	if len(it.Children) > 0 {
		open(stackHTML, "<b>call stack</b>")
		htmlItems(it.Children, opts, b)
		b.WriteString(`</div></details>  `)
	}
	b.WriteString(spansHTML(it.Info.Right, opts) + `</span></div>`)
}

func htmlItems(doc []DocItem, opts *Opts, b *strings.Builder) {
	for _, it := range doc {
		switch it.Kind {
		case KindLine:
			b.WriteString(`<div class="l">` + spansHTML(it.Spans, opts) + `</div>`)
		case KindRaw:
			b.WriteString(`<div class="l raw">` + htmlEscaper.Replace(it.Text) + `</div>`)
		case KindInfo:
			infoHTML(it, opts, b)
		default:
			open := ""
			if it.Open {
				open = " open"
			}
			b.WriteString(`<details class="cfold"` + open + `><summary class="l">` + spansHTML(it.Spans, opts) + `</summary>`)
			htmlItems(it.Children, opts, b)
			b.WriteString(`</details>`)
		}
	}
}

// CSS styles the html medium.
const CSS = `.chan { font: 13px/1.3 ui-monospace, Menlo, monospace; padding-left: 1.6ch; }
.chan details, .chan summary, .chan .l { margin: 0; padding: 0; border: 0; border-radius: 0; background: none; box-shadow: none; color: inherit; }
.chan .l { white-space: pre; } .chan .raw { opacity: .85; }
.chan details.cfold > summary { cursor: pointer; list-style: none; position: relative; } .chan details.cfold > summary::-webkit-details-marker { display: none; }
.chan details.cfold > summary::before { content: "\25B8"; position: absolute; left: -1.5ch; opacity: .45; font-size: .85em; }
.chan details.cfold[open] > summary::before { content: "\25BE"; }
.chan .s-b { font-weight: 700; } .chan .s-dim { opacity: .55; } .chan .s-err, .chan .s-caret { color: #e5584a; font-weight: 700; }
.chan .s-warn { color: #d9a400; font-weight: 700; } .chan .s-info { color: #2aa6c4; font-weight: 700; } .chan .s-ok { color: #3aa86a; font-weight: 700; }
.chan a.at { color: inherit; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; } .chan a.at:hover { text-decoration-thickness: 2px; } .chan progress.bar { width: 14ch; height: .8em; vertical-align: baseline; }
.chan .info { display: flex; justify-content: space-between; gap: 2ch; } .chan .info .right { flex: none; opacity: .8; } .chan .info .vals { min-width: 0; white-space: pre-wrap; }
.chan details.pop { display: inline-block; position: relative; } .chan details.pop > summary { cursor: pointer; list-style: none; border-radius: 3px; background: #8882; } .chan details.pop > summary::-webkit-details-marker { display: none; }
.chan details.pop > summary:hover, .chan details.pop[open] > summary { background: #8885; }
.chan .panel { position: absolute; z-index: 20; left: 0; top: 1.5em; min-width: 36ch; max-width: 100ch; max-height: 60vh; overflow: auto; resize: both; white-space: pre; padding: 6px 12px 10px; color: CanvasText; background: Canvas; border: 1px solid #8888; border-radius: 6px; box-shadow: 0 6px 24px #0006; }
.chan .right .panel { left: auto; right: 0; } .chan .panel .title { padding: 0 3ch 4px 0; } .chan .panel .close { position: absolute; top: 3px; right: 4px; padding: 0 6px; border: 0; background: none; color: inherit; font: inherit; font-size: 1.3em; line-height: 1; opacity: .6; cursor: pointer; } .chan .panel .close:hover { opacity: 1; }
.chan .ico { width: 1.1em; height: 1.1em; vertical-align: -.2em; margin: 0 3px; fill: none; stroke: currentColor; stroke-width: 1.4; stroke-linecap: round; stroke-linejoin: round; } .chan .tabs { border-bottom: 1px solid #8885; margin-bottom: 6px; }
.chan .tabs label { display: inline-block; padding: 0 1ch; cursor: pointer; opacity: .6; } .chan .tabs input { position: absolute; opacity: 0; } .chan .tabs label:has(input:checked) { opacity: 1; border-bottom: 2px solid; } .chan .tabs label:has(input:focus-visible) { outline: 1px solid; }
.chan .panel .data { display: none; padding-left: 1.6ch; } .chan .panel:has(label:last-child input:checked) .data { display: block; } .chan .panel:has(label:last-child input:checked) .sem { display: none; }
.chan details.cfold[open] > summary .s-sum { display: none; } .chan .ref { padding: 0; border: 0; background: none; color: #2aa6c4; font: inherit; cursor: pointer; } .chan .ref:hover { text-decoration: underline; } .chan .hit { outline: 2px solid #2aa6c4; outline-offset: 2px; }
`

// Render serializes a doc. Medium "text": plain, or with opts.Color / opts.Links ANSI and OSC 8; folds are flattened (no final
// newline). Medium "html": a `<div class="chan">`.
func Render(doc Doc, medium string, opts *Opts) string {
	if opts == nil {
		opts = DefaultOpts()
	}
	if medium == MediumHTML {
		var b strings.Builder
		b.WriteString(`<div class="chan">`)
		htmlItems(doc, opts, &b)
		b.WriteString(`</div>`)
		return b.String()
	}
	var lines []string
	for _, it := range flat(doc, nil) {
		if it.Kind == KindRaw {
			lines = append(lines, it.Text)
			continue
		}
		var b strings.Builder
		for _, s := range merge(it.Spans) {
			b.WriteString(spanText(s, opts))
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

// RenderRecords lays out and serializes records.
func RenderRecords(records []Record, medium string, opts *Opts) string {
	if opts == nil {
		opts = DefaultOpts()
	}
	if opts.Columns != nil { // (all of them first: the widest is known from the first line on)
		for i := range records {
			opts.Columns.See(&records[i])
		}
	}
	var doc Doc
	for _, r := range records {
		doc = append(doc, Layout(r, opts)...)
	}
	return Render(doc, medium, opts)
}

// RenderText parses chan text and draws it.
func RenderText(text, medium string, opts *Opts) string {
	return RenderRecords(Parse(text), medium, opts)
}

// RenderLines draws lines (with or without their "\n"); write gets each drawn piece. What is not chan is passed through in order.
func RenderLines(lines []string, write func(string), medium string, opts *Opts) {
	var p Parser
	for _, l := range lines {
		renderEmit(p.Feed(l), write, medium, opts)
	}
	renderEmit(p.Flush(), write, medium, opts)
}

// RenderStream is RenderLines on a reader, drawing each record as soon as it is complete.
func RenderStream(r io.Reader, write func(string), medium string, opts *Opts) error {
	var p Parser
	br := bufio.NewReader(r)
	for {
		l, err := br.ReadString('\n')
		if l != "" {
			renderEmit(p.Feed(l), write, medium, opts)
		}
		if err != nil {
			renderEmit(p.Flush(), write, medium, opts)
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func renderEmit(records []Record, write func(string), medium string, opts *Opts) {
	for _, r := range records {
		write(RenderRecords([]Record{r}, medium, opts) + "\n")
	}
}
