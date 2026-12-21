// A venv over the Python of a module of a cluster ( ADR 0057, step 6 ): made in the store with the module loaded, from wheels fetched as
// data are -- relayed where the machine has no internet -- and installed without the network. What the module has already is neither
// fetched nor installed again; what one works on is found from a `.pth`, as in an image errand makes, with nothing to build it.

package agent

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
)

type moduleVenv struct {
	setting
	a     layer.Artefact
	stack []project.Layer
}

func (x moduleVenv) prefix() string { return layer.ModuleVenvPrefix(x.a.Layer, x.root) }

func (x moduleVenv) state() string {
	if complete(x.prefix()) {
		return "ok"
	}
	return "not built"
}

func (x moduleVenv) ensure() error {
	prefix := x.prefix()
	if !complete(prefix) {
		if x.dryRun {
			x.say(fmt.Sprintf("    would make %s, with %d wheels", x.a.Name, len(layer.ModuleVenvWheels(x.a.Layer))))
			return nil
		}
		if err := x.made(prefix); err != nil {
			return fmt.Errorf("%s: %w", x.a.Name, err)
		}
	}
	if x.dryRun {
		return nil
	}
	id := filepath.Base(prefix)
	_ = updateStore("venv", id, func(r *storeRecord) { r.Used = nowSaid() })
	return layer.WriteRef(x.root, x.a.Layer, layer.MambaRef{Root: filepath.Clean(x.root), Name: x.a.Name, ID: id, Prefix: prefix, Seen: nowSaid()})
}

// made: the venv, by one at a time: over the module's Python, what pip is asked installed from the wheels, what one works on found
func (x moduleVenv) made(prefix string) error {
	id := filepath.Base(prefix)
	release, _, err := x.holdAt(prefix+".lock", x.a.Name, id)
	if err != nil {
		return err
	}
	defer release()
	if complete(prefix) {
		return nil // somebody did it meanwhile
	}
	x.say("  making " + x.a.Name)
	has, err := x.moduleHas()
	if err != nil {
		return err
	}
	wheels := prefix + ".wheels" // ( links to the copies of the data, for pip's --find-links )
	defer os.RemoveAll(wheels)
	if err := x.wheelhouse(wheels, has); err != nil {
		return err
	}
	_ = os.RemoveAll(prefix) // ( left without its mark: never complete )
	if _, err := x.inModule("the venv could not be made", "python", "-m", "venv", "--system-site-packages", prefix); err != nil {
		return err
	}
	if err := x.installed(prefix, wheels); err != nil {
		_ = os.RemoveAll(prefix)
		return err
	}
	if err := kit.WriteRecord(filepath.Join(prefix, builtMark), map[string]any{"id": id, "module": x.a.Layer.String("module"), "made": nowSaid()}); err != nil {
		return err
	}
	return writeStore(storeRecord{Kind: "venv", ID: id, Dir: id, Made: nowSaid(), By: whoBuilds(), Used: nowSaid()})
}

// installed: in the venv, what pip is asked, from the wheels alone -- what the module has is kept as it is --, and what one works on
func (x moduleVenv) installed(prefix, wheels string) error {
	if pip := x.a.Layer.Strings("pip"); len(pip) > 0 {
		install := append([]string{filepath.Join(prefix, "bin", "python"), "-m", "pip", "install", "--no-index", "--find-links", wheels,
			"--disable-pip-version-check", "--no-input"}, pip...)
		if _, err := x.inModule("pip could not install what the module lacks", install...); err != nil {
			return err
		}
	}
	return x.developed(prefix)
}

// moduleHas: what the module's Python is, and its packages, as it says it now -- the version it was chosen for
func (x moduleVenv) moduleHas() (project.Provided, error) {
	said, err := x.inModule("the module's Python said nothing", "sh", "-c", means.PythonSays(""))
	if err != nil {
		return project.Provided{}, err
	}
	has, ok := means.PythonSaid(said)
	if !ok {
		return has, errors.New("the module's Python said nothing: " + kit.EndOf(said, 400))
	}
	if chosen := x.a.Layer.String("python"); has.Version != chosen {
		return has, fmt.Errorf("the module gives Python %s now, not %s as when it was chosen: `errand setup --update` chooses again", has.Version, chosen)
	}
	return has, nil
}

// wheelhouse: the wheels pip installs from, in one directory, each fetched by whatever way this machine has to it ( ADR 0045 ) -- but
// those of what the module has already, at that version or with no version asked
func (x moduleVenv) wheelhouse(dir string, has project.Provided) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	unversioned := map[string]bool{}
	for _, r := range x.a.Layer.Strings("pip") {
		if name, version := means.Requirement(r); version == "" {
			unversioned[name] = true
		}
	}
	for _, w := range layer.ModuleVenvWheels(x.a.Layer) {
		there, had := has.Packages[w.Name]
		if had && (unversioned[w.Name] || withoutLocal(there) == withoutLocal(w.Version)) {
			continue
		}
		at := filepath.Join(dir, w.File())
		if kit.Exists(at) {
			continue
		}
		got, err := x.fetched(w.URL, w.SHA256)
		if err != nil {
			return fmt.Errorf("the wheel of %s %s: %w", w.Name, w.Version, err)
		}
		if err := os.Symlink(got, at); err != nil {
			return err
		}
	}
	return nil
}

// developed: what one works on, found from a `.pth` of where Python imports it from
func (x moduleVenv) developed(prefix string) error {
	roots := layer.DevelopRoots(x.a.Layer, x.root)
	sites := sitePackages(prefix)
	if len(roots) == 0 || len(sites) == 0 {
		return nil
	}
	return os.WriteFile(filepath.Join(sites[0], "errand-develop.pth"), []byte(strings.Join(roots, "\n")+"\n"), 0o644)
}

// inModule: a command with the module loaded, as the layers before the venv make it -> what it said; `failing` says what did not
// happen when it fails
func (x moduleVenv) inModule(failing string, argv ...string) (string, error) {
	ctx := x.ctx()
	c, err := layer.Wrap(aroundOf(x.stack, x.a.Layer), layer.Command{Argv: argv, Env: map[string]string{}}, ctx)
	if err != nil {
		return "", err
	}
	environ := slices.Clone(x.envOrMine())
	for k, v := range c.Env {
		environ = append(environ, k+"="+v)
	}
	program, err := kit.LookIn(c.Argv[0], environ, x.root)
	if err != nil {
		return "", fmt.Errorf("%s is not there", c.Argv[0])
	}
	var said strings.Builder
	if code, _ := x.started(&exec.Cmd{Path: program, Args: c.Argv, Env: environ}, &said); code != 0 {
		return said.String(), fmt.Errorf("%s ( exit %d ): %s", failing, code, kit.EndOf(said.String(), 800))
	}
	return said.String(), nil
}

// withoutLocal: a version without its local part: 2.13.0+cu132 -> 2.13.0
func withoutLocal(v string) string {
	v, _, _ = strings.Cut(v, "+")
	return v
}
