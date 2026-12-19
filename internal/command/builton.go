// An image built in another environment, and carried ( the guide's "A cluster without internet", ADR 0004, 0006, 0035 ):
// `build_on = "builder"` names an environment of the project -- a machine that has the internet a recipe wants, and
// the architecture --, and the image is made there, then brought to the copy of the project where it is used.
//
// It is a step of preparing, which appears when a stack holds an image that is built elsewhere. **The build is a run in the
// builder** -- `sh -c` of the lines that make the image, through the builder's own layers ( an allocation, a container,
// its variables ), its record and its place in the queue like any run --, and **whoever drives carries the image**, as for
// a file a run cannot download: the machine that holds the image has no way to the builder, and the two need not reach each
// other.
//
// Before a run, and for `errand setup`, it asks the agent that holds the image what of the stack is wanted ( the record
// there says whether the recipe or the image moved: a recipe that changed, an image that is not there, an image changed
// outside errand while its recipe changed too -- which is said, and not replaced unless `--force` says so ); asks the
// builder's agent the same of the image it makes, so that what is current there is carried and not made again; runs the
// build when it is wanted; takes the image from the builder's copy and puts it into this one's ( the one it replaces kept
// as `<image>.prev` ); and tells the agent it is there: the agent runs what is done with it ( `install` ) and writes the
// record, so that from then on it is an image like any other -- adopted, kept current, stale when its recipe changes.

package command

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/agent"
	"github.com/errand-run/errand/internal/data"
	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
)

// builtElsewhere: whether a stack holds an image that is built in another environment
func builtElsewhere(stack []project.Layer) bool {
	for _, a := range layer.Artefacts(stack) {
		if a.Builder() != "" {
			return true
		}
	}
	return false
}

// carryImages: what a stack holds that is built in another environment, and is wanted now -- made there and put where
// the agent `l` holds the project's copy ( at `dest`: a machine reached by ssh, or nil for this one ). `req` says where
// that is: its `root`, the `tags`, the surroundings. `o`: the command it is a step of.
// -> the link to that agent: another one, when the connection was lost while the image was sent
func carryImages(t *reach.Term, doc *project.Document, dest *reach.HostSpec, l *reach.Link, req map[string]any, stack []project.Layer, force bool, o runOptions) (*reach.Link, error) {
	if !builtElsewhere(stack) {
		return l, nil
	}
	ask := map[string]any{"op": "elsewhere", "stack": stack, "force": force}
	for _, k := range []string{"root", "outputs", "tags", "environ"} {
		if v, ok := req[k]; ok {
			ask[k] = v
		}
	}
	got, err := l.Ask(ask)
	if err != nil {
		return l, err
	}
	var wanted []agent.CarriedImage
	if err := reach.DecodeInto(got["wanted"], &wanted); err != nil {
		return l, err
	}
	slugs := []string{}
	from := ""
	for _, w := range wanted {
		if l, err = carryOne(t, doc, dest, l, req, stack, w, force, o); err != nil {
			return l, err
		}
		slugs, from = append(slugs, w.Slug), w.Builder
	}
	if len(slugs) == 0 {
		return l, nil
	}
	ask["op"], ask["slugs"], ask["from"] = "carried", slugs, from
	got, err = l.Ask(ask)
	if err != nil {
		return l, err
	}
	if !o.quiet {
		for _, line := range kit.Strs(got["said"]) {
			t.Say(line)
		}
	}
	return l, nil
}

