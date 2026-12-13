// Package chanlib is the Go port of chan: a line-prefixed channel (`name | value`), readable raw. See ../SPEC.md.
//
// (The package cannot be called `chan`: it is a Go keyword. The module is `chan`, the package is `chanlib`.)
//
// A record is a tree. Every field name is a list of items; the names keep the order of their first appearance.
package chanlib

import (
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Column is where the encoder puts the `|` (the parser accepts any column).
const Column = 14

// Item is a value (text, "" when there is none) and the fields written under it.
type Item struct {
	Value  string
	Fields []Field
}

// Field is every item written under one name, in order.
type Field struct {
	Name  string
	Items []*Item
}

// Record is a root line and what is indented under it, or a raw line (IsRaw: only Raw is set).
type Record struct {
	Item
	Name  string
	Tag   string
	Raw   string
	IsRaw bool
}

// Get returns the items written under name (nil when there are none).
func (it *Item) Get(name string) []*Item {
	for i := range it.Fields {
		if it.Fields[i].Name == name {
			return it.Fields[i].Items
		}
	}
	return nil
}

// First returns the first item written under name, or nil.
func (it *Item) First(name string) *Item {
	if xs := it.Get(name); len(xs) > 0 {
		return xs[0]
	}
	return nil
}

// Add appends a child item under name (a new name goes last).
func (it *Item) Add(name string, child *Item) {
	for i := range it.Fields {
		if it.Fields[i].Name == name {
			it.Fields[i].Items = append(it.Fields[i].Items, child)
			return
		}
	}
	it.Fields = append(it.Fields, Field{Name: name, Items: []*Item{child}})
}

var (
	preludeRE = regexp.MustCompile(`^( *)([A-Za-z_][A-Za-z0-9_.\-]*)(?:\[([^\]|]*)\])?[ ]*\|(.*)$`)
	contRE    = regexp.MustCompile(`^( *)\.\.\.[ ]*\|(.*)$`)
)

type lineKind int

const (
	lineBlank lineKind = iota
	lineRaw
	lineCont
	lineRow
)

type splitLine struct {
	kind      lineKind
	depth     int
	name, tag string
	value     string
	hasValue  bool
}

// isBlank is Python's `line.strip() == ""`.
func isBlank(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) && !(r >= 0x1c && r <= 0x1f) {
			return false
		}
	}
	return true
}

func split(line string) splitLine {
	if isBlank(line) {
		return splitLine{kind: lineBlank}
	}
	if m := contRE.FindStringSubmatch(line); m != nil {
		return splitLine{kind: lineCont, value: strings.TrimPrefix(m[2], " ")}
	}
	if m := preludeRE.FindStringSubmatch(line); m != nil {
		rest := m[4]
		if rest != "" && rest[0] != ' ' {
			return splitLine{kind: lineRaw} // `name |x`: the bar must be followed by a space or the end of the line
		}
		rest = strings.TrimPrefix(rest, " ")
		return splitLine{kind: lineRow, depth: len(m[1]), name: m[2], tag: m[3], value: rest, hasValue: rest != ""}
	}
	return splitLine{kind: lineRaw}
}

type stackEntry struct {
	depth int
	item  *Item
}

// Parser is incremental: Feed returns the records that are now complete (a root line ends the previous record).
type Parser struct {
	cur   *Record      // the record being built
	stack []stackEntry // from the record down to the last row
}

