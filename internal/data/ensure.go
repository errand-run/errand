package data

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/queue"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/system"
)

const (
	askedFor = 24 * time.Hour // how long a run waits for somebody with a way to its data
	cutsMax  = 20             // cuts of a direct way taken up again, one after the other, before it is said to fail
)

// Request is what a run, a launch or a person asks of this machine's agent.
type Request struct {
	Address string          `json:"address"`
	SHA256  string          `json:"sha256,omitempty"` // a check, never required
	Name    string          `json:"name,omitempty"`   // http: what the file is called ( default: from its URL )
	Root    string          `json:"root,omitempty"`   // the project: its `errand-cache/downloads` is read, never filled
	Environ []string        `json:"environ,omitempty"`
	Via     *reach.HostSpec `json:"via,omitempty"`  // how the machine that launched reaches the source's machine
	Wait    bool            `json:"wait,omitempty"` // a run's: what this machine has no way to is asked of whoever follows it
}

// Served is what was given, as a run's record keeps it.
type Served struct {
	Address string `json:"address"`
	Path    string `json:"path"`
	SHA256  string `json:"sha256,omitempty"` // "": the source, seen as it is, with no hash asked
	Kind    string `json:"kind"`             // copy | source | last ( the last copy known: its source was not reached ) | old ( the project's downloads )
	Said    string `json:"said,omitempty"`
}

// Hooks: what the agent that serves a request is told as it goes.
type Hooks struct {
	Say      func(string)
	Progress func(Transfer)
	Want     func(download.Want) func() // a request left for whoever follows the run -> taken back
	Stop     <-chan struct{}
}

func (h Hooks) say(text string) {
	if h.Say != nil {
		h.Say(text)
	}
}

// Ensure: the data at an address, on this machine -> where it is. Its source seen from here, it is given as it is;
// else its copy, made when it is not here yet. Its source out of reach, the last copy known is given, and said so.
func Ensure(req Request, h Hooks) (Served, error) {
	a, err := Parse(req.Address)
	if err != nil {
		return Served{}, err
	}
	sha := strings.ToLower(req.SHA256)
	if sha != "" { // asked by its hash: a copy that has it serves, with no way to anything
		if p := haveCopy(sha, ""); p != "" {
			noteUsed(sha)
			return Served{Address: a.Raw, Path: p, SHA256: sha, Kind: "copy"}, nil
		}
	}
	switch a.Scheme {
	case "file":
		return seenAsItIs(a, a.Local(), sha)
	case "http", "https", "git+https", "git+ssh", "git+file":
		return ensureURL(a, req, sha, h)
	}
	return ensureErrand(a, req, sha, h)
}

// seenAsItIs: the source's own path -- its hash checked only when one was asked
func seenAsItIs(a Address, path, sha string) (Served, error) {
	if _, err := os.Stat(path); err != nil {
		return Served{}, fmt.Errorf("%s: %v", a.Raw, err)
	}
	s := Served{Address: a.Raw, Path: path, Kind: "source"}
	if sha != "" {
		m, err := LookHashed(path)
		if err != nil {
			return Served{}, err
		}
		if m.SHA256 != sha {
			return Served{}, fmt.Errorf("%s: its sha256 is %s, not %s as asked", a.Raw, m.SHA256, sha)
		}
		s.SHA256 = sha
	}
	return s, nil
}

func lastKnown(a Address, sha, why string) (Served, bool) {
	k := known(a)
	if k == nil || (sha != "" && k.SHA256 != sha) {
		return Served{}, false
	}
	noteUsed(k.SHA256)
	when := time.Unix(int64(k.At), 0).Format("2006-01-02 15:04")
	return Served{Address: a.Raw, Path: haveCopy(k.SHA256, k.Name), SHA256: k.SHA256, Kind: "last",
		Said: fmt.Sprintf("%s: %s -- the copy of %s is given ( sha256 %s )", a.Raw, why, when, k.SHA256[:12])}, true
}

// ── errand:// ────────────────────────────────────────────────────────────────