// carryOne: one image, made in its builder when the builder does not have it as it should be, and brought here
func carryOne(t *reach.Term, doc *project.Document, dest *reach.HostSpec, l *reach.Link, req map[string]any, stack []project.Layer, w agent.CarriedImage, force bool, o runOptions) (*reach.Link, error) {
	var art *layer.Artefact
	for _, a := range layer.Artefacts(stack) {
		if a.Slug() == w.Slug {
			found := a
			art = &found
		}
	}
	if art == nil {
		return l, fmt.Errorf("%s: it is not in the environment's stack", w.Name)
	}
	builder, builderName, err := builderOf(doc, *art)
	if err != nil {
		return l, fmt.Errorf("%s: %w", w.Name, err)
	}
	say := func(text string) {
		if !o.quiet {
			t.Say(text)
		}
	}
	mine := layer.Artefact{Layer: art.Built(), Name: art.Name} // the image as the builder makes it: no `install`, no `build_on`
	// where the builder is: its machine's agent, and the project's copy there ( pushed first: the recipe is in it )
	lb, _, where, err := placeOf(t, doc, builderName, builder, true, o.force)
	if err != nil {
		return l, fmt.Errorf("%s: the environment %s, where it is built: %w", w.Name, w.Builder, err)
	}
	// one build and carry of an image at a time: two runs that need it would build it into the same file, and share where
	// it is staged and where it goes
	release, _, err := dirlock.Take(filepath.Join(doc.OutputsDir(), "state", "carry", w.Slug+".lock"), dirlock.Me("the carry of "+w.Name, ""), dirlock.How{
		Waits: func(dirlock.Holder) {
			say(fmt.Sprintf("  %s: being built or carried by another run: waiting for it", w.Name))
		}})
	if err != nil {
		return l, err
	}
	defer release()
	// is it as it should be there already? a second place that wants the same image is a copy, not a build
	ask := map[string]any{"op": "elsewhere", "stack": []project.Layer{mine.Layer}, "force": force, "all": true}
	for _, k := range []string{"root", "outputs", "tags", "environ"} {
		if v, ok := where[k]; ok {
			ask[k] = v
		}
	}
	got, err := lb.Ask(ask)
	if err != nil {
		return l, fmt.Errorf("%s: asked of %s: %w", w.Name, w.Builder, err)
	}
	var there []agent.CarriedImage // the image as the builder has it: where, and whether it is to be made
	_ = reach.DecodeInto(got["wanted"], &there)
	if len(there) != 1 {
		return l, fmt.Errorf("%s: %s did not say where it builds it", w.Name, w.Builder)
	}
	builderRoot := kit.Text(where["root"])
	builderImage := there[0].Image // its path there: in errand's cache of that machine, or the project's copy
	if !path.IsAbs(filepath.ToSlash(builderImage)) {
		builderImage = path.Join(filepath.ToSlash(builderRoot), filepath.ToSlash(builderImage))
	}
	if there[0].Build {
		say(fmt.Sprintf("  %s is built in %s", w.Name, w.Builder))
		at := mine // made where the builder keeps it, whoever's path that is
		at.Layer = project.Layer{}
		for k, v := range mine.Layer {
			at.Layer[k] = v
		}
		at.Layer["image"] = there[0].Image // ( as the builder said it: from its copy, where the build runs, or its cache )
		if err := buildIn(t, doc, w, builderName, builder, at, o); err != nil {
			return l, err
		}
		ask["op"], ask["slugs"], ask["from"] = "carried", []string{w.Slug}, ""
		if _, err := lb.Ask(ask); err != nil { // the record there: what it was made from, and when
			return l, fmt.Errorf("%s: %w", w.Name, err)
		}
	}
	// carried: from the builder, through this machine, to where it is used ( relay.go )
	building := len(builder.Stack) > 0 && builder.Stack[0].Type() == "Ssh"
	destImage := filepath.ToSlash(w.Image)
	if !path.IsAbs(destImage) {
		destImage = path.Join(filepath.ToSlash(kit.Text(req["root"])), destImage)
	}
	if dest == nil && !building && filepath.Clean(builderImage) == filepath.Clean(destImage) {
		return l, nil // one machine, one place: made where it is used
	}
	if building && dest != nil && reach.HostOf(builder.Stack[0]).Host == dest.Host && path.Clean(builderImage) == path.Clean(destImage) {
		return l, nil // made by the machine it is used on, where it is used
	}
	stage := filepath.Join(doc.OutputsDir(), "state", "carry", w.Slug)
	if err := os.MkdirAll(stage, 0o755); err != nil { // kept until the image is where it goes: what a cut left is taken up
		return l, err
	}
	file := filepath.Join(stage, path.Base(destImage)) // named as it is where it goes
	if building && dest != nil {                       // from one machine to another: sent on as it arrives
		if l, err = relayed(t, say, lb, reach.HostOf(builder.Stack[0]), builderImage, file, dest, l, destImage); err != nil {
			return l, fmt.Errorf("%s could not be carried from %s to %s: %w", w.Name, w.Builder, dest.Host, err)
		}
		say(fmt.Sprintf("  %s: carried to %s", w.Image, dest.Host))
		_ = os.RemoveAll(stage)
		return l, nil
	}
	if building {
		host := reach.HostOf(builder.Stack[0])
		_, err := takenUp(t, say, w.Name+" from "+host.Host, func() (*reach.Link, error) { return reach.LinkTo(t, &host) }, lb,
			func(lb *reach.Link) error { return pullTakingUp(t, lb, builderImage, file, host.Host) })
		if err != nil {
			return l, fmt.Errorf("%s could not be brought from %s: %w", w.Name, host.Host, err)
		}
	} else if err := copyFile(filepath.FromSlash(builderImage), file); err != nil { // the builder's stays its own
		return l, fmt.Errorf("%s: %s did not make %s: %w", w.Name, w.Builder, builderImage, err)
	}
	if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
		return l, fmt.Errorf("%s: %s did not make %s", w.Name, w.Builder, builderImage)
	}
	switch {
	case dest != nil:
		l, err = takenUp(t, say, w.Name+" to "+dest.Host, func() (*reach.Link, error) { return reach.LinkTo(t, dest) }, l,
			func(l *reach.Link) error {
				done := t.Working("work", "↑ send "+path.Base(destImage)+" → "+dest.Host)
				defer done()
				return filesync.SendTakingUp(l, file, path.Dir(destImage), nil)
			})
		if err != nil {
			return l, fmt.Errorf("%s could not be sent to %s: %w", w.Name, dest.Host, err)
		}
		say(fmt.Sprintf("  %s: carried to %s", w.Image, dest.Host))
	default:
		if err := moveInto(file, filepath.FromSlash(destImage)); err != nil {
			return l, fmt.Errorf("%s could not be put in place: %w", w.Name, err)
		}
		say(fmt.Sprintf("  %s: carried here", w.Image))
	}
	_ = os.RemoveAll(stage)
	return l, nil
}

