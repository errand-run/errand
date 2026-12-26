// Package project reads what a project declares ( ADR 0031 ): the `errand-conf.py` files, evaluated by errand's Python where
// a command is typed, as one JSON document. This program never reads a project's file itself; a command that changes
// nothing starts no Python: the document is kept beside the project's state, with what it was made from.
package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/errand-run/errand/internal/system"
	"github.com/errand-run/errand/lib"
)

// Layer is one layer of a stack, as written: `{ "type": …, its fields }`.
type Layer map[string]any

func (l Layer) Type() string { t, _ := l["type"].(string); return t }

func (l Layer) String(name string) string { s, _ := l[name].(string); return s }

func (l Layer) Strings(name string) []string {
	raw, _ := l[name].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

// Env is where work runs: what it needs ( `Asks` ) until it is known where, then a stack of layers, read outside in; and the
// tags saying what it is.
type Env struct {
	Asks      *Asks          `json:"asks"` // by its modules ( ADR 0057 ), which `means.Lower` turns into layers
	On        string         `json:"-"`    // the machine it was asked on, `--on`
	At        string         `json:"-"`    // the machine or the node it was put on
	Place     string         `json:"-"`    // the same, until its layers say it
	Bare      string         `json:"-"`    // what it is called wherever it is put: `torch`, of `lmo-torch`
	Without   []string       `json:"-"`    // the modules it was made without there, and why
	Found     []string       `json:"-"`    // the programs of that place it takes as they are
	UsesCard  bool           `json:"-"`    // it can use a card, and there is one
	CardShare string         `json:"-"`    // of each, what a run takes when it says nothing; "": the whole card
	InImage   bool           `json:"-"`
	Image     string         `json:"-"` // the image it goes in, one named ( `errand.add_image` ); "": errand's own    // its environment goes there in an image errand makes ( `means.Carried` )
	Cards     int            `json:"-"` // how many there are, for a run that takes as many as it can
	Stack     []Layer        `json:"stack"`
	Prepare   []Layer        `json:"prepare"`
	Tags      map[string]any `json:"tags"`
	Tools     map[string]any `json:"tools"`
	Needs     map[string]any `json:"needs"`
	Provided  bool           `json:"provided"`
	From      string         `json:"from,omitempty"` // the file of the project it was deduced from ( ADR 0054 )
	// declared above the project ( ADR 0055 ): in which directory; and what of that directory it names, which a run of
	// this project does not bring: it runs only from there
	Above string `json:"above,omitempty"`
	Bound string `json:"bound,omitempty"`
	// what was taken for true of a node nobody has seen, which a run checks as it arrives there
	Assumes map[string]bool `json:"-"`
	// the checkouts it takes, for the command that chose it ( ADR 0056 )
	Takes []Checkout `json:"takes,omitempty"`
}

type File struct {
	Path   string  `json:"path"`
	Size   int64   `json:"size"`
	Mtime  float64 `json:"mtime"`
	SHA256 string  `json:"sha256"`
}

type Settings struct {
	Src       []string          `json:"src"`
	Exclude   []string          `json:"exclude"`
	Build     string            `json:"build"`
	BuildsDir *string           `json:"builds_directory"`
	Zones     map[string]string `json:"zones"`
	Output    string            `json:"output"`
	Open      bool              `json:"open"`
}

type NotData struct {
	Where string `json:"where"`
	Why   string `json:"why"`
}

// Checkout: a working copy, and its name: the one it was given, if any. Of one a run took: what it was then
type Checkout struct {
	Path   string  `json:"path"`
	Name   string  `json:"name"`
	Commit *string `json:"commit,omitempty"`
	Dirty  bool    `json:"dirty,omitempty"`
}

// Document is everything a project declares.
type Document struct {
	V            int                `json:"v"`
	Writer       string             `json:"writer"` // errand's Python that wrote it, by its contents ( `lib.Key` )
	Root         string             `json:"root"`
	Errand       string             `json:"errand"`
	Files        []File             `json:"files"`
	Settings     Settings           `json:"settings"`
	DefaultEnv   string             `json:"default_env"`
	FirstEnv     string             `json:"first_env"` // the default, when none is named
	DefaultRun   any                `json:"default_run"`
	Lock         bool               `json:"lock"`        // `errand.project( lock = True )`: the versions in `errand-envs.lock`, the same everywhere
	LocalStore   string             `json:"local_store"` // `errand.local_store`, as said ( ADR 0050 ); "": ~/.cache/errand
	Envs         map[string]Env     `json:"envs"`
	NamedImages  map[string]Image   `json:"images"`        // the images one names, by name ( `errand.add_image`, ADR 0057 )
	Machines     map[string][]Layer `json:"machines"`      // where work can run, by name ( ADR 0052 ): machines, and nodes
	MachineOrder []string           `json:"machine_order"` // their names as declared, in that order
	Offers       map[string]Offer   `json:"offers"`        // what is said of those that are an `errand.Machine` ( ADR 0057 )
	Checkouts    []Checkout         `json:"checkouts"`     // where one's working copies are ( ADR 0056 )
	Uses         []string           `json:"uses"`          // those the project says it needs
	Values       map[string]any     `json:"values"`        // the plain values of the files, which a run is given
	Runners      map[string]Runner  `json:"runners"`
	NotData      []NotData          `json:"not_data"`
	// the surroundings it was read in: those of whoever typed the command ( nil: this process's )
	environ []string
	// the environments as declared, before a Windows is folded into them: what `On` puts a machine in front of
	bare map[string]Env
}

// Within: the document, as read in those surroundings ( where errand writes for the project may be said there )
func (d *Document) Within(environ []string) *Document {
	d.environ = environ
	return d
}

// lookup: a variable, in some surroundings -- the last said of a name being the one heard
func lookup(environ []string, name string) string {
	if environ == nil {
		return os.Getenv(name)
	}
	out := ""
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			out = v
		}
	}
	return out
}