// Feed reads one line (a trailing "\n" is dropped).
func (p *Parser) Feed(line string) []Record {
	line = strings.TrimRight(line, "\n")
	s := split(line)
	var out []Record
	switch s.kind {
	case lineBlank:
	case lineRaw:
		out = append(out, p.Flush()...)
		out = append(out, Record{IsRaw: true, Raw: line})
	case lineCont:
		if len(p.stack) > 0 {
			it := p.stack[len(p.stack)-1].item
			it.Value += "\n" + s.value
		} else {
			out = append(out, Record{IsRaw: true, Raw: line})
		}
	case lineRow:
		if s.depth == 0 || len(p.stack) == 0 {
			out = append(out, p.Flush()...)
			p.cur = &Record{Name: s.name, Tag: s.tag, Item: Item{Value: s.value}}
			p.stack = []stackEntry{{0, &p.cur.Item}}
		} else {
			for len(p.stack) > 1 && p.stack[len(p.stack)-1].depth >= s.depth {
				p.stack = p.stack[:len(p.stack)-1]
			}
			item := &Item{Value: s.value}
			p.stack[len(p.stack)-1].item.Add(s.name, item)
			p.stack = append(p.stack, stackEntry{s.depth, item})
		}
	}
	return out
}

// Flush ends the record being built, if any.
func (p *Parser) Flush() []Record {
	var out []Record
	if p.cur != nil {
		out = []Record{*p.cur}
	}
	p.cur, p.stack = nil, nil
	return out
}

// Parse reads a whole text.
func Parse(text string) []Record {
	var p Parser
	var out []Record
	for _, line := range strings.Split(text, "\n") {
		out = append(out, p.Feed(line)...)
	}
	return append(out, p.Flush()...)
}

// ljust pads with spaces up to n code points.
func ljust(s string, n int) string {
	if k := utf8.RuneCountInString(s); k < n {
		return s + strings.Repeat(" ", n-k)
	}
	return s
}

// appendRows writes a row and its continuation lines (one per extra line of the value).
func appendRows(out []string, depth int, name, tag, value string) []string {
	pad := strings.Repeat(" ", depth) + name
	if tag != "" {
		pad += "[" + tag + "]"
	}
	lines := strings.Split(value, "\n")
	out = append(out, ljust(pad, Column)+" |"+valuePart(lines[0]))
	for _, l := range lines[1:] {
		out = append(out, ljust(strings.Repeat(" ", depth)+"...", Column)+" |"+valuePart(l))
	}
	return out
}

func valuePart(s string) string {
	if s == "" {
		return ""
	}
	return " " + s
}

func appendItem(out []string, depth int, name, tag string, it *Item) []string {
	out = appendRows(out, depth, name, tag, it.Value)
	for _, f := range it.Fields {
		for _, x := range f.Items {
			out = appendItem(out, depth+1, f.Name, "", x)
		}
	}
	return out
}

func appendRecord(out []string, r *Record) []string {
	if r.IsRaw {
		return append(out, r.Raw)
	}
	return appendItem(out, 0, r.Name, r.Tag, &r.Item)
}

// Encode writes records as chan text (lines joined by "\n", no final newline).
func Encode(records []Record) string {
	var out []string
	for i := range records {
		out = appendRecord(out, &records[i])
	}
	return strings.Join(out, "\n")
}

// Writer emits rows to an io.Writer, one line each ending in "\n". The first write error is kept and stops later writes.
type Writer struct {
	w   io.Writer
	err error
}

func NewWriter(w io.Writer) *Writer { return &Writer{w: w} }

func (w *Writer) lines(ls []string) {
	for _, l := range ls {
		if w.err == nil {
			_, w.err = io.WriteString(w.w, l+"\n")
		}
	}
}

// Row writes one row at the given depth; a value with several lines gets `...` continuations.
func (w *Writer) Row(depth int, name, value string) { w.RowTag(depth, name, "", value) }

// RowTag is Row with a tag (`error[n3]`).
func (w *Writer) RowTag(depth int, name, tag, value string) {
	w.lines(appendRows(nil, depth, name, tag, value))
}

// Raw writes a line that is not in the format.
func (w *Writer) Raw(line string) { w.lines([]string{line}) }

// Record writes a whole record (rows, nested fields) or a raw line.
func (w *Writer) Record(r Record) { w.lines(appendRecord(nil, &r)) }

// Err is the first write error, if any.
func (w *Writer) Err() error { return w.err }
