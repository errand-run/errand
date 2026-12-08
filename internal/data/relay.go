package data

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

// What the machine that follows a run does for it, when the machine it runs on has no way to its data: this side is
// the laptop, most often, and goes to sleep -- the run's agent holds the transfer, and takes it up again when the
// laptop is back ( a new request, answered from where the parts stopped ).

// Relay: a request of a run followed from this machine, which `where` ( reached by `l` ) has no way to
func Relay(t *reach.Term, l *reach.Link, where string, w download.Want) {
	if strings.HasPrefix(w.URL, "errand://") {
		relayData(t, l, where, w)
		return
	}
	relayURL(t, l, where, w)
}

// relayData: the way this machine knows to the source's machine, offered; tried from over there first, else this
// machine passes on what is asked of the source and what it answers
func relayData(t *reach.Term, l *reach.Link, where string, w download.Want) {
	a, err := Parse(w.URL)
	if err != nil {
		return
	}
	route, here := a.Route()
	if route == nil && !here {
		t.Sayf("  %s: neither %s nor this machine knows %s ( `errand machines` )", w.Name, where, a.Machine)
		return
	}
	c := l.Open(map[string]any{"op": "data_via", "id": w.ID, "spec": route, "who": reach.HereName()})
	defer c.Close()
	if _, err := c.Reply(); err != nil {
		return // answered meanwhile, or given up
	}
	var src Protocol
	source := func() (Protocol, error) {
		if src != nil {
			return src, nil
		}
		if here {
			src = LocalSource{Path: a.Local()}
			return src, nil
		}
		ln, err := reach.LinkTo(t, route)
		if err != nil {
			return nil, err
		}
		src = LinkSource{L: ln, Path: a.Path}
		return src, nil
	}
	told := false
	for {
		kind, payload, err := c.Recv()
		if err != nil {
			return
		}
		if kind != kit.OUT {
			continue
		}
		msg, _ := heard(payload)
		if msg == nil {
			continue
		}
		switch {
		case msg["over"] != nil:
			return
		case msg["look"] != nil:
			s, err := source()
			var m *Manifest
			if err == nil {
				hashed, _ := msg["hashed"].(bool)
				m, err = s.Look(hashed)
			}
			if err != nil {
				_ = c.Send(kit.IN, said(map[string]any{"error": err.Error()}))
				continue
			}
			if !told && m.SHA256 != "" {
				told = true
				t.Sayf("  %s: %s has no way to %s -- passed on through %s ( %s )", w.Name, where, a.Machine, reach.HereName(), human(m.Size))
			}
			_ = c.Send(kit.IN, said(map[string]any{"manifest": m}))
		case msg["read"] != nil:
			var f FileEntry
			_ = reach.DecodeInto(msg["read"], &f)
			s, err := source()
			stable := false
			if err == nil {
				stable, err = s.Read(f, int64(kit.Num(msg["offset"], 0)), func(b []byte) error {
					return c.Send(kit.IN, append([]byte{'C'}, b...))
				})
			}
			if err != nil {
				_ = c.Send(kit.IN, said(map[string]any{"error": err.Error()}))
				continue
			}
			_ = c.Send(kit.IN, said(map[string]any{"end": true, "stable": stable}))
		}
	}
}

func human(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.0f kB", float64(n)/1e3)
}

// relayURL: the file fetched here, kept in this machine's copies too, and sent into the copies over there with the
// answer the run waits for
func relayURL(t *reach.Term, l *reach.Link, where string, w download.Want) {
	t.Sayf("  %s: %s has no way to %s -- downloading it here", w.Name, where, w.URL)
	a, _ := Parse(w.URL)
	d := Dir()
	sha, why := "", ""
	if p := haveCopy(w.SHA256, w.Name); p != "" {
		sha = w.SHA256
	} else if k := known(a); w.SHA256 == "" && k != nil && k.Name == w.Name {
		sha = k.SHA256
	} else if unlock, err := download.LockURL(d, w.URL); err != nil {
		why = err.Error()
	} else {
		sha, err = download.FetchURL(w.URL, d, w.Name, w.SHA256, t.Environ, nil) // by the way out of whoever typed the command
		unlock()
		if err != nil {
			why = "not from " + where + ", nor from the machine that follows the run ( " + err.Error() + " )"
		} else {
			size := int64(0)
			if st, err := os.Stat(filepath.Join(d, sha, w.Name)); err == nil {
				size = st.Size()
			}
			noteMade(sha, w.Name, size)
			remember(a, Known{SHA256: sha, Kind: "file", Name: w.Name, Size: size})
		}
	}
	keys := []string{}
	if sha != "" {
		keys = []string{sha + "/" + w.Name}
	} else {
		t.Sayf("  %s: %s", w.Name, why)
	}
	if err := filesync.SendFiles(l, d, w.Dir, keys, w.Answer, download.AnswerBody(sha, why)); err != nil {
		t.Sayf("  %s: could not be sent to %s: %v", w.Name, where, err)
	}
}