// FindRoot: the project a directory is in: the nearest one from it up ( IsProject ), short of the user's home directory for
// one nobody said; else the nearest with a `requirements.txt`; else the directory itself, which is a project all the same,
// with nothing in it. And whether some file declares something for it.
func FindRoot(start string) (string, bool) {
	here, err := filepath.Abs(start)
	if err != nil {
		return start, false
	}
	root, home := "", lookup(nil, "HOME")
	for d := here; root == ""; d = filepath.Dir(d) {
		if SaysProject(d) || d != home && d != filepath.Dir(d) && IsProject(d) {
			root = d
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	if root == "" {
		root = here
		if m, ok := ManifestAbove(here, ""); ok {
			root = m.Dir
		}
	}
	return root, Declared(root, nil)
}

// Declared: whether some file declares something for the project at `root` -- or one that is not read any more is there,
// which reading them says
func Declared(root string, environ []string) bool {
	return len(ConfFiles(root, environ)) > 0 || len(formerFiles(root, environ)) > 0
}

// OutputsDir: where everything errand writes for the project goes -- in the store here, by project ( ADR 0050 ):
// <store>/<instance>/projects/<key>/{runs,state,caches,builds}. `$ERRAND_OUTPUTS_DIR` wins ( a run's own ).
func (d *Document) OutputsDir() string {
	if o := lookup(d.environ, "ERRAND_OUTPUTS_DIR"); o != "" {
		return o
	}
	return OutputsOf(d.StoreHere(), d.Root)
}

// StoreHere: the store of this machine for this project ( `errand.local_store`, `~` and `$NAME` expanded ), with this
// instance's directory in it
func (d *Document) StoreHere() string {
	if d.LocalStore == "" {
		return system.Cache()
	}
	return filepath.Join(expandPath(d.LocalStore), system.Instance())
}

// AllZones: the project's zones and its runners', which the project's own have the last word on ( ADR 0011 ). A runner's
// may name the environment: one for each that is declared, since they share the copy.
func (d *Document) AllZones() map[string]string {
	out := map[string]string{}
	for _, r := range d.Runners {
		for p, kind := range r.Zones {
			if !strings.Contains(p, "{") {
				out[p] = kind
				continue
			}
			names := []string{"local"}
			for name := range d.Envs {
				names = append(names, name)
			}
			for _, name := range names {
				out[strings.NewReplacer("{env}", name, "{build_dir}", d.BuildDir(name)).Replace(p)] = kind
			}
		}
	}
	for p, kind := range d.Settings.Zones {
		out[p] = kind
	}
	return out
}

// MainBuild: the name of the build directory that is nobody's in particular
const MainBuild = "main"

// Builds: where the builds of a project are, in errand's outputs for it ( ADR 0039 ): `<env>/<name>` under it
const Builds = "caches/build"

// BuildName: an environment's name, or a build's, as a directory is called
func BuildName(name string) string {
	if name == "" {
		name = "local"
	}
	name = strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.", c) {
			return c
		}
		return '_'
	}, name)
	if strings.Trim(name, ".") == "" {
		return strings.Repeat("_", len(name))
	}
	return name
}

