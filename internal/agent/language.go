// What a language's own site and its own tool bring to an environment ( ADR 0057 ): an archive unpacked in errand's store, and what
// the project's files say, installed by the language's tool before a run.

package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/errand-run/errand/internal/data"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// ofLanguage: how such a layer is made sure of, and how it is
type ofLanguage interface {
	ensure() error
	state() string
}

func (s setting) ofLanguage(a layer.Artefact, stack []project.Layer) (ofLanguage, bool) {
	switch a.Layer.Type() {
	case "Archive":
		return archive{s, a}, true
	case "Prepare":
		return prepared{s, a, stack}, true
	case "Build":
		return built{s, a, stack}, true
	case "ModuleVenv":
		return moduleVenv{s, a, stack}, true
	}
	return nil, false
}

// ── an archive, unpacked once on a machine ───────────────────────────────────

type archive struct {
	setting
	a layer.Artefact
}

func (x archive) state() string {
	if layer.ArchiveID(x.a.Layer) == "" || !complete(layer.ArchivePrefix(x.a.Layer)) {
		return "not built"
	}
	return "ok"
}

func (x archive) ensure() error {
	l, prefix := x.a.Layer, layer.ArchivePrefix(x.a.Layer)
	id := layer.ArchiveID(l)
	if id == "" {
		return fmt.Errorf("%s: where it is to be fetched from is not known", x.a.Name)
	}
	if !complete(prefix) {
		if x.dryRun {
			x.say("    would fetch " + x.a.Name + " ( " + l.String("url") + " )")
			return nil
		}
		if err := x.unpacked(id, prefix); err != nil {
			return fmt.Errorf("%s: %w", x.a.Name, err)
		}
	}
	if x.dryRun {
		return nil
	}
	_ = updateStore("archive", id, func(r *storeRecord) { r.Used = nowSaid() })
	return layer.WriteRef(x.root, l, layer.MambaRef{Root: filepath.Clean(x.root), Name: x.a.Name, ID: id, Prefix: prefix, Seen: nowSaid()})
}

// unpacked: the archive fetched, checked against its hash, and unpacked beside its place before it takes it
func (x archive) unpacked(id, prefix string) error {
	release, _, err := x.holdAt(prefix+".lock", x.a.Name, id)
	if err != nil {
		return err
	}
	defer release()
	if complete(prefix) {
		return nil // somebody did it meanwhile
	}
	x.say("  fetching " + x.a.Name)
	file, err := x.fetched(x.a.Layer.String("url"), x.a.Layer.String("sha256"))
	if err != nil {
		return err
	}
	aside := prefix + ".part"
	_ = os.RemoveAll(aside)
	if err := os.MkdirAll(aside, 0o755); err != nil {
		return err
	}
	if code, said := x.started(&exec.Cmd{Path: tarPath(), Args: []string{"tar", "-xf", file, "-C", aside}}, nil); code != 0 {
		_ = os.RemoveAll(aside)
		return fmt.Errorf("%s could not be unpacked ( tar, exit %d ) %s", file, code, kit.EndOf(said, 400))
	}
	if err := kit.WriteRecord(filepath.Join(aside, builtMark), map[string]any{"id": id, "made": nowSaid()}); err != nil {
		return err
	}
	_ = os.RemoveAll(prefix) // ( left without its mark: never complete )
	if err := os.Rename(aside, prefix); err != nil {
		return err
	}
	return writeStore(storeRecord{Kind: "archive", ID: id, Dir: id, Made: nowSaid(), By: whoBuilds(), Used: nowSaid()})
}

func tarPath() string {
	if p, err := exec.LookPath("tar"); err == nil {
		return p
	}
	return "tar"
}

// fetched: a file of the internet, checked against its hash, by whatever way this machine has to it ( ADR 0045 )
func (s setting) fetched(url, sha string) (string, error) {
	got, err := data.Ensure(data.Request{Address: url, SHA256: sha, Root: s.root, Environ: s.environ, Wait: s.want != nil},
		data.Hooks{Say: s.say, Want: s.want, Stop: s.stop})
	return got.Path, err
}

// ── what the project's files say, installed by the language's own tool ───────

