// A run on another machine ( the guide's "Ssh: running elsewhere" ): what `errand run` does when an environment's
// first layer is `Ssh`.
//
// The project is pushed to its copy over there; that machine's agent is told what the run is, and starts it as one
// of its jobs -- the rest of the environment's layers, its place in that machine's queue, its record; this command
// follows the job through the link; and what the run wrote is brought back as its last step. A run launched with `--batch`, or whose connection broke, stays over there until something collects it:
// `errand attach`, `errand status`.

package command

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
	"github.com/errand-run/errand/internal/system"
)

const downloadsZone = "errand-cache" // `errand.download`'s cache zone, every project's ( ADR 0013 )

// projectSelection: what a push sends -- the project, minus what is no part of a copy, minus its zones: the
// project's own, what is built over there, and errand's outputs, each side's own
func projectSelection(doc *project.Document) (*filesync.Selection, error) {
	zones := []filesync.Zone{{Pattern: "errand-outputs", Kind: "errand"}, {Pattern: ".errand", Kind: "errand"}, {Pattern: "/" + downloadsZone, Kind: "cache"}}
	if rel, err := filepath.Rel(doc.Root, doc.OutputsDir()); err == nil && !strings.HasPrefix(rel, "..") && rel != "errand-outputs" {
		zones = append(zones, filesync.Zone{Pattern: "/" + filepath.ToSlash(rel), Kind: "errand"})
	}
	all := doc.AllZones()
	names := make([]string, 0, len(all))
	for p := range all {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		zones = append(zones, filesync.Zone{Pattern: p, Kind: all[p]})
	}
	// what the layers of ALL the project's environments build into it, by its exact path: environments share a copy
	kept := map[string]bool{}
	for _, env := range doc.Envs {
		if len(env.Stack) > 0 && env.Stack[0]["windows"] != nil { // what a layer brings back is written over there
			for _, p := range env.Stack[0].Strings("fetch") {
				zones = append(zones, filesync.Zone{Pattern: "/" + strings.Trim(filepath.ToSlash(p), "/"), Kind: "back"})
			}
		}
		for _, p := range layer.Kept(env.Stack) {
			kept[p] = true
		}
	}
	paths := make([]string, 0, len(kept))
	for p := range kept {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		zones = append(zones, filesync.Zone{Pattern: "/" + p, Kind: "build"})
	}
	for _, p := range runinfo.BuiltThere {
		zones = append(zones, filesync.Zone{Pattern: p, Kind: "build"})
	}
	return filesync.NewSelection(append(append([]string{}, runinfo.NotCopied...), doc.Settings.Exclude...), false, zones)
}

// zonesOf: the project's zones of a kind that name one path -- those a command brings back. One named anywhere ( no
// leading `/` ) is not looked for.
func zonesOf(doc *project.Document, kind string) []string {
	var out []string
	for p, k := range doc.AllZones() {
		if k == kind && strings.HasPrefix(p, "/") && !strings.ContainsAny(p, "*?[") {
			out = append(out, strings.Trim(p, "/"))
		}
	}
	sort.Strings(out)
	return out
}

// snapshotOf: the files a push of the project brings, as they are now ( ADR 0046 )
func snapshotOf(doc *project.Document) (*filesync.Snapshot, error) {
	sel, err := projectSelection(doc)
	if err != nil {
		return nil, err
	}
	return filesync.TakeSnapshot(doc.Root, filepath.Join(doc.OutputsDir(), "state", "snapshots"), sel)
}

// placeAsk: what a push asks of the machine it goes to: a place of the project's ( ADR 0046 )
func placeAsk(doc *project.Document, ssh project.Layer) filesync.PlaceAsk {
	beside := ssh.Strings("also")
	layout := filesync.PlaceLayout(doc.Root, beside)
	zones := append([]string{downloadsZone}, zonesOf(doc, "cache")...)
	return filesync.PlaceAsk{Key: filesync.PlaceKey(system.MachineID(), doc.Root, layout, beside), Layout: layout, Beside: beside,
		Outputs: ssh.String("errand_outputs_directory"), Zones: zones}
}