// pullTakingUp: the image over there ( `remote`, on the machine `lb` leads to ) into `file` here, from where a pull of
// the same image that was cut left it -- read by blocks from an offset, as `errand.local_path` reads its data. A
// `.of` beside the file says what it was brought from: brought already, it is not brought again.
func pullTakingUp(t *reach.Term, lb *reach.Link, remote, file, host string) error {
	src := data.LinkSource{L: lb, Path: remote, OfCopy: true} // ( a copy's root may be said from errand's home there )
	m, err := src.Look(false)
	if err != nil {
		return err
	}
	if m.Kind != "file" || len(m.Files) != 1 {
		return fmt.Errorf("%s is not a file there", remote)
	}
	fe := m.Files[0]
	tag := fmt.Sprintf("%d-%d", fe.Size, fe.Mtime)
	if of, err := os.ReadFile(file + ".of"); err == nil && string(of) == tag {
		if st, err := os.Stat(file); err == nil && st.Size() == fe.Size {
			return nil
		}
	}
	_ = os.Remove(file + ".of")
	part := file + "." + tag + ".part"
	if olds, err := filepath.Glob(file + ".*.part"); err == nil {
		for _, o := range olds {
			if o != part {
				_ = os.Remove(o)
			}
		}
	}
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	have, err := f.Seek(0, io.SeekEnd)
	if err == nil && have > fe.Size {
		if err = f.Truncate(0); err == nil {
			have, err = f.Seek(0, io.SeekStart)
		}
	}
	if err != nil {
		f.Close()
		return err
	}
	done := t.Working("work", "↓ pull "+path.Base(remote)+" ← "+host)
	stable, err := src.Read(fe, have, func(b []byte) error { _, err := f.Write(b); return err })
	done()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err // what came is kept, and taken up
	}
	if st, serr := os.Stat(part); !stable || serr != nil || st.Size() != fe.Size {
		_ = os.Remove(part)
		return fmt.Errorf("%s changed there while it was read", remote)
	}
	if err := os.Rename(part, file); err != nil {
		return err
	}
	return os.WriteFile(file+".of", []byte(tag), 0o644)
}

