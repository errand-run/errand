// Checkouts ( ADR 0056 ): the working copies a person declared, `errand.checkout( "./loom" )`, taken in place of what is
// published under their names by every environment errand builds. What is decided here is written in the stack before it goes
// anywhere, as if the project had declared it: `develop` for a Python package, a variable for the rest, and the directory
// itself among those that go with the project ( `also` ).

package layer

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
)

// CheckoutVar: what names the path of a checkout to a run, followed by its name
const CheckoutVar = "ERRAND_CHECKOUT_"

// Checkout: a working copy that is there
type Checkout struct {
	Name   string // what it is called: as declared, else as its package is, else as its directory
	Path   string
	Rel    string // from the project's root
	python project.Pyproject
	names  map[string]bool // what it answers to, normalised
}

var (
	cargoName = regexp.MustCompile(`(?ms)^\[package\]\s*$[^\[]*?^name\s*=\s*"([^"]+)"`)
	npmName   = regexp.MustCompile(`(?m)^\s{0,4}"name"\s*:\s*"([^"]+)"`)
	notInVar  = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

// Checkouts of a project: those declared that are there, by what they answer to
type Checkouts struct {
	root string
	all  []Checkout // the nearest declared first: it wins for a name
	uses []string
}

// CheckoutsOf: the checkouts declared for a project
func CheckoutsOf(d *project.Document) Checkouts {
	out := Checkouts{root: d.Root, uses: d.Uses}
	for i := len(d.Checkouts) - 1; i >= 0; i-- {
		if c, ok := readCheckout(d.Checkouts[i], d.Root); ok {
			out.all = append(out.all, c)
		}
	}
	return out
}

func readCheckout(said project.Checkout, root string) (Checkout, bool) {
	if !kit.IsDir(said.Path) {
		return Checkout{}, false
	}
	rel, err := filepath.Rel(root, said.Path)
	if err != nil { // ( on another disk: no path from one to the other )
		return Checkout{}, false
	}
	c := Checkout{Name: said.Name, Path: said.Path, Rel: filepath.ToSlash(rel), names: map[string]bool{}}
	c.python, _ = project.ReadPyproject(filepath.Join(said.Path, "pyproject.toml"))
	names := []string{said.Name, c.python.Name, nameIn(filepath.Join(said.Path, "Cargo.toml"), cargoName),
		nameIn(filepath.Join(said.Path, "package.json"), npmName), filepath.Base(said.Path)}
	for _, n := range names {
		if n == "" {
			continue
		}
		if c.Name == "" {
			c.Name = n
		}
		c.names[normalName(n)] = true
	}
	return c, true
}

func nameIn(file string, name *regexp.Regexp) string {
	data, _ := os.ReadFile(file)
	if m := name.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}

// Beside: whether it is outside the project, and so goes with it to another machine
func (c Checkout) Beside() bool { return c.Rel == ".." || strings.HasPrefix(c.Rel, "../") }

// Holds: whether the project is inside it
func (c Checkout) Holds() bool {
	return strings.Trim(strings.ReplaceAll(c.Rel, "..", ""), "/") == "" && c.Rel != "."
}

// Dress: an environment with the checkouts it needs -> it, those it takes, and what is to be said about the others
func (all Checkouts) Dress(e project.Env) (project.Env, []Checkout, []string) {
	var took []Checkout
	var said []string
	taken := map[string]bool{}
	take := func(c Checkout) {
		if !taken[c.Path] {
			taken[c.Path] = true
			took = append(took, c)
		}
	}
	far := len(e.Stack) > 0 && e.Stack[0].Type() == "Ssh"
	usable := func(c Checkout) bool {
		if far && c.Holds() {
			said = append(said, "the checkout "+c.Name+" ( "+c.Rel+" ) holds this project, and does not go with it to another machine: the published one is used")
			return false
		}
		return c.Rel != "."
	}
	vars := map[string]any{}
	for _, name := range all.uses {
		c, ok := all.named(name)
		if !ok {
			said = append(said, "errand.uses( \""+name+"\" ): no checkout of that name is here ( `errand.checkout( … )` says where one is )")
			continue
		}
		if c.Rel != "." && !usable(c) {
			continue
		}
		vars[CheckoutVar+strings.ToUpper(strings.Trim(notInVar.ReplaceAllString(name, "_"), "_"))] = "{root}/" + c.Rel
		if c.Rel != "." {
			take(c)
		}
	}
	dress := func(stack []project.Layer) []project.Layer {
		out := append([]project.Layer{}, stack...)
		for i, l := range out {
			if StoreOwned(l) {
				out[i] = all.develops(l, usable, take)
			}
		}
		if len(vars) > 0 {
			out = append(out, project.Layer{"type": "Vars", "values": vars})
		}
		if len(out) > 0 && out[0].Type() == "Ssh" {
			out[0] = all.alongside(out, took)
		}
		return out
	}
	preparing := len(e.Prepare) > 0
	prepare := e.Preparing() // ( before the stack changes: it may say "the same layer as there" )
	e.Stack = dress(e.Stack)
	if e.Prepare = nil; preparing {
		e.Prepare = dress(prepare)
	}
	return e, took, said
}

func (all Checkouts) named(name string) (Checkout, bool) {
	for _, c := range all.all {
		if c.names[normalName(name)] {
			return c, true
		}
	}
	return Checkout{}, false
}

// pythonPackage: the checkout of a Python package, by the name it is installed under
func (all Checkouts) pythonPackage(name string) (Checkout, bool) {
	for _, c := range all.all {
		if c.python.Name != "" && normalName(c.python.Name) == normalName(name) {
			return c, true
		}
	}
	return Checkout{}, false
}

var requirementExtras = regexp.MustCompile(`^\s*[A-Za-z0-9][A-Za-z0-9._-]*\s*\[([^\]]*)\]`)

// develops: a layer errand builds, with the checkouts of what it needs -- and of what these need -- in its `develop`
func (all Checkouts) develops(l project.Layer, usable func(Checkout) bool, take func(Checkout)) project.Layer {
	if len(all.all) == 0 {
		return l
	}
	d, err := DeclarationOf(l, all.root)
	if err != nil { // ( said when it is built )
		return l
	}
	declared := map[string]bool{}
	for _, dev := range d.Develop {
		declared[dev.Name] = true
	}
	extras := map[string]map[string]bool{} // by the checkout's path
	var order []Checkout
	for needs := d.Pip; len(needs) > 0; needs = needs[1:] {
		c, ok := all.pythonPackage(requirementName(needs[0]))
		if !ok || declared[normalName(c.python.Name)] {
			continue
		}
		if extras[c.Path] == nil {
			if !usable(c) {
				declared[normalName(c.python.Name)] = true
				continue
			}
			extras[c.Path] = map[string]bool{}
			order = append(order, c)
			needs = append(append(append([]string{}, needs...), c.python.Deps...), c.python.Build...)
		}
		if m := requirementExtras.FindStringSubmatch(needs[0]); m != nil {
			for _, e := range strings.Split(m[1], ",") {
				if e = normalName(e); e != "" && !extras[c.Path][e] {
					extras[c.Path][e] = true
					needs = append(append([]string{}, needs...), c.python.Extras[e]...)
				}
			}
		}
	}
	if len(order) == 0 {
		return l
	}
	develop, _ := l["develop"].([]any)
	develop = append([]any{}, develop...)
	for _, c := range order {
		var with []string
		for e := range extras[c.Path] {
			if _, there := c.python.Extras[e]; there {
				with = append(with, e)
			}
		}
		sort.Strings(with)
		at := c.Rel
		if len(with) > 0 {
			at += "[" + strings.Join(with, ",") + "]"
		}
		develop = append(develop, at)
		take(c)
	}
	out := project.Layer{}
	for k, v := range l {
		out[k] = v
	}
	out["develop"] = develop
	return out
}

// alongside: the Ssh layer of a stack, with the directories outside the project its layers name among those that go with it
func (all Checkouts) alongside(stack []project.Layer, took []Checkout) project.Layer {
	taken := make([]string, len(took))
	for i, c := range took {
		taken[i] = c.Rel
	}
	also := Beside(stack[1:], stack[0].Strings("also"), taken)
	out := project.Layer{}
	for k, v := range stack[0] {
		out[k] = v
	}
	if len(also) > 0 {
		list := make([]any, len(also))
		for i, a := range also {
			list[i] = a
		}
		out["also"] = list
	}
	return out
}

// Beside: the directories outside the project that go with it in a stack, by their paths from its root: `also`, those it
// takes, and those its layers have in `develop`
func Beside(stack []project.Layer, also, taken []string) []string {
	add := func(rel string) {
		rel = filepath.ToSlash(filepath.Clean(rel))
		if rel != ".." && !strings.HasPrefix(rel, "../") {
			return
		}
		for _, a := range also { // ( one inside another goes with it )
			if a = filepath.ToSlash(filepath.Clean(a)); a == rel || strings.HasPrefix(rel, a+"/") {
				return
			}
		}
		also = append(also, rel)
	}
	for _, t := range taken {
		add(t)
	}
	for _, l := range stack {
		for _, p := range l.Strings("develop") {
			if m := extrasOf.FindStringSubmatch(p); m != nil {
				p = m[1]
			}
			add(p)
		}
	}
	return also
}

// CheckoutsNamed: the directories a stack names to its run ( `errand.uses` ): a container has to see them
func CheckoutsNamed(stack []project.Layer, root string) []string {
	var out []string
	for _, l := range stack {
		values, _ := l["values"].(map[string]any)
		for k, v := range values {
			at, _ := v.(string)
			if at = filepath.Clean(strings.ReplaceAll(at, "{root}", root)); l.Type() == "Vars" && strings.HasPrefix(k, CheckoutVar) && kit.IsDir(at) {
				out = append(out, at)
			}
		}
	}
	sort.Strings(out)
	return out
}