// pushTo: the machine an environment's first layer reaches, reached, and the project pushed into a place there, held by
// this launch until its runs hold it ( ADR 0046 ) -> the link, how the machine is reached, the project's root in the
// place, the launch's hold. `files`: those of the command, nil for the project as it is now.
func pushTo(t *reach.Term, doc *project.Document, envName string, stack []project.Layer, loud, verbose, force bool, keep *filesync.Keep, files *launchFiles) (*reach.Link, reach.HostSpec, string, string, error) {
	ssh, root := stack[0], doc.Root
	h := reach.HostOf(ssh)
	if h.Host == "" {
		return nil, h, "", "", fmt.Errorf("the environment %s: its Ssh layer names no host", envName)
	}
	for _, l := range stack[1:] {
		if l.Type() == "Ssh" {
			return nil, h, "", "", fmt.Errorf("the environment %s: Ssh must be the first layer, and the only one", envName)
		}
	}
	sel, err := projectSelection(doc)
	if err != nil {
		return nil, h, "", "", err
	}
	l, err := reach.LinkTo(t, &h)
	if err != nil {
		return nil, h, "", "", err
	}
	ask := placeAsk(doc, ssh)
	ask.ID = kit.RandomID()
	windows := ssh["windows"] != nil // ( a Windows keeps its copy, where its layer says: not in places yet )
	var remoteRoot string
	if windows {
		if remoteRoot = ssh.String("root"); remoteRoot == "" {
			remoteRoot = root
		}
		if _, err := l.Ask(map[string]any{"op": "prepare", "root": remoteRoot, "outputs": ssh.String("errand_outputs_directory")}); err != nil {
			return nil, h, "", "", err
		}
		ask.ID = ""
	} else {
		got, err := l.Ask(map[string]any{"op": "place", "ask": ask})
		if err != nil {
			return nil, h, "", "", fmt.Errorf("no place for the project on %s: %w", h.Host, err)
		}
		remoteRoot = kit.Text(got["root"])
	}
	if got, err := l.Ask(map[string]any{"op": "hello"}); err == nil {
		reach.UsedMachine(h, kit.Text(got["host"]), kit.Text(got["machine"]))
	}
	since := time.Now()
	done := t.Working("work", "↑ push → "+h.Host) // under way: on the place line's right, and gone when it is over
	srcCache := filepath.Join(doc.OutputsDir(), "state", "sync", h.Key()+".json")
	var sent *filesync.Report
	var from *filesync.Snapshot
	if files != nil {
		from = files.project
	}
	switch {
	case !windows:
		sent, err = filesync.PushPlace(l, root, from, remoteRoot, sel, srcCache, h.Host, t.Say)
	case from != nil:
		sent, err = filesync.PushFrom(l, from, remoteRoot, sel, srcCache, h.Host, force, keep, t.Say)
	default:
		sent, err = filesync.Push(l, root, remoteRoot, sel, srcCache, h.Host, force, keep, t.Say)
	}
	done()
	if err == nil {
		t.PlaceNumbers = fmt.Sprintf("↑ %d file%s · %s · %s", len(sent.Sent), reach.Plural(len(sent.Sent)), runinfo.Sized(sent.Bytes), runinfo.Took(time.Since(since).Seconds()))
	}
	if err != nil {
		_, _ = l.Ask(map[string]any{"op": "place_release", "root": remoteRoot, "id": ask.ID})
		return nil, h, "", "", fmt.Errorf("the project could not be pushed to %s:%s: %w", h.Host, remoteRoot, err)
	}
	if loud && (len(sent.Sent) > 0 || verbose) && !t.PlaceOpen { // ( on a place line, its numbers are said there )
		t.Say(runinfo.Counted("  ↑ push → "+h.Host+":"+placeShown(remoteRoot), sent, since))
	}
	for _, other := range ssh.Strings("also") { // `../loom` lands beside the project in the place: the same layout as here
		to := path.Join(remoteRoot, filepath.ToSlash(other))
		done := t.Working("work", "↑ push "+other+" → "+h.Host)
		var b besideFiles
		var err error
		if files != nil {
			b = files.beside[other]
		}
		if b.sel == nil {
			b, err = besideOf(t, doc, other)
		}
		switch {
		case err != nil:
		case !windows:
			_, err = filesync.PushPlace(l, filepath.Join(root, other), b.snap, to, b.sel, "", h.Host, t.Say)
		case b.snap != nil:
			_, err = filesync.PushFrom(l, b.snap, to, b.sel, "", h.Host, force, keep, t.Say)
		default:
			_, err = filesync.Push(l, filepath.Join(root, other), to, b.sel, "", h.Host, force, keep, t.Say)
		}
		done()
		if err != nil {
			_, _ = l.Ask(map[string]any{"op": "place_release", "root": remoteRoot, "id": ask.ID})
			return nil, h, "", "", fmt.Errorf("%s could not be pushed to %s:%s: %w", other, h.Host, to, err)
		}
	}
	return l, h, remoteRoot, ask.ID, nil
}