// takenUp: a transfer tried again after its connection was lost -- a new connection, and the transfer taken up where
// it stopped --, as long as the connection comes back. A failure that is not a lost connection is said at once.
// -> the link it went through
func takenUp(t *reach.Term, say func(string), what string, link func() (*reach.Link, error), l *reach.Link, do func(*reach.Link) error) (*reach.Link, error) {
	const tries = 12 // in a row, without a minute of transfer between them: about ten minutes of no connection
	wait, failed := 5*time.Second, 0
	for {
		var err error
		if l == nil {
			l, err = link()
		}
		if err == nil {
			began := time.Now()
			if err = do(l); err == nil {
				return l, nil
			}
			if errors.Is(err, reach.ErrStopped) || !lost(l) {
				return l, err
			}
			if time.Since(began) > time.Minute { // it went on a while: a new cut, not the same one
				wait, failed = 5*time.Second, 0
			}
		}
		if failed++; failed > tries {
			return l, err
		}
		say(fmt.Sprintf("  %s: %v -- taken up again in %s", what, err, wait))
		select {
		case <-t.Sigs:
			return l, reach.ErrStopped
		case <-time.After(wait):
		}
		wait = min(2*wait, time.Minute)
		l = nil
	}
}

// lost: whether a link is gone ( its end may come a moment after what failed on it )
func lost(l *reach.Link) bool {
	select {
	case <-l.Dead:
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

// copyFile: a file copied, whole or not at all
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to + ".part")
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(to + ".part")
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(to+".part", to)
}

// builderOf: the environment an image is built in -- one of the project's, by its name, or the layers written in the image's
// own: an environment that has no name, and is called what it is made of
func builderOf(doc *project.Document, a layer.Artefact) (project.Env, string, error) {
	name, stack, _ := a.BuiltOn()
	if name == "" {
		return project.Env{Stack: stack}, "build_on", nil
	}
	env, ok := doc.Envs[name]
	if !ok {
		return env, name, fmt.Errorf("build_on names the environment %q, which this project does not declare", name)
	}
	return env, name, nil
}

// buildIn: the lines that make an image, run in an environment as any command is -- through its layers, with its
// variables, in its queue, recorded --, and said to this terminal as a run is. What it prints goes to the error
// output, and it reads nothing: the command this is a step of owns both.
func buildIn(t *reach.Term, doc *project.Document, w agent.CarriedImage, envName string, env project.Env, a layer.Artefact, o runOptions) error {
	lines := a.Steps(layer.Context{})
	if len(lines) == 0 {
		return fmt.Errorf("%s has no recipe: it cannot be built in %s", w.Name, w.Builder)
	}
	for i, line := range lines { // each a whole: a step that has a `;` of its own does not end the chain
		lines[i] = "{ " + line + "; }"
	}
	script := strings.Join(lines, " && ")
	if undo := a.Abandon(""); undo != "" { // what a failed build leaves half made goes
		script = "( " + script + " ) || { " + undo + "; exit 1; }"
	}
	sub := runOptions{flags: map[string][]string{}, quiet: o.quiet, plain: o.plain, verbose: o.verbose, label: "build " + w.Image}
	r := aRun{t: t, o: sub, doc: doc, cwd: doc.Root, when: time.Now(), envName: envName, env: env, tags: env.Tags,
		words: []string{"sh", "-c", script}, only: true}
	emit, stdin := t.Emit, t.Stdin
	closed := make(chan []byte)
	close(closed)
	t.Emit = func(kind byte, payload []byte) {
		if kind == kit.OUT {
			kind = kit.ERR
		}
		emit(kind, payload)
	}
	t.Stdin = closed
	defer func() { t.Emit, t.Stdin = emit, stdin }()
	switch code := r.run(); code {
	case 0:
		return nil
	case 130:
		return reach.ErrStopped
	default:
		return fmt.Errorf("%s was not built in %s ( its run ended with %d; what it said is above )", w.Name, w.Builder, code)
	}
}

// moveInto: `from` put at `to`, the file it replaces kept as `<to>.prev` -- written beside it and renamed when whole,
// as a copy that was interrupted is never taken for the image
func moveInto(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	part := to + ".part"
	if err := os.Rename(from, part); err != nil { // another disk: copied
		in, err := os.Open(from)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(part)
		if err != nil {
			return err
		}
		if _, err = io.Copy(out, in); err != nil {
			out.Close()
			_ = os.Remove(part)
			return err
		}
		if err = out.Close(); err != nil {
			_ = os.Remove(part)
			return err
		}
	}
	if st, err := os.Lstat(to); err == nil && st.Mode().IsRegular() {
		_ = os.Rename(to, to+".prev")
	}
	if err := os.Rename(part, to); err != nil {
		return errors.New(err.Error())
	}
	return nil
}