func ensureErrand(a Address, req Request, sha string, h Hooks) (Served, error) {
	route, here := a.Route()
	if here {
		return seenAsItIs(a, a.Local(), sha)
	}
	if route == nil {
		route = req.Via
	}
	environ := req.Environ
	if environ == nil {
		environ = os.Environ()
	}
	direct := func(spec *reach.HostSpec) Protocol {
		if spec == nil {
			return nil
		}
		l, err := reach.LinkTo(&reach.Term{Environ: environ, Emit: func(byte, []byte) {}}, spec)
		if err != nil {
			h.say(fmt.Sprintf("  %s: no way from %s to %s ( %s )", a.Name(), queue.Host(), a.Machine, kit.FirstLine(err.Error())))
			return nil
		}
		return LinkSource{L: l, Path: a.Path}
	}
	t := &Transfer{Address: a.Raw, Started: kit.Seconds(time.Now()), State: "copying"}
	rec := &recorder{a: a, tell: func(t *Transfer) {
		if h.Progress != nil {
			h.Progress(*t)
		}
	}}
	defer rec.done()
	cuts := 0
	for {
		src, via := direct(route), "direct"
		var over func()
		if src == nil {
			if s, ok := lastKnown(a, sha, a.Machine+" cannot be reached from "+queue.Host()); ok && cuts == 0 { // ( once cut, what came is taken up again )
				return s, nil
			}
			if !req.Wait || h.Want == nil {
				return Served{}, fmt.Errorf("%s: no way from %s to %s, and no copy of it here ( `errand machines` says which machines this one reaches; a run asks whoever follows it )", a.Raw, queue.Host(), a.Machine)
			}
			t.State, t.Via = "waiting", ""
			rec.note(t, true)
			v, made, err := waitVia(a, req, sha, h)
			if err != nil {
				return Served{}, err
			}
			if made != nil { // copied by an agent that took the request on, onto the disk this one shares
				return *made, nil
			}
			if src = direct(v.spec); src != nil { // the way whoever follows knows works from here too
				route = v.spec
				v.finish()
			} else {
				src, via, over = ViaSource{F: v.f, Who: v.who}, v.who, v.finish
			}
		}
		t.State, t.Via, t.Route = "copying", via, route
		rec.note(t, true)
		s, err := fromSource(a, src, sha, t, rec, h)
		if over != nil {
			over()
		}
		if err == nil {
			return s, nil
		}
		var changed *ChangedError
		if errors.As(err, &changed) || errors.Is(err, errStopped) || errors.Is(err, errGone) || strings.Contains(err.Error(), "not "+sha+" as asked") {
			t.State, t.Error = "failed", err.Error()
			return Served{}, err
		}
		cuts++ // a cut: what arrived is kept, and the copy goes on from there
		h.say(fmt.Sprintf("  %s: cut ( %s ) -- taken up again", a.Name(), kit.FirstLine(err.Error())))
		if cuts > cutsMax {
			return Served{}, err
		}
		if via == "direct" {
			select {
			case <-h.Stop:
				return Served{}, errStopped
			case <-time.After(time.Duration(min(cuts, 6)) * 5 * time.Second):
			}
		} else {
			route = nil // through whoever follows again, when they come back
		}
	}
}

var errGone = errors.New("its source is not there")

// fromSource: what the source holds -- itself, when this machine sees it; else its copy
func fromSource(a Address, src Protocol, sha string, t *Transfer, rec *recorder, h Hooks) (Served, error) {
	quick, err := src.Look(false)
	if err != nil {
		if s, ok := lastKnown(a, sha, "its source is not there ( "+kit.FirstLine(err.Error())+" )"); ok {
			return s, nil
		}
		if strings.Contains(err.Error(), "no such file") || strings.Contains(err.Error(), "cannot find") {
			return Served{}, fmt.Errorf("%s: %w ( %s )", a.Raw, errGone, kit.FirstLine(err.Error()))
		}
		return Served{}, err
	}
	if SeenFromHere(quick) { // the same file system: no copy
		return seenAsItIs(a, quick.Path, sha)
	}
	unlock, err := lockAddress(a, h.Stop)
	if err != nil {
		return Served{}, err
	}
	defer unlock()
	m, path, err := copyFrom(a, src, sha, t, func(t *Transfer) { rec.note(t, false) }, nil) // ( the agent's: it goes on when whoever asked goes )
	if err != nil {
		return Served{}, err
	}
	remember(a, Known{FS: m.FS, Path: m.Path, SHA256: m.SHA256, Kind: m.Kind, Name: m.Name, Size: m.Size, Files: m.Files})
	noteUsed(m.SHA256)
	return Served{Address: a.Raw, Path: path, SHA256: m.SHA256, Kind: "copy"}, nil
}

