package means

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Place: where an environment is to run: what is declared of it, and what it is asked, only when a condition needs it
type Place struct {
	Vars  map[string]any                  // the variables of everything that runs there
	Named func(name string) bool          // whether it is that machine, or that node
	Facts func() (Facts, error)           // what it has
	terms func(term string) (bool, error) // ( the answers given, when there is no place: see Variants )
}

var cudaTerm = regexp.MustCompile(`^cuda\s*(>=|<=|>|<|=)\s*([0-9.]+)$`)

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
		return false, fmt.Errorf("`errand.when( %q, … )`: what the machine has could not be asked: %w", term, err)
	}
	if m := cudaTerm.FindStringSubmatch(term); m != nil {
		if f.Cuda == "" {
			return false, nil
		}
		order := compareVersions(f.Cuda, m[2])
		return map[string]bool{">=": order >= 0, "<=": order <= 0, ">": order > 0, "<": order < 0, "=": order == 0}[m[1]], nil
	}
	switch term {
	case "cuda":
		return f.Cuda != "", nil
	case "macos", "linux", "windows":
		return f.System == term, nil
	case "arm64", "x86_64":
		return f.Arch == term, nil
	}
	return false, fmt.Errorf("`errand.when( %q, … )`: not a condition this errand knows", term)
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
