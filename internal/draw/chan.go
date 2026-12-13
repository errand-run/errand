// chan on the terminal ( ADR 0051 ): what a run writes as `name | value` lines is drawn by chan's own renderer, copied
// in internal/chanlib; every other byte goes to the gutter as it came. A run's output is a stream: what may be a row is
// held until its line is whole, a record until what follows it says it is complete -- or until the run has been quiet
// for a moment, so that nothing is held while it computes.

package draw

import (
	"bytes"
	"regexp"
	"time"

	"github.com/errand-run/errand/internal/chanlib"
	"github.com/errand-run/errand/internal/kit"
)

const chanQuiet = 200 * time.Millisecond

// what the start of a row, or of a continuation, looks like before its line is whole
var chanStart = regexp.MustCompile(`^ *(\.{1,3}|[A-Za-z_][A-Za-z0-9_.\-]*(\[[^\]|]*\]?)?)? *(\|.*)?$`)

type chanStream struct {
	held    []byte         // the start of a line that may be a row
	through bool           // the current line is not one: its bytes go on as they come
	parser  chanlib.Parser // the record being read
	open    bool           // there is one
	blanks  int            // the blank lines that came while it was open: its own if it goes on, the run's if not
}

// chanDraw: the records of a run's two streams, drawn into the gutter
type chanDraw struct {
	g       *gutter
	opts    func() *chanlib.Opts
	here    func(path string) bool // whether a file a record names is on this machine
	streams map[byte]*chanStream
}

func newChanDraw(g *gutter, opts func() *chanlib.Opts) *chanDraw {
	return &chanDraw{g: g, opts: opts, streams: map[byte]*chanStream{kit.OUT: {}, kit.ERR: {}}}
}

func (c *chanDraw) write(kind byte, data []byte) {
	other := byte(kit.OUT)
	if kind == kit.OUT {
		other = kit.ERR
	}
	c.settle(other) // what was said first is drawn first
	s := c.streams[kind]
	for len(data) > 0 {
		if s.through {
			i := bytes.IndexAny(data, "\r\n")
			if i < 0 {
				c.g.write(kind, data)
				return
			}
			c.g.write(kind, data[:i+1])
			s.through, data = false, data[i+1:]
			continue
		}
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			s.held = append(s.held, data...)
			// ( a carriage return inside: a line redrawn, never a row; at its end, it may be that of `\r\n` )
			cr := bytes.IndexByte(s.held, '\r')
			if (cr >= 0 && cr < len(s.held)-1) || !chanStart.Match(bytes.TrimSuffix(s.held, []byte("\r"))) {
				c.pass(kind)
			}
			return
		}
		line := append(s.held, data[:i]...)
		s.held, data = nil, data[i+1:]
		c.line(kind, string(bytes.TrimSuffix(line, []byte("\r"))))
	}
}

// pass: what is held is not a row: it goes as it came, and the rest of its line after it
func (c *chanDraw) pass(kind byte) {
	s := c.streams[kind]
	held := s.held
	s.held = nil
	c.end(kind)
	s.through = true
	c.g.write(kind, held)
	if n := len(held); n > 0 && (held[n-1] == '\r' || held[n-1] == '\n') {
		s.through = false
	}
}

// line: one whole line
func (c *chanDraw) line(kind byte, line string) {
	s := c.streams[kind]
	indented := len(line) > 0 && line[0] == ' '
	if len(bytes.TrimSpace([]byte(line))) == 0 {
		if s.open {
			s.blanks++
		} else {
			c.g.write(kind, []byte(line+"\n"))
		}
		return
	}
	var probe chanlib.Parser
	raw := probe.Feed(line)
	isRaw := len(raw) > 0 && raw[0].IsRaw
	cont := isRaw && s.open && contLine.MatchString(line)
	// ( an indented row or a continuation with nothing open: the rest of a record already drawn, shown as written )
	if (isRaw && !cont) || (indented && !s.open) {
		c.end(kind)
		c.g.write(kind, []byte(line+"\n"))
		return
	}
	for _, rec := range s.parser.Feed(line) { // the record before, complete when a new one begins
		c.draw(kind, rec)
		c.blanks(kind)
	}
	s.open, s.blanks = true, 0
}

var contLine = regexp.MustCompile(`^ *\.\.\. *\|( |$)`)

func (c *chanDraw) blanks(kind byte) {
	s := c.streams[kind]
	for ; s.blanks > 0; s.blanks-- {
		c.g.write(kind, []byte("\n"))
	}
}

func (c *chanDraw) draw(kind byte, rec chanlib.Record) {
	opts := c.opts()
	doc := chanlib.Layout(rec, opts)
	if opts.Links {
		unlink(doc, c.here)
	}
	c.g.write(kind, []byte(chanlib.Render(doc, chanlib.MediumText, opts)+"\n"))
}

// unlink: a position is a link only when its file is here -- a terminal opens what it is given without asking
func unlink(doc []chanlib.DocItem, here func(path string) bool) {
	for i := range doc {
		for j := range doc[i].Spans {
			if at := chanlib.ParseAt(doc[i].Spans[j].Link); at != nil && !here(at.Path) {
				doc[i].Spans[j].Link = ""
			}
		}
		unlink(doc[i].Children, here)
	}
}

// end: the record being read is complete
func (c *chanDraw) end(kind byte) {
	s := c.streams[kind]
	if !s.open {
		return
	}
	for _, rec := range s.parser.Flush() {
		c.draw(kind, rec)
	}
	s.open = false
	c.blanks(kind)
}

// settle: nothing of a stream is held any longer
func (c *chanDraw) settle(kind byte) {
	s := c.streams[kind]
	if len(s.held) > 0 {
		c.pass(kind)
		return
	}
	c.end(kind)
}

func (c *chanDraw) settleAll() {
	c.settle(kit.OUT)
	c.settle(kit.ERR)
	for _, s := range c.streams {
		s.through = false
	}
}

// waiting: whether something is held
func (c *chanDraw) waiting() bool {
	for _, s := range c.streams {
		if s.open || len(s.held) > 0 {
			return true
		}
	}
	return false
}
