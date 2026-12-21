package means

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/queue"
)

// Place: where an environment is to run: what is declared of it, and what it is asked, only when a condition needs it
type Place struct {
	Vars    map[string]any                  // the variables of everything that runs there
	Named   func(name string) bool          // whether it is that machine, or that node
	Facts   func() (Facts, error)           // what it has
	Tools   Toolbox                         // the programs it has, and those the project has fixed
	Root    string                          // the project's root, where its files are read
	Images  Imaging                         // how it runs images, and who makes them for it
	Modules func() []project.Module         // the modules of a cluster there
	First   []string                        // the modules loaded there before any other, which make the others there
	System  string                          // the system the command asks its runs to be on: "windows"; "": as the environment says
	Run     queue.Needs                     // what the command asks of the machine for each run
	env     string                          // the environment, as the lock names it
	inImage bool                            // the environment goes there in an image, which holds what it needs
	terms   func(term string) (bool, error) // ( the answers given, when there is no place: see Variants )
	// what was answered of a node nobody has seen, as if it were the best there is: a run checks it as it arrives there
	assumed map[string]bool
}

var orderTerm = regexp.MustCompile(`^(cuda|sm|gpu_ram)\s*(>=|<=|>|<|=)\s*([0-9.]+)\s*([GT]?)$`)

// holds: whether a condition of `errand.when` holds there: all that its commas separate
func (p Place) holds(condition string) (bool, error) {
	for _, term := range strings.Split(condition, ",") {
		term = strings.Join(strings.Fields(term), " ")
		said, denied := strings.CutPrefix(term, "not ")
		is, err := p.term(said)
		if err != nil || is == denied {
			return false, err
		}
	}
	return true, nil
}

func (p Place) term(term string) (bool, error) {
	if p.terms != nil {
		return p.terms(term)
	}
	if name, ok := strings.CutPrefix(term, "machine"); ok {
		return p.Named(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "="))), nil
	}
	f, err := p.Facts()
	if err != nil {
		return false, fmt.Errorf("`%s`: what the machine has could not be asked: %w", term, err)
	}
	is, seen, err := f.answer(term)
	if err == nil && !seen && p.assumed != nil {
		p.assumed[term] = is
	}
	return is, err
}

// answer: whether a term is true of what a place has -> and false when nobody has seen it, the answer being then that of the
// best there is
func (f Facts) answer(term string) (is, seen bool, err error) {
	if m := orderTerm.FindStringSubmatch(term); m != nil {
		return f.compared(m[1], m[2], m[3], m[4])
	}
	switch term {
	case "gpu", "cuda":
		if f.CardUnseen {
			return true, term == "gpu" && f.Cards > 0, nil
		}
		return f.Cards > 0 && (term == "gpu" || f.Card.Cuda != ""), true, nil
	case "macos", "linux", "windows":
		return f.System == term, true, nil
	case "arm64", "x86_64":
		return f.Arch == term, true, nil
	}
	if isInstruction(term) {
		return f.CPUUnseen || allOf(f.Flags)[term], !f.CPUUnseen, nil
	}
	return false, true, fmt.Errorf("`%s`: not a condition this errand knows", term)
}

// compared: `cuda >= 13`, `sm >= 75`, `gpu_ram >= 24G`: false with no card, whatever is compared
func (f Facts) compared(what, op, to, unit string) (is, seen bool, err error) {
	if f.CardUnseen {
		return strings.HasPrefix(op, ">"), false, nil
	}
	has := map[string]string{"cuda": f.Card.Cuda, "sm": strings.TrimPrefix(f.Card.Arch, "sm"), "gpu_ram": strconv.Itoa(f.Card.RAM)}[what]
	if f.Cards == 0 || has == "" {
		return false, true, nil
	}
	order := 0
	if what == "gpu_ram" {
		size, _ := strconv.ParseFloat(to, 64)
		if unit == "T" {
			size *= 1024
		}
		order = cmp.Compare(float64(f.Card.RAM), size)
	} else {
		order = compareVersions(has, to)
	}
	return map[string]bool{">=": order >= 0, "<=": order <= 0, ">": order > 0, "<": order < 0, "=": order == 0}[op], true, nil
}

// Unlike: what was assumed of a node before it was seen, and is not so
func (f Facts) Unlike(assumed map[string]bool) []string {
	var out []string
	for _, term := range slices.Sorted(maps.Keys(assumed)) {
		if is, seen, err := f.answer(term); err == nil && seen && is != assumed[term] {
			out = append(out, map[bool]string{true: "", false: "not "}[assumed[term]]+term)
		}
	}
	return out
}

// compareVersions: as far as the second goes: 13.2 is 13
func compareVersions(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range y {
		n, m := 0, 0
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		m, _ = strconv.Atoi(y[i])
		if n != m {
			return map[bool]int{true: 1, false: -1}[n > m]
		}
	}
	return 0
}

// whenOf: the cases of an `errand.when( … )`, as the document writes one
func whenOf(v any) (cases []any, otherwise any, has, is bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, nil, false, false
	}
	cases, is = m["when"].([]any)
	otherwise, has = m["otherwise"]
	return cases, otherwise, has, is
}

// valueOf: a value there -> false when no condition of it holds, and nothing is said otherwise
func valueOf(v any, at Place) (any, bool, error) {
	cases, otherwise, has, is := whenOf(v)
	if !is {
		return v, true, nil
	}
	for _, c := range cases {
		pair, _ := c.([]any)
		if len(pair) != 2 {
			return nil, false, fmt.Errorf("an `errand.when( … )` that cannot be read: %v", c)
		}
		if ok, err := at.holds(fmt.Sprint(pair[0])); err != nil {
			return nil, false, err
		} else if ok {
			return valueOf(pair[1], at)
		}
	}
	if !has {
		return nil, false, nil
	}
	return valueOf(otherwise, at)
}

// listOf: a list there: a condition in it gives an item, several, or none
func listOf(v any, at Place) ([]string, error) {
	v, there, err := valueOf(v, at)
	if err != nil || !there || v == nil {
		return nil, err
	}
	items, several := v.([]any)
	if !several {
		return []string{fmt.Sprint(v)}, nil
	}
	var out []string
	for _, item := range items {
		more, err := listOf(item, at)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}