// placeNumber: the number of the place a project's path over there is in, "" when it is in none
func placeNumber(root string) string {
	parts := strings.Split(filepath.ToSlash(root), "/")
	for i := len(parts) - 3; i >= 0; i-- {
		if parts[i] == filesync.PlacesName {
			if i+2 < len(parts) {
				return parts[i+2]
			}
			break
		}
	}
	return ""
}

// placeShown: a project's path over there, as a line names it: its place's number, rather than errand's directory there
func placeShown(root string) string {
	if n := placeNumber(root); n != "" {
		return "place " + n
	}
	return root
}

// latestPlace: the project's place on the machine an Ssh layer reaches that was pushed to last, without pushing -> the
// link, and the project's root there
func latestPlace(t *reach.Term, doc *project.Document, ssh project.Layer) (*reach.Link, string, error) {
	h := reach.HostOf(ssh)
	l, err := reach.LinkTo(t, &h)
	if err != nil {
		return nil, "", err
	}
	got, err := l.Ask(map[string]any{"op": "place", "ask": placeAsk(doc, ssh), "latest": true})
	if err != nil {
		return l, "", err
	}
	return l, kit.Text(got["root"]), nil
}

// placed is where the runs of an environment go, once reached: the way to its machine's agent, and the project there, in
// a place held by this launch ( ADR 0046 ).
type placed struct {
	l        *reach.Link
	h        *reach.HostSpec // nil: this machine
	root     string
	hold     string // the launch's hold of the place, until its runs hold it
	launched int32  // runs launched into it
}

// placeShare: the places of a command, shared by its runs while they wait ( --batch, -j ): each run that goes takes one
// of its own, over there, when others of the command still wait in it. The launch's holds are given back once its last
// run is launched.
type placeShare struct {
	launch string // the command, for its runs to know each other by
	mu     sync.Mutex
	left   int
	places map[string]*placed
}

func newPlaceShare(runs int) *placeShare {
	return &placeShare{launch: kit.RandomID(), left: runs, places: map[string]*placed{}}
}

// releaseAll: the command is over: whatever it still holds, given back
func (s *placeShare) releaseAll() {
	s.mu.Lock()
	done := s.places
	s.places, s.left = map[string]*placed{}, 0
	s.mu.Unlock()
	for _, p := range done {
		p.release()
	}
}

// launched: one run of the command launched, or given up; after the last, the places are the runs'
func (s *placeShare) launched() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.left--
	var done []*placed
	if s.left <= 0 {
		for _, p := range s.places {
			done = append(done, p)
		}
		s.places = map[string]*placed{}
	}
	s.mu.Unlock()
	for _, p := range done {
		p.release()
	}
}

func (p *placed) release() {
	if p != nil && p.l != nil && p.h != nil && p.hold != "" {
		_, _ = p.l.Ask(map[string]any{"op": "place_release", "root": p.root, "id": p.hold})
	}
}

// reach: the other machine of a stack, with the project's copy there as it is here -> it, or how the command ends
func (r aRun) reach(stack []project.Layer, tags map[string]any) (*placed, int) {
	t, o, doc := r.t, r.o, r.doc
	ssh := stack[0]
	loud := !o.quiet
	// where it goes, drawn before it is there, with what is done to get there on its right ( ADR 0016 )
	if drawn := loud && viewOf(o).draws(t); drawn {
		where := ssh.String("host")
		if d := layer.Describe(stack[1:]); d != "" && d != "here" {
			where += " → " + d
		}
		t.PlaceOpen = true
		t.Event(map[string]any{"place": where})
	}
	l, h, remoteRoot, hold, err := pushTo(t, doc, r.envName, stack, loud, o.verbose, o.force, o.keep, o.files)
	if t.PlaceOpen {
		t.Event(map[string]any{"placed": t.PlaceNumbers})
		t.PlaceOpen, t.PlaceNumbers = false, ""
	}
	if err != nil {
		return nil, r.notStarted(err.Error())
	}
	if !o.noSetup { // an image that is built in another environment is made there, and brought here, first
		var err error
		l, err = carryImages(t, doc, &h, l, map[string]any{"root": remoteRoot, "tags": tags}, stack[1:], false, o)
		if errors.Is(err, reach.ErrStopped) {
			return nil, 130
		}
		if err != nil {
			return nil, r.notStarted(err.Error())
		}
	}
	return &placed{l: l, h: &h, root: remoteRoot, hold: hold}, 0
}