type prepared struct {
	setting
	a     layer.Artefact
	stack []project.Layer
}

// around: the layers it is done in: those before it, on this machine
func (x prepared) around() []project.Layer { return aroundOf(x.stack, x.a.Layer) }

// aroundOf: the layers before one of a stack, on this machine: what it is made in
func aroundOf(stack []project.Layer, of project.Layer) []project.Layer {
	var out []project.Layer
	for _, l := range stack {
		if l.Type() == of.Type() && fmt.Sprint(l) == fmt.Sprint(of) {
			break
		}
		if l.Type() != "Ssh" && l.Type() != "Slurm" && !layer.IsContainer(l) {
			out = append(out, l)
		}
	}
	return out
}

// lockFile: the file the tool writes, from the root
func (x prepared) lockFile() string { return x.a.Layer.String("lock") }

// fingerprint: what was installed: what the files say, and what installed it
func (x prepared) fingerprint() string {
	h := sha256.New()
	fmt.Fprintf(h, "%v\x00%s\x00", x.a.Layer.Strings("command"), layer.Describe(x.around()))
	for _, rel := range append(x.a.Layer.Strings("files"), x.lockFile()) {
		text, err := os.ReadFile(filepath.Join(x.root, rel))
		fmt.Fprintf(h, "%s\x00%v\x00%s\x00", rel, err == nil, text)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (x prepared) record() string { return filepath.Join(x.records(), x.a.Slug()+".json") }

func (x prepared) done() bool {
	r := readBuild(x.record())
	return r.Built != nil && r.Built.Fingerprint == x.fingerprint()
}

func (x prepared) state() string {
	if x.done() {
		return "ok"
	}
	if readBuild(x.record()).Built != nil {
		return "stale"
	}
	return "not built"
}

func (x prepared) ensure() error {
	if !x.force && x.done() {
		return nil
	}
	shown := words(layer.PrepareCommand(x.a.Layer, x.ctx()).Argv...)
	if x.dryRun {
		x.say("    would run: " + shown)
		return nil
	}
	release, waited, err := x.holdAt(filepath.Join(x.records(), x.a.Slug()+".lock"), x.a.Name, "")
	if err != nil {
		return err
	}
	defer release()
	if waited && x.done() {
		return nil
	}
	_, missing := os.Stat(filepath.Join(x.root, x.lockFile()))
	x.say("  installing " + x.a.Name)
	x.say("    $ " + shown)
	if err := x.run(); err != nil {
		return err
	}
	if missing != nil {
		x.handBack()
	}
	return kit.WriteRecord(x.record(), buildRecord{V: 1, Built: &builtInfo{Fingerprint: x.fingerprint(), Origin: "built", Date: nowSaid(), By: whoBuilds()}})
}

func (x prepared) run() error {
	ctx := x.ctx()
	c, err := layer.Wrap(x.around(), layer.PrepareCommand(x.a.Layer, ctx), ctx)
	if err != nil {
		return err
	}
	environ := slices.Clone(x.environ)
	for k, v := range c.Env {
		environ = append(environ, k+"="+v)
	}
	program, err := kit.LookIn(c.Argv[0], environ, x.root)
	if err != nil {
		return fmt.Errorf("%s: %s is not there", x.a.Name, c.Argv[0])
	}
	logPath := filepath.Join(x.records(), x.a.Slug()+".log")
	log, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer log.Close()
	if code, _ := x.started(&exec.Cmd{Path: program, Args: c.Argv, Env: environ}, log); code != 0 {
		said, _ := os.ReadFile(logPath)
		return errors.New(fmt.Sprintf("failed while installing %s ( exit %d; its output: %s )\n", x.a.Name, code, logPath) + kit.EndOf(string(said), 800))
	}
	return nil
}

// handBack: the language's own lock, written where it ran, is the project's: whoever drives puts it there
func (x prepared) handBack() {
	text, err := os.ReadFile(filepath.Join(x.root, x.lockFile()))
	if err == nil && x.tell != nil {
		x.tell(map[string]any{"lock": map[string]any{"file": x.lockFile(), "text": string(text)}})
	}
}
