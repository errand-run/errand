package command

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
)

// checkoutsOf: the checkouts a command's environments take, unless it asks for what is published ( `--no-checkout` )
type checkoutsOf struct {
	t     *reach.Term
	doc   *project.Document
	all   layer.Checkouts
	quiet bool
	looks bool // the command only says what there is: it writes nothing in the project
	where *survey
	said  map[string]bool
	taken map[string]project.Checkout // by path: as they are now
}

func newCheckouts(where *survey, published, quiet bool) *checkoutsOf {
	doc := where.doc
	c := &checkoutsOf{t: where.t, doc: doc, where: where, quiet: quiet, said: map[string]bool{}, taken: map[string]project.Checkout{}}
	if !published {
		c.all = layer.CheckoutsOf(doc)
	}
	return c
}

// lookedAt: the same, for a command that only looks
func lookedAt(where *survey, published bool) *checkoutsOf {
	c := newCheckouts(where, published, true)
	c.looks, where.looks = true, true
	return c
}

// ready: an environment a command chose, made ready to be run: refused when it only runs from where it is declared, and
// with the checkouts it needs, in the document, each said once
func (c *checkoutsOf) ready(name string) error {
	env, ok := c.doc.Envs[name]
	if !ok { // ( `local`, which nobody declared )
		if name != "local" {
			return nil
		}
		if c.doc.Envs == nil {
			c.doc.Envs = map[string]project.Env{}
		}
	}
	if err := env.Elsewhere(name); err != nil {
		return err
	}
	if len(env.Takes) > 0 { // ( chosen twice )
		return nil
	}
	asked := env
	c.where.look(env)
	var onWindows []layer.Checkout // ( found on PYTHONPATH there: taken before it is lowered )
	if means.OnWindows(env, c.where.place(env)) {
		env.Asks, onWindows = c.all.DevelopOnWindows(env.Asks)
	}
	env, err := means.Lower(name, env, c.where.place(env))
	if err != nil {
		return err
	}
	env.Stack = c.doc.Folded(env.Stack) // ( a Windows it boots is reached as another machine )
	for _, w := range env.Without {
		c.say(name + " is made without " + w)
	}
	for _, p := range env.Found {
		c.say(name + " takes the machine's " + p)
	}
	c.where.sizes(env, asked)
	if err := c.where.spread(env, asked.Place); err != nil {
		return err
	}
	if c.where.ranged {
		f, err := c.where.facts(asked)
		if err != nil {
			return err
		}
		env.Cards = f.Cards
	}
	env, took, said := c.all.Dress(env)
	for _, s := range said {
		c.say(s)
	}
	for _, k := range append(onWindows, took...) {
		env.Takes = append(env.Takes, c.asItIs(k))
	}
	if env.InImage { // ( with the checkouts: what they need is in the image, they are not )
		if env, err = means.Carried(cmp.Or(env.Bare, name), env, c.where.place(asked)); err != nil {
			return err
		}
		c.say(name + " goes there in an image, made on " + layer.BuilderOf(env.Stack))
	}
	if ok || len(env.Stack) > 0 {
		c.doc.Envs[name] = env
	}
	if !c.looks {
		lockedAbove(c.t, c.doc, env)
	}
	return nil
}

// asItIs: a checkout with its commit, said
func (c *checkoutsOf) asItIs(k layer.Checkout) project.Checkout {
	if was, ok := c.taken[k.Path]; ok {
		return was
	}
	out := project.Checkout{Name: k.Name, Path: k.Path}
	out.Commit, out.Dirty = runinfo.Provenance(k.Path)
	c.taken[k.Path] = out
	at := "no commit"
	if out.Commit != nil {
		at = *out.Commit
	}
	if out.Dirty {
		at += ", changed since"
	}
	c.say("checkout " + k.Name + ": " + k.Rel + " ( " + at + " )")
	return out
}

func (c *checkoutsOf) say(s string) {
	if !c.quiet && !c.said[s] {
		c.said[s] = true
		c.t.Say("  " + s)
	}
}

// launchFiles: the files every push of a command sends, taken when it is given ( ADR 0046 ): the project's, and those of
// the directories that go with it
type launchFiles struct {
	project *filesync.Snapshot
	beside  map[string]besideFiles // by their paths from the root
}

// besideFiles: what a push brings of a directory beside the project, and those files as they were when the command was given
type besideFiles struct {
	sel  *filesync.Selection
	snap *filesync.Snapshot // nil: as they are when they are pushed
}

// takeFiles: the files of the project, and of the directories that go with it
func takeFiles(t *reach.Term, doc *project.Document, beside []string) (*launchFiles, error) {
	out := &launchFiles{beside: map[string]besideFiles{}}
	var err error
	if out.project, err = snapshotOf(doc); err != nil {
		return nil, err
	}
	for _, other := range beside {
		if _, had := out.beside[other]; had {
			continue
		}
		b, err := besideOf(t, doc, other)
		if err == nil {
			b.snap, err = filesync.TakeSnapshot(filepath.Join(doc.Root, other), besideStore(doc, other), b.sel)
		}
		if err != nil {
			out.release()
			return nil, err
		}
		out.beside[other] = b
	}
	return out, nil
}

func (f *launchFiles) release() {
	f.project.Release()
	for _, b := range f.beside {
		b.snap.Release()
	}
}

// besideStore: where the snapshots of a directory beside the project are kept, with the project's
func besideStore(doc *project.Document, other string) string {
	sum := sha256.Sum256([]byte(filepath.ToSlash(other)))
	return filepath.Join(doc.OutputsDir(), "state", "beside", filepath.Base(filepath.Join(doc.Root, other))+"-"+hex.EncodeToString(sum[:])[:8])
}

// besideOf: what a push brings of a directory beside the project: what it would bring of it as a project, by its own
// declarations; when these cannot be read here, all of it but what is never copied
func besideOf(t *reach.Term, doc *project.Document, other string) (besideFiles, error) {
	at := filepath.Join(doc.Root, other)
	if its, err := declarationsOf(t, at); err == nil {
		sel, err := projectSelection(its)
		return besideFiles{sel: sel}, err
	} else if !strings.HasPrefix(err.Error(), reach.ErrStopped.Error()) {
		t.Say("  " + other + ": its declarations are not read, all its files go: " + kit.FirstLine(err.Error()))
	}
	sel, err := filesync.NewSelection(runinfo.NotCopied, false, []filesync.Zone{{Pattern: "errand-outputs", Kind: "errand"}})
	return besideFiles{sel: sel}, err
}