func (r aRun) runThere(spec runinfo.LaunchSpec) int {
	t, o, doc, root := r.t, r.o, r.doc, r.doc.Root
	ssh := spec.Stack[0]
	stop := func(err error) int { return r.notStarted(err.Error()) }
	if ssh["windows"] != nil && reach.HostOf(ssh).VM != nil && o.batch {
		return stop(errors.New("--batch: a machine errand boots goes when nobody uses it; a run cannot be left in it"))
	}
	// what the words designate is said from the project's root: the file is not at the same place over there
	first := r.words[0]
	if !filepath.IsAbs(first) {
		first = filepath.Join(r.cwd, first)
	}
	if st, err := os.Stat(first); err == nil && !st.IsDir() && r.as == "" {
		rel, err := filepath.Rel(root, first)
		if err != nil || strings.HasPrefix(rel, "..") {
			return stop(fmt.Errorf("%s is not in the project ( %s ): it would not be on %s", r.words[0], root, ssh.String("host")))
		}
		spec.File = filepath.ToSlash(rel)
	}
	if filepath.IsAbs(spec.Cwd) {
		spec.Cwd = "" // started from outside the project: from its root, over there
	}
	spec.Cwd = filepath.ToSlash(spec.Cwd)
	loud := !o.quiet
	// Its place: the one the command reached for it, while no run ran in it yet; one the command shares while its runs
	// wait ( --batch, -j ); else pushed again, into the place a run before it left free ( ADR 0046 )
	at, key := r.placed, ssh.String("host")+"\x00"+r.envName
	if r.share != nil && (o.batch || o.jobs > 1) {
		r.share.mu.Lock()
		if at == nil {
			at = r.share.places[key]
		} else {
			r.share.places[key] = at
		}
		r.share.mu.Unlock()
	} else if at != nil && atomic.LoadInt32(&at.launched) > 0 {
		at = nil
	}
	if at == nil {
		var code int
		if at, code = r.reach(spec.Stack, spec.Tags); at == nil {
			r.share.launched()
			return code
		}
		if r.share != nil && (o.batch || o.jobs > 1) {
			r.share.mu.Lock()
			r.share.places[key] = at
			r.share.mu.Unlock()
		}
	}
	l, h, remoteRoot := at.l, *at.h, at.root
	spec.Commit, spec.Dirty = runinfo.Provenance(root) // ( the place has no git )
	spec.Root, spec.Outputs, spec.Stack, spec.Keep, spec.Python = remoteRoot, "", spec.Stack[1:], true, ssh.String("python")
	got, err := askLaunch(t, l, map[string]any{"op": "launch", "spec": spec}, o.quiet)
	atomic.AddInt32(&at.launched, 1)
	if r.share == nil || !(o.batch || o.jobs > 1) {
		at.release() // its run holds the place now
	}
	r.share.launched()
	if errors.Is(err, reach.ErrStopped) {
		return 130
	}
	if err != nil {
		return stop(err)
	}
	var there runinfo.Launched
	if err := reach.DecodeInto(got["launched"], &there); err != nil || there.Note.ID == "" {
		return stop(fmt.Errorf("%s did not say what it started", h.Host))
	}
	if there.Said != "" && !o.quiet {
		t.Say(there.Said)
	}
	from, to := there.Outputs, doc.OutputsDir()
	if o.out != "" { // its directory is elsewhere than under the outputs: named from the root, on both sides
		from, to = there.Note.Project, root
	}
	rel, err := filepath.Rel(from, there.Note.Leaf)
	if err != nil {
		return stop(err)
	}
	note := there.Note
	note.There = &runinfo.FarRun{Name: there.Host, Leaf: there.Note.Leaf, Root: there.Note.Project, Outputs: from,
		LeafRel: filepath.ToSlash(rel), Pull: append(append(zonesOf(doc, "back"), ssh.Strings("fetch")...), o.pull...), Caches: append([]string{downloadsZone}, zonesOf(doc, "cache")...)}
	note.Host, note.Project, note.Batch = &h, root, o.batch
	note.Launch, note.Kept = note.ID, filepath.Join(doc.OutputsDir(), "state")
	if r.share != nil {
		note.Launch = r.share.launch
	}
	note.Leaf = filepath.Join(to, filepath.FromSlash(note.There.LeafRel))
	note.Write()
	if o.batch {
		t.Printf("%s  %s\n", note.ID, note.What)
		if loud {
			t.Sayf("  launched on %s: errand attach %s to follow it, errand status to see how it goes\n", there.Host, note.ID)
		}
		return 0
	}
	banner := "ssh " + h.Host
	if h.VM != nil {
		banner = h.Host
	}
	if there.Banner != "" {
		banner += " · " + there.Banner
	}
	if r.leaf != nil {
		*r.leaf = note.Leaf
	}
	if r.id != nil {
		*r.id = note.ID
	}
	v := viewOf(o)
	v.lock = lockTaker(t, r.doc)
	return follow(t, note, v, banner, r.cwd, true)
}