// ── what whoever follows offers ──────────────────────────────────────────────

type via struct {
	f    *reach.FarChan
	spec *reach.HostSpec
	who  string
	done chan struct{}
	once sync.Once
}

func (v *via) finish() {
	v.once.Do(func() {
		v.f.Out(kit.OUT, said(map[string]any{"over": true}))
		close(v.done)
	})
}

var waiting = struct {
	sync.Mutex
	by map[string]chan *via
}{by: map[string]chan *via{}}

// waitVia: a request left for whoever follows the run ( a new one each time: one that was answered, then cut, is
// asked again ), and its answer waited for -- a way they know to the source, and themselves to pass the data on; or the
// copy an agent that took the request on made on the disk this one shares ( TakeOn: a node's login node, a container's
// machine )
func waitVia(a Address, req Request, sha string, h Hooks) (*via, *Served, error) {
	id := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	got := make(chan *via, 1)
	waiting.Lock()
	waiting.by[id] = got
	waiting.Unlock()
	defer func() {
		waiting.Lock()
		delete(waiting.by, id)
		waiting.Unlock()
	}()
	d := Dir()
	w := download.Want{V: 1, ID: id, URL: a.Raw, SHA256: sha, Name: a.Name(), Dir: d, Answer: filepath.Join(d, workName, "answers", id, "answer.json"),
		Project: req.Root, Host: queue.Host(), Since: kit.Seconds(time.Now())}
	defer os.RemoveAll(filepath.Dir(w.Answer))
	taken := h.Want(w)
	defer taken()
	h.say(fmt.Sprintf("  %s: no way from %s to %s -- waiting for whoever follows the run", a.Name(), queue.Host(), a.Machine))
	late := time.After(askedFor)
	for {
		select {
		case v := <-got:
			return v, nil, nil
		case <-h.Stop:
			return nil, nil, errStopped
		case <-late:
			return nil, nil, fmt.Errorf("%s: nobody with a way to %s came in %s", a.Raw, a.Machine, askedFor)
		case <-time.After(300 * time.Millisecond):
		}
		if made, err, ok := copyAnswered(a, w); ok {
			return nil, made, err
		}
	}
}

// copyAnswered: the copy an agent that took a request on says it made, when it has answered
func copyAnswered(a Address, w download.Want) (*Served, error, bool) {
	sha, why, ok := download.AnswerOf(w.Answer)
	switch {
	case !ok:
		return nil, nil, false
	case why != "":
		return nil, errors.New(why), true
	}
	k := known(a)
	if k == nil || k.SHA256 != sha {
		return nil, fmt.Errorf("%s: answered, but its copy %s is not here", a.Raw, sha), true
	}
	noteUsed(sha)
	return &Served{Address: a.Raw, Path: haveCopy(k.SHA256, k.Name), SHA256: sha, Kind: "copy"}, nil, true
}

// ServeVia: `data_via { id, spec, who }` -- whoever follows a run offers a way to what it waits for: the way they know
// to its machine, tried from here first, else themselves, passing on what is asked and what comes back
func ServeVia(req map[string]any, f *reach.FarChan) {
	id := kit.Text(req["id"])
	waiting.Lock()
	got := waiting.by[id]
	waiting.Unlock()
	if got == nil {
		f.Fail("nothing waits for %s here any more", id)
		return
	}
	v := &via{f: f, who: kit.Text(req["who"]), done: make(chan struct{})}
	if req["spec"] != nil {
		var spec reach.HostSpec
		if reach.DecodeInto(req["spec"], &spec) == nil && spec.Host != "" {
			v.spec = &spec
		}
	}
	f.Reply(map[string]any{"ok": true})
	select {
	case got <- v:
	default:
		f.Out(kit.OUT, said(map[string]any{"over": true}))
		return
	}
	select {
	case <-v.done:
	case <-f.Gone:
	}
}

// ── http(s):// ───────────────────────────────────────────────────────────────

