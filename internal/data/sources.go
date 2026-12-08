package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

// On the wire ( ADR 0006's frames ): `J` and a message, or `C` and a block of a file. A file is read from an offset;
// its end says whether its source's agent found it as it was when it began ( size and mtime ).

func said(v any) []byte {
	b, _ := json.Marshal(v)
	return append([]byte{'J'}, b...)
}

func heard(payload []byte) (map[string]any, []byte) {
	if len(payload) == 0 {
		return map[string]any{}, nil
	}
	if payload[0] == 'C' {
		return nil, payload[1:]
	}
	msg := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(payload[1:]))
	dec.UseNumber() // ( an mtime in nanoseconds is past what a float holds exactly )
	_ = dec.Decode(&msg)
	return msg, nil
}

func manifestFrom(v any) (*Manifest, error) {
	var m Manifest
	if err := reach.DecodeInto(v, &m); err != nil || m.Kind == "" {
		return nil, fmt.Errorf("a manifest that cannot be read")
	}
	return &m, nil
}

// ── the source's side: what its agent serves ─────────────────────────────────

// ServeLook: `data_look { path, hashed, of_copy }` -> what the path holds here. `of_copy`: a path of a project's copy,
// as its root is said ( from errand's home there when it is not absolute: an image carried from its builder )
func ServeLook(req map[string]any, f *reach.FarChan) {
	path := servedPath(req)
	if !filepath.IsAbs(path) {
		f.Fail("%s: an absolute path", path)
		return
	}
	var m *Manifest
	var err error
	if hashed, _ := req["hashed"].(bool); hashed {
		m, err = LookHashed(path)
	} else {
		m, err = LookPath(path, false)
	}
	if err != nil {
		f.Fail("%v", err)
		return
	}
	f.Reply(map[string]any{"ok": true, "manifest": m})
}

// ServeRead: `data_read { path, key, offset, size, mtime_ns }` -> its blocks from the offset, then whether it was the
// same at the end as when it began, and as the manifest said
func ServeRead(req map[string]any, f *reach.FarChan) {
	var fe FileEntry
	_ = reach.DecodeInto(req["file"], &fe)
	f.Reply(map[string]any{"ok": true})
	stable, err := readFile(servedPath(req), fe, int64(kit.Num(req["offset"], 0)), func(b []byte) error {
		f.Out(kit.OUT, append([]byte{'C'}, b...))
		select {
		case <-f.Gone:
			return errors.New("whoever asked went")
		default:
		}
		return nil
	})
	if err != nil {
		f.Out(kit.OUT, said(map[string]any{"error": err.Error()}))
		return
	}
	f.Out(kit.OUT, said(map[string]any{"end": true, "stable": stable}))
}

func servedPath(req map[string]any) string {
	if of, _ := req["of_copy"].(bool); of {
		return reach.CopyRoot(kit.Text(req["path"]))
	}
	return localPath(kit.Text(req["path"]))
}

// readFile: a file of what `root` holds, from `offset` -> whether it was as `fe` says before and after
func readFile(root string, fe FileEntry, offset int64, write func([]byte) error) (bool, error) {
	p := root
	if fe.Key != "" {
		p = filepath.Join(root, filepath.FromSlash(fe.Key))
	}
	same := func() bool {
		st, err := os.Stat(p)
		return err == nil && st.Size() == fe.Size && st.ModTime().UnixNano() == fe.Mtime
	}
	if !same() {
		return false, nil
	}
	in, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer in.Close()
	if _, err := in.Seek(offset, io.SeekStart); err != nil {
		return false, err
	}
	buf := make([]byte, block)
	for {
		n, err := in.Read(buf)
		if n > 0 {
			if werr := write(append([]byte(nil), buf[:n]...)); werr != nil {
				return false, werr
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
	}
	return same(), nil
}

// ── ways to a source ─────────────────────────────────────────────────────────

// LocalSource: a path of this machine ( tests; and an address of this machine, when it is copied rather than seen )
type LocalSource struct{ Path string }

func (s LocalSource) Look(hashed bool) (*Manifest, error) { return LookPath(s.Path, hashed) }
func (s LocalSource) Read(f FileEntry, offset int64, write func([]byte) error) (bool, error) {
	return readFile(s.Path, f, offset, write)
}
func (s LocalSource) Close() {}

// LinkSource: a path on the machine an agent's link leads to ( `OfCopy`: of a project's copy there, see ServeLook )
type LinkSource struct {
	L      *reach.Link
	Path   string
	OfCopy bool
}

func (s LinkSource) Look(hashed bool) (*Manifest, error) {
	got, err := s.L.Ask(map[string]any{"op": "data_look", "path": s.Path, "hashed": hashed, "of_copy": s.OfCopy})
	if err != nil {
		return nil, err
	}
	return manifestFrom(got["manifest"])
}

func (s LinkSource) Read(f FileEntry, offset int64, write func([]byte) error) (bool, error) {
	c := s.L.Open(map[string]any{"op": "data_read", "path": s.Path, "file": f, "offset": offset, "of_copy": s.OfCopy})
	defer c.Close()
	if _, err := c.Reply(); err != nil {
		return false, err
	}
	return pump(func() ([]byte, error) {
		kind, payload, err := c.Recv()
		if err != nil {
			return nil, fmt.Errorf("%s: %v", s.L.Where, err)
		}
		if kind != kit.OUT {
			return nil, nil
		}
		return payload, nil
	}, write)
}

func (s LinkSource) Close() {}

// pump: blocks as they come, until the file's end -> whether it was stable
func pump(next func() ([]byte, error), write func([]byte) error) (bool, error) {
	for {
		payload, err := next()
		if err != nil {
			return false, err
		}
		if payload == nil {
			continue
		}
		msg, chunk := heard(payload)
		if msg == nil {
			if err := write(chunk); err != nil {
				return false, err
			}
			continue
		}
		if e, ok := msg["error"]; ok {
			return false, fmt.Errorf("%v", e)
		}
		if _, ok := msg["end"]; ok {
			stable, _ := msg["stable"].(bool)
			return stable, nil
		}
	}
}

// ViaSource: the source reached through whoever opened `data_via` on this agent -- the machine that follows the run,
// which reaches the source when this one cannot, and passes on what is asked and what comes back, nothing more
type ViaSource struct {
	F   *reach.FarChan
	Who string
}

var errViaGone = errors.New("whoever passed the data on went")

func (s ViaSource) next() ([]byte, error) {
	select {
	case m := <-s.F.Inbox:
		if m.Kind != kit.IN {
			return nil, nil
		}
		return m.Payload, nil
	case <-s.F.Gone:
		return nil, errViaGone
	case <-time.After(10 * time.Minute):
		return nil, errors.New("nothing came for 10 minutes through " + s.Who)
	}
}

func (s ViaSource) Look(hashed bool) (*Manifest, error) {
	s.F.Out(kit.OUT, said(map[string]any{"look": true, "hashed": hashed}))
	for {
		payload, err := s.next()
		if err != nil {
			return nil, err
		}
		if payload == nil {
			continue
		}
		msg, _ := heard(payload)
		if msg == nil {
			continue
		}
		if e, ok := msg["error"]; ok {
			return nil, fmt.Errorf("%v", e)
		}
		return manifestFrom(msg["manifest"])
	}
}

func (s ViaSource) Read(f FileEntry, offset int64, write func([]byte) error) (bool, error) {
	s.F.Out(kit.OUT, said(map[string]any{"read": f, "offset": offset}))
	return pump(s.next, write)
}

func (s ViaSource) Close() { s.F.Out(kit.OUT, said(map[string]any{"over": true})) }