// BuildDir: where the builds of an environment go on another machine, from the root of the copy there
func (d *Document) BuildDir(env string) string {
	if d.Settings.Build != "" {
		return filepath.ToSlash(filepath.Join(d.Settings.Build, BuildName(env)))
	}
	return path.Join("errand-outputs", Builds, BuildName(env), MainBuild)
}

// BuildHere: the same on this machine -- from the root when it is in it, as a path otherwise
func (d *Document) BuildHere(env string) string {
	if d.Settings.Build != "" {
		return d.BuildDir(env)
	}
	at := filepath.Join(d.OutputsDir(), filepath.FromSlash(Builds), BuildName(env), MainBuild)
	if rel, err := filepath.Rel(d.Root, at); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(at)
}

// Preparing: the stack an environment is prepared with -- its own list when it declares one, whose layers may be
// those of the run's
func (e Env) Preparing() []Layer {
	if len(e.Prepare) == 0 {
		return e.Stack
	}
	var out []Layer
	for _, l := range e.Prepare {
		if at, ok := l["same"]; ok {
			if i, ok := at.(float64); ok && int(i) < len(e.Stack) {
				out = append(out, e.Stack[int(i)])
			}
			continue
		}
		out = append(out, l)
	}
	return out
}

// Env: the environment `name` ( "" : the project's default, else `local` ). `local`, declared by nobody, is this
// machine as it is.
func (d *Document) Env(name string) (string, Env, error) {
	if name == "" {
		if name = d.DefaultEnv; name == "" {
			name = "local"
		}
	}
	if e, ok := d.Envs[name]; ok {
		return name, e, nil
	}
	if name == "local" {
		return name, Env{}, nil
	}
	names := make([]string, 0, len(d.Envs))
	for n := range d.Envs {
		names = append(names, n)
	}
	sort.Strings(names)
	return name, Env{}, fmt.Errorf("no environment %q: the project declares %s", name, strings.Join(names, ", "))
}

func empty(root string) *Document {
	return &Document{V: 1, Writer: lib.Key(), Root: root, Envs: map[string]Env{}, Runners: Builtin()}
}

// kept: the document as last read, in errand's directory here ( not the store: the store is said in it )
func kept(d *Document) string {
	return filepath.Join(OutputsOf(system.Cache(), d.Root), "state", "declared.json")
}

func hashOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	_, _ = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

// fresh: the document still says what the files say -- written by this errand's Python, of the same project files, each as it was
// ( its size and date, or, its date having moved, its contents )
func fresh(d *Document, root string, environ []string) bool {
	if d.V != 1 || d.Writer != lib.Key() || d.Root != root || len(d.NotData) > 0 { // ( another writer says it otherwise )
		return false
	}
	known := map[string]bool{}
	for _, f := range d.Files {
		path := f.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		known[path] = true
		st, err := os.Stat(path)
		if err != nil || st.Size() != f.Size {
			return false
		}
		if float64(st.ModTime().UnixNano())/1e9 != f.Mtime && hashOf(path) != f.SHA256 {
			return false
		}
	}
	for _, p := range ConfFiles(root, environ) { // ( one that was not there when the document was made )
		if !known[p] {
			return false
		}
	}
	return true
}

