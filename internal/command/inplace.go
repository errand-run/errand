// A run of this machine ( ADR 0046, step 7 ): it has a place of its own, as a run elsewhere has, so that what it reads is
// what there was when the command was given, whatever is edited while it waits or runs. The place is laid from the launch's
// files by cloning them; what the project leaves out of its copies ( its data, its repository ) is linked, live.

package command

import (
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

// placedHere: whether the runs of a stack are in a place of this machine: those of a project, and not of a directory nobody
// said is one, nor of a place ( a command typed by a run, which has its own )
func placedHere(doc *project.Document, stack []project.Layer) bool {
	return !isElsewhere(stack) && (project.SaysProject(doc.Root) || project.IsProject(doc.Root)) && !filesync.InPlace(doc.Root)
}

// besideHere: the directories that go with the project in an environment of this machine, by their paths from the root
func besideHere(doc *project.Document, env project.Env) []string {
	var also []string
	for _, c := range env.Takes {
		if rel, err := filepath.Rel(doc.Root, c.Path); err == nil {
			also = append(also, rel)
		}
	}
	return layer.Beside(env.Stack, nil, also)
}

// placeHere: a place of this machine, made the files of the command, held by this launch -> it, or how the command ends
func (r aRun) placeHere() (*placed, int) {
	at, err := layHere(r.doc, besideHere(r.doc, r.env), r.o.files)
	if err != nil {
		return nil, r.notStarted("no place for the run here: " + err.Error())
	}
	return at, 0
}

func layHere(doc *project.Document, beside []string, files *launchFiles) (*placed, error) {
	sel, err := projectSelection(doc)
	if err != nil {
		return nil, err
	}
	layout := filesync.PlaceLayout(doc.Root, beside)
	ask := filesync.PlaceAsk{Key: filesync.PlaceKey("here:"+system.MachineID(), doc.Root, layout, beside), Layout: layout, Beside: beside,
		Outputs: doc.OutputsDir(), Live: doc.Root, ID: kit.RandomID()}
	root, err := filesync.TakePlace(ask)
	if err != nil {
		return nil, err
	}
	at := &placed{root: root, hold: ask.ID}
	if _, err = filesync.LayPlace(files.project, root, sel); err == nil {
		for _, other := range beside {
			b := files.beside[other]
			if _, err = filesync.LayPlace(b.snap, filepath.Join(root, filepath.FromSlash(other)), b.sel); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = filesync.LinkAround(root)
	}
	if err != nil {
		at.release()
		return nil, err
	}
	return at, nil
}

// sharedPlace: the place a run goes to: the one the command reached for it, while no run ran in it yet; one the command shares
// while its runs wait ( --batch, -j ); else another, by `get` ( ADR 0046 )
func (r aRun) sharedPlace(key string, get func() (*placed, int)) (*placed, int) {
	at, together := r.placed, r.share != nil && (r.o.batch || r.o.jobs > 1)
	if together {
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
	if at != nil {
		return at, 0
	}
	at, code := get()
	if at == nil {
		r.share.launched()
		return nil, code
	}
	if together {
		r.share.mu.Lock()
		r.share.places[key] = at
		r.share.mu.Unlock()
	}
	return at, 0
}

// launchedIn: a run of the command was launched into a place, or refused there: the run holds it now
func (r aRun) launchedIn(at *placed) {
	atomic.AddInt32(&at.launched, 1)
	if r.share == nil || !(r.o.batch || r.o.jobs > 1) {
		at.release()
	}
	r.share.launched()
}

// fromRoot: the target of a run, from the project's root when it is in it -> it, "" for what is no file of the project
func (r aRun) fromRoot() string {
	first := r.words[0]
	if !filepath.IsAbs(first) {
		first = filepath.Join(r.cwd, first)
	}
	if r.as != "" || !kit.IsFile(first) {
		return ""
	}
	rel, err := filepath.Rel(r.doc.Root, first)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}
