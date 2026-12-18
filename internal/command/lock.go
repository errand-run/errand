// The project's lock ( ADR 0044 ): a machine that resolves an environment of errand's says what it came to, and the side
// that drives the command writes it into `errand-envs.lock`, where the next push carries it. Only this side writes it:
// a file of the project changed over there would stop the next push ( ADR 0038 ).
//
// Only a project that asks for it has one ( `errand.project( lock = True )`, ADR 0057 ), or one that has the file already: elsewhere,
// each machine keeps what it took, in its store, until the declaration changes or `errand setup --update`.

package command

import (
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/system"
)

// lockTaker: what writes a resolution said by an agent into the lock of the project `doc` declares -- nil without one
func lockTaker(t *reach.Term, doc *project.Document) func(any) {
	if doc == nil || doc.Root == "" {
		return nil
	}
	return func(payload any) {
		var got struct {
			Declaration string           `json:"declaration"`
			Name        string           `json:"name"`
			Project     string           `json:"project"` // the directory it was deduced from ( ADR 0054 ): its lock is there
			Resolution  layer.Resolution `json:"resolution"`
			File        string           `json:"file"` // a language's own lock, as its tool wrote it, and its text
			Text        string           `json:"text"`
		}
		if reach.DecodeInto(payload, &got) == nil && got.File != "" {
			takeFile(t, doc, got.File, got.Text)
			return
		}
		if got.Declaration == "" || got.Resolution.ID == "" || !locks(doc) {
			return
		}
		at := filepath.Join(doc.Root, filepath.FromSlash(got.Project))
		// read, added to and written by one command at a time: two that resolve at once each keep the other's
		release, _, err := dirlock.Take(lockOfLock(doc), dirlock.Me(layer.LockName, ""), dirlock.How{Wait: time.Minute})
		if err == nil {
			defer release()
		}
		lock, err := layer.ReadLock(at)
		if err != nil {
			t.Say("errand: " + err.Error() + ": the resolution of " + got.Name + " is not written down")
			return
		}
		added := lock.Add(got.Declaration, got.Name, got.Resolution)
		pruned := false
		if current, ok := mambaDeclared(doc, at); ok {
			pruned = lock.Keep(current)
		}
		if !added && !pruned {
			return
		}
		if err := lock.Write(at); err != nil {
			t.Say("errand: " + layer.LockName + " could not be written: " + err.Error())
			return
		}
		if added {
			t.Say("  " + got.Name + ": resolved on " + got.Resolution.Resolved[len("2006-01-02 on "):] + ", written into " + path.Join(got.Project, layer.LockName) + " ( to commit )")
		}
	}
}

// locks: whether the project keeps what its environments come to in `errand-envs.lock`: it asks for it, or has one already
func locks(doc *project.Document) bool {
	_, err := os.Stat(filepath.Join(doc.Root, layer.LockName))
	return doc.Lock || err == nil
}

// mambaDeclared: the declarations of every environment of errand's the project has whose lock is in `at`, each for every place it
// can be on ( `errand.when` ), with the checkouts it takes and without ( `--no-checkout` ) -> false when one cannot be read here, and nothing is to be taken out of the lock
func mambaDeclared(doc *project.Document, at string) (map[string]bool, bool) {
	out := map[string]bool{}
	all := layer.CheckoutsOf(doc)
	for name, env := range doc.Envs {
		places, known := means.Variants(name, env)
		if !known {
			return nil, false
		}
		for _, env := range places {
			with, _, _ := all.Dress(env)
			for _, stack := range [][]project.Layer{env.Stack, env.Prepare, with.Stack, with.Prepare} {
				for _, l := range locked(doc, stack, at) {
					d, err := layer.DeclarationOf(l, doc.Root)
					if err != nil {
						return nil, false
					}
					out[d.Hash()] = true
				}
			}
		}
	}
	return out, true
}

// locked: the layers of a stack whose resolutions are in the lock of `at`
func locked(doc *project.Document, stack []project.Layer, at string) []project.Layer {
	var out []project.Layer
	for _, l := range stack {
		if _, own := layer.UvLocked(l, doc.Root); layer.StoreOwned(l) && !own && layer.LockDir(doc.Root, l) == at {
			out = append(out, l)
		}
	}
	return out
}

// lockedAbove: an environment declared above the project, whose lock there says what it came to: said in the project's as well,
// which goes with it, rather than resolved again to other versions
func lockedAbove(t *reach.Term, doc *project.Document, env project.Env) {
	if env.Above == "" || !locks(doc) {
		return
	}
	var above *layer.Lock
	for _, stack := range [][]project.Layer{env.Stack, env.Prepare} {
		for _, l := range locked(doc, stack, doc.Root) {
			d, err := layer.DeclarationOf(l, doc.Root)
			if err != nil {
				continue
			}
			if above == nil {
				if above, err = layer.ReadLock(env.Above); err != nil {
					return
				}
			}
			if e := above.Envs[d.Hash()]; e != nil {
				takeLocked(t, doc, d.Hash(), e)
			}
		}
	}
}

// takeLocked: the resolutions of a declaration, written into the project's lock when it has none of it
func takeLocked(t *reach.Term, doc *project.Document, decl string, from *layer.LockedDecl) {
	release, _, err := dirlock.Take(lockOfLock(doc), dirlock.Me(layer.LockName, ""), dirlock.How{Wait: time.Minute})
	if err == nil {
		defer release()
	}
	lock, err := layer.ReadLock(doc.Root)
	if err != nil || lock.Envs[decl] != nil {
		return
	}
	lock.Envs[decl] = from
	if err := lock.Write(doc.Root); err != nil {
		t.Say("errand: " + layer.LockName + " could not be written: " + err.Error())
	}
}

// lockOfLock: what is held to write the project's lock: two that resolve at once each keep the other's
func lockOfLock(doc *project.Document) string {
	return filepath.Join(doc.OutputsDir(), "state", "envs-lock.lock")
}

// takeFile: the lock a language's own tool wrote where the project had none ( `Manifest.toml`, ADR 0057 ), put in the project. One
// that is there by now is whoever wrote it's
func takeFile(t *reach.Term, doc *project.Document, file, text string) {
	if !filepath.IsLocal(filepath.FromSlash(file)) {
		return
	}
	at := filepath.Join(doc.Root, filepath.FromSlash(file))
	if _, err := os.Stat(at); err == nil {
		return
	}
	if err := system.WriteWhole(at, []byte(text), 0o644); err != nil {
		t.Say("errand: " + file + " could not be written: " + err.Error())
		return
	}
	t.Say("  " + file + ": written ( to commit )")
}
