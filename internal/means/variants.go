package means

import (
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// mostTerms: past that many different conditions in one environment, what it can come to is not listed
const mostTerms = 8

// Variants: all an environment can come to, one place or another: the project's lock keeps the versions of each -> false when
// they are too many to be listed
func Variants(name string, e project.Env) ([]project.Env, bool) {
	if e.Asks == nil {
		return []project.Env{e}, true
	}
	var terms []string
	known := map[string]bool{}
	asked := func(term string) {
		if !known[term] {
			known[term] = true
			terms = append(terms, term)
		}
	}
	termsIn(e.Asks.Vars, asked)
	for _, t := range e.Asks.Tools {
		for _, v := range []any{t.Python, t.Pip, t.Develop, t.Packages, t.Vars, t.Version} {
			termsIn(v, asked)
		}
		if len(t.Finds) > 0 && t.Packages != nil { // ( a place may have it already )
			asked(foundTerm(t))
		}
		if t.Needs != "" && t.Optional { // ( where it is not, an environment that must have it is not either )
			termsOf(t.Needs, asked)
		}
	}
	if len(terms) > mostTerms {
		return nil, false
	}
	var out []project.Env
	for n := 0; n < 1<<len(terms); n++ {
		holds := map[string]bool{}
		for i, t := range terms {
			holds[t] = n>>i&1 == 1
		}
		v, err := Lower(name, e, Place{terms: func(term string) (bool, error) {
			is, asked := holds[term]
			return is || !asked, nil
		}})
		if err != nil { // ( what no place comes to, or is said where it does )
			continue
		}
		out = append(out, v)
	}
	return out, true
}

// termsOf: what a condition asks, without its `not`
func termsOf(condition string, each func(term string)) {
	for _, term := range strings.Split(condition, ",") {
		each(strings.TrimPrefix(strings.Join(strings.Fields(term), " "), "not "))
	}
}

// termsIn: what the conditions of a value ask, without their `not`
func termsIn(v any, each func(term string)) {
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			termsIn(x, each)
		}
	case map[string]any:
		cases, _, _, is := whenOf(v)
		for _, c := range cases {
			if pair, _ := c.([]any); is && len(pair) == 2 {
				said, _ := pair[0].(string)
				termsOf(said, each)
			}
		}
		for _, x := range v {
			termsIn(x, each)
		}
	}
}
