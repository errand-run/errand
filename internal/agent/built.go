// What a project builds, built on this machine ( ADR 0057 ): its sources fetched as data are ( a git commit as an archive, relayed
// where there is no internet ), unpacked into a scratch directory, the project's recipe run there in the layers before it, into the
// prefix the layer names. One builds, the others wait; what is built is never changed, and the scratch goes once it is done.

package agent

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

type built struct {
	setting
	a     layer.Artefact
	stack []project.Layer
}

func (x built) prefix() string { return layer.BuildPrefix(x.a.Layer) }
func (x built) id() string     { return filepath.Base(x.prefix()) }

func (x built) state() string {
	if layer.BuildDone(x.a.Layer) {
		return "ok"
	}
	return "not built"
}

func (x built) ensure() error {
	if !layer.BuildDone(x.a.Layer) {
		if x.dryRun {
			x.say("    would build " + x.a.Name)
			return nil
		}
		if err := x.build(); err != nil {
			return fmt.Errorf("%s: %w", x.a.Name, err)
		}
	}
	if x.dryRun {
		return nil
	}
	return updateStore("build", x.id(), func(r *storeRecord) { r.Used = nowSaid() })
}

// build: under its lock, the sources put together, then the recipe run -- or, with none, the sources are the result
func (x built) build() error {
	prefix := x.prefix()
	release, _, err := x.holdAt(prefix+".lock", x.a.Name, x.id())
	if err != nil {
		return err
	}
	defer release()
	if layer.BuildDone(x.a.Layer) {
		return nil // built by another meanwhile
	}
	scratch := prefix + ".sources"
	_ = os.RemoveAll(scratch)
	defer os.RemoveAll(scratch) // ( what is temporary goes by itself )
	if err := x.sources(scratch); err != nil {
		return err
	}
	_ = os.RemoveAll(prefix) // ( left without its mark: never whole )
	if !layer.BuildRuns(x.a.Layer) {
		if err := os.Rename(scratch, prefix); err != nil {
			return err
		}
	} else {
		if err := os.MkdirAll(prefix, 0o755); err != nil {
			return err
		}
		if err := x.recipe(scratch, prefix); err != nil {
			_ = os.RemoveAll(prefix)
			return err
		}
	}
	if err := kit.WriteRecord(layer.BuildMark(x.a.Layer), map[string]any{"id": x.id(), "made": nowSaid()}); err != nil {
		return err
	}
	return writeStore(storeRecord{Kind: "build", ID: x.id(), Dir: x.id(), Made: nowSaid(), By: whoBuilds(), Used: nowSaid()})
}

// sources: each put at its place in the scratch -- an archive unpacked ( its one directory stripped ), a directory of the project
// copied
func (x built) sources(scratch string) error {
	for _, raw := range x.a.Layer["sources"].([]any) {
		s, _ := raw.(map[string]any)
		at := filepath.Join(scratch, filepath.FromSlash(kit.Text(s["at"])))
		if err := os.MkdirAll(at, 0o755); err != nil {
			return err
		}
		if dir := kit.Text(s["path"]); dir != "" {
			if err := x.copied(filepath.Join(x.root, filepath.FromSlash(dir)), at); err != nil {
				return err
			}
			continue
		}
		x.say("  fetching the sources of " + x.a.Name + inside(kit.Text(s["at"])))
		file, err := x.fetched(kit.Text(s["address"]), kit.Text(s["sha256"]))
		if err != nil {
			return err
		}
		if err := unpackStripped(x.setting, file, at); err != nil {
			return err
		}
	}
	return nil
}

// inside: where more sources go, as it is said
func inside(at string) string {
	if at == "" {
		return ""
	}
	return " ( " + at + " )"
}

// copied: a directory of the project, as it is, into the scratch
func (x built) copied(from, to string) error {
	if code, said := x.started(&exec.Cmd{Path: "/bin/sh", Args: []string{"sh", "-c", `cd "$1" && tar -cf - --exclude=.git . | tar -xf - -C "$2"`, "sh", from, to}}, nil); code != 0 {
		return fmt.Errorf("%s could not be copied ( exit %d ) %s", from, code, kit.EndOf(said, 300))
	}
	return nil
}

// unpackStripped: an archive unpacked into a directory; when all of it is in one directory, that one's contents
func unpackStripped(s setting, file, into string) error {
	aside := into + ".unpacking"
	_ = os.RemoveAll(aside)
	defer os.RemoveAll(aside)
	if err := os.MkdirAll(aside, 0o755); err != nil {
		return err
	}
	if code, said := s.started(&exec.Cmd{Path: tarPath(), Args: []string{"tar", "-xf", file, "-C", aside}}, nil); code != 0 {
		return fmt.Errorf("%s could not be unpacked ( tar, exit %d ) %s", file, code, kit.EndOf(said, 400))
	}
	top := aside
	if entries, _ := os.ReadDir(aside); len(entries) == 1 && entries[0].IsDir() {
		top = filepath.Join(aside, entries[0].Name())
	}
	entries, err := os.ReadDir(top)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(top, e.Name()), filepath.Join(into, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// around: the layers it is built in: those before it, on this machine
func (x built) around() []project.Layer {
	var out []project.Layer
	for _, l := range x.stack {
		if l.Type() == "Build" && layer.BuildID(l) == layer.BuildID(x.a.Layer) {
			break
		}
		if l.Type() != "Ssh" && l.Type() != "Slurm" && !layer.IsContainer(l) {
			out = append(out, l)
		}
	}
	return out
}

// recipe: the project's, run in the sources, told where they are and where to install; its output kept in the records
func (x built) recipe(sources, prefix string) error {
	ctx := x.ctx()
	argv := layer.PrepareCommand(project.Layer{"command": x.a.Layer["run"]}, ctx).Argv
	c, err := layer.Wrap(x.around(), layer.Command{Argv: argv, Env: map[string]string{}}, ctx)
	if err != nil {
		return err
	}
	environ := slices.Clone(x.environ)
	for k, v := range c.Env {
		environ = append(environ, k+"="+v)
	}
	environ = append(environ, "ERRAND_SOURCES="+sources, "ERRAND_PREFIX="+prefix, "ERRAND_CPUS="+strconv.Itoa(x.cpus()))
	if x.a.Layer["native"] == true {
		for _, name := range []string{"CFLAGS", "CXXFLAGS"} {
			was, _ := kit.EnvOf(environ, name)
			environ = append(environ, name+"="+strings.TrimSpace(was+" -march=native"))
		}
	}
	program, err := kit.LookIn(c.Argv[0], environ, x.root)
	if err != nil {
		return fmt.Errorf("%s is not there", c.Argv[0])
	}
	logPath := filepath.Join(x.records(), x.a.Slug()+".log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	log, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer log.Close()
	x.say("  building " + x.a.Name)
	x.say("    $ " + words(c.Argv...))
	cmd := &exec.Cmd{Path: program, Args: c.Argv, Env: environ}
	if code, _ := x.startedIn(cmd, sources, log); code != 0 {
		said, _ := os.ReadFile(logPath)
		return errors.New(fmt.Sprintf("its recipe failed ( exit %d; its output: %s )\n", code, logPath) + kit.EndOf(string(said), 1200))
	}
	return nil
}

// cpus: how many processors a build takes: the run's, else this machine's
func (x built) cpus() int {
	if x.setting.cpus > 0 {
		return x.setting.cpus
	}
	return runtime.NumCPU()
}