// Python: the interpreter that reads declarations, as an absolute path or a name: the one that is said; that of the
// environment errand is installed in, where the packages that declare environments are; the one on the path
func Python(environ []string) string {
	if p := lookup(environ, "ERRAND_DECLARE_PYTHON"); p != "" {
		return p
	}
	for _, dir := range system.Installed(os.Getenv) {
		for _, name := range []string{"python3", "python", "python.exe"} {
			at := filepath.Join(dir, name)
			if st, err := os.Stat(at); err == nil && !st.IsDir() {
				return at
			}
		}
	}
	return "python3"
}

// Load: what the project at `root` declares, read in this process's surroundings
func Load(root string, declared bool) (*Document, error) { return LoadIn(root, declared, nil) }

// LoadIn: what the project at `root` declares, read in the surroundings given ( nil: this process's ). `declared`
// false: a directory with no project file, whose document is the empty one, and no Python is asked anything.
func LoadIn(root string, declared bool, environ []string) (*Document, error) {
	d, err := declarations(root, declared, environ)
	if err != nil {
		return nil, err
	}
	// ( read every time: the cached document does not hold them. Not where nothing is declared: that root may be $HOME )
	if _, deduced := manifestIn(root); declared || deduced {
		if err := d.marks(); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// declarations: what the project's files declare -- the document kept when it still says what they say, else asked of Python
func declarations(root string, declared bool, environ []string) (*Document, error) {
	if !declared {
		d := empty(root)
		d.environ = environ
		return d, nil
	}
	if err := refuseFormer(root, environ); err != nil {
		return nil, err
	}
	guess := empty(root)
	guess.environ = environ
	named := lookup(environ, "ERRAND_PROVIDERS") != "" // what it declares depends on who asks: not kept, nor read from what was
	if data, err := os.ReadFile(kept(guess)); err == nil && !named {
		var d Document
		if json.Unmarshal(data, &d) == nil && fresh(&d, root, environ) {
			d.environ = environ
			return &d, nil
		}
	}
	interpreter := Python(environ)
	cmd := exec.Command(interpreter, "-m", "errand.declared", root)
	var err error
	if cmd.Env, err = lib.With(environ); err != nil {
		return nil, err
	}
	if environ != nil { // found, and run, as whoever typed the command would
		if !strings.ContainsRune(interpreter, '/') {
			for _, dir := range filepath.SplitList(lookup(environ, "PATH")) {
				if st, err := os.Stat(filepath.Join(dir, interpreter)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
					cmd.Path, cmd.Err = filepath.Join(dir, interpreter), nil
					break
				}
			}
		}
	}
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		why := strings.TrimSpace(said.String())
		var missing *exec.Error
		if errors.As(err, &missing) {
			why = fmt.Sprintf("%s: %v ( a Python, 3.8 or later, reads the project's files: name one with ERRAND_DECLARE_PYTHON )", interpreter, missing.Err)
		}
		return nil, fmt.Errorf("the project's declarations could not be read:\n%s", why)
	}
	var d Document
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		return nil, fmt.Errorf("the project's declarations, as errand's Python wrote them, cannot be read: %v", err)
	}
	if d.V != 1 {
		return nil, fmt.Errorf("the declarations' document is of version %d: this program reads version 1", d.V)
	}
	d.environ = environ
	if len(d.NotData) == 0 && !named { // ( something that is not data is asked again each time: its answer may change )
		if err := os.MkdirAll(filepath.Dir(kept(&d)), 0o755); err == nil {
			_ = system.WriteWhole(kept(&d), out.Bytes(), 0o644)
		}
	}
	return &d, nil
}