func ensureURL(a Address, req Request, sha string, h Hooks) (Served, error) {
	name := req.Name
	if name == "" {
		name = a.Name()
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return Served{}, fmt.Errorf("%s: %q is not the name of a file", a.Raw, name)
	}
	if req.Root != "" { // the project's downloads of before: read, never filled
		if p := download.HaveOld(req.Root, a.Raw, sha, name); p != "" {
			return Served{Address: a.Raw, Path: p, SHA256: filepath.Base(filepath.Dir(p)), Kind: "old"}, nil
		}
	}
	if sha == "" { // a URL is enough to name a file: what it gave is kept
		if k := known(a); k != nil && k.Name == name {
			noteUsed(k.SHA256)
			return Served{Address: a.Raw, Path: haveCopy(k.SHA256, name), SHA256: k.SHA256, Kind: "copy"}, nil
		}
	}
	unlock, err := lockAddress(a, h.Stop)
	if err != nil {
		return Served{}, err
	}
	defer unlock()
	if p := haveCopy(sha, name); p != "" { // fetched by another meanwhile
		noteUsed(sha)
		return Served{Address: a.Raw, Path: p, SHA256: sha, Kind: "copy"}, nil
	}
	t := &Transfer{Address: a.Raw, Name: name, Started: kit.Seconds(time.Now()), State: "copying", Via: "direct"}
	rec := &recorder{a: a, tell: func(t *Transfer) {
		if h.Progress != nil {
			h.Progress(*t)
		}
	}}
	defer rec.done()
	d := Dir()
	digest, err := download.FetchURL(a.Raw, d, name, sha, req.Environ, func(done, total int64) {
		t.Done, t.Size = done, total
		rec.note(t, false)
	})
	if download.Offline(err) {
		if !req.Wait || h.Want == nil {
			return Served{}, fmt.Errorf("%v. No way from here, and nobody to ask: `errand local-path %s` where there is one, and a run here asks whoever follows it", err, a.Raw)
		}
		t.State = "waiting"
		rec.note(t, true)
		digest, err = askFor(a, req, sha, name, h)
	}
	if err != nil {
		return Served{}, err
	}
	size := int64(0)
	if st, err := os.Stat(filepath.Join(d, digest, name)); err == nil {
		size = st.Size()
	}
	noteMade(digest, name, size)
	remember(a, Known{SHA256: digest, Kind: "file", Name: name, Size: size})
	noteUsed(digest)
	return Served{Address: a.Raw, Path: filepath.Join(d, digest, name), SHA256: digest, Kind: "copy"}, nil
}

// askFor: a URL this machine has no way to, asked of whoever has one ( ADR 0013's request, its answer a file where
// this agent waits for it ) -> its hash
func askFor(a Address, req Request, sha, name string, h Hooks) (string, error) {
	d := Dir()
	id := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	w := download.Want{V: 1, ID: id, URL: a.Raw, SHA256: sha, Name: name, Dir: d, Answer: filepath.Join(d, workName, "answers", id, "answer.json"),
		Project: req.Root, Host: queue.Host(), Since: kit.Seconds(time.Now())}
	defer os.RemoveAll(filepath.Dir(w.Answer))
	taken := h.Want(w)
	defer taken()
	h.say(fmt.Sprintf("  %s: no way from %s to %s -- waiting for somebody who has one", name, queue.Host(), a.Raw))
	for until := time.Now().Add(askedFor); time.Now().Before(until); {
		if sha, err, ok := download.Answered(w); ok {
			return sha, err
		}
		select {
		case <-h.Stop:
			return "", errStopped
		case <-time.After(300 * time.Millisecond):
		}
	}
	return "", fmt.Errorf("%s: nobody with a way to it came in %s", a.Raw, askedFor)
}

// ── taken up again ───────────────────────────────────────────────────────────

// Resume: the transfers an agent that is gone left under way, with a way of their own to their source, taken up again
// by this one ( the parts they left are where they stopped )
func Resume(h Hooks) {
	for _, t := range Transfers() {
		if t.State != "copying" || t.Route == nil || t.Host != "" && !strings.EqualFold(strings.SplitN(t.Host, ".", 2)[0], queue.Host()) {
			continue
		}
		if t.PID == os.Getpid() || system.Alive(t.PID) {
			continue
		}
		a, err := Parse(t.Address)
		if err != nil {
			continue
		}
		_ = os.Remove(transferPath(a))
		go func(t Transfer) {
			_, _ = Ensure(Request{Address: t.Address, Via: t.Route}, h)
		}(t)
	}
}
