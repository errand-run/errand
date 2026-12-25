package data

import (
	"os"
	"path/filepath"

	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/kit"
)

// TakeOn: data at an errand:// address that a run of another agent waits for ( a node's, which no link joins to its
// login node; a container's, under the machine's agent ), made this agent's own: copied here as one of its own runs'
// would be -- by a way it has, else asking whoever follows its runs in turn -- then answered where the run waits. The
// copies are on the disk they share, and the run takes its copy from there ( waitVia ). `h.Stop` closes when the run
// gives up: what is being copied goes on, the agent's.
func TakeOn(w download.Want, h Hooks) {
	s, err := Ensure(Request{Address: w.URL, SHA256: w.SHA256, Root: w.Project, Wait: true}, h)
	why := ""
	if err != nil {
		why = err.Error()
	}
	if w.Answer == "" || err == errStopped { // ( given up: nobody reads it )
		return
	}
	_ = os.MkdirAll(filepath.Dir(w.Answer), 0o755)
	_ = kit.WriteRecord(w.Answer, download.AnswerBody(s.SHA256, why))
}

// Errand: whether a request is for data at an errand:// address, as opposed to a file of the internet
func Errand(w download.Want) bool {
	a, err := Parse(w.URL)
	return err == nil && a.Scheme == "errand"
}
