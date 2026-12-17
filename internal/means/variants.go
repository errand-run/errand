package means

import (
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// mostTerms: past that many different conditions in one environment, what it can come to is not listed
const mostTerms = 8

// Variants: all an environment can come to, one place or another: the project's lock keeps the versions of each -> false when
// they are too many to be listed
func Variants(name string, e project.Env) ([]project.Env, bool) {
	if len(e.Asks) == 0 {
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
	termsIn(e.Asks, asked)
	if slices.Contains(namesIn(e.Asks["compilers"]), "cuda") { // ( asked of the place, though no condition says it )
		asked("cuda")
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
		v, err := Lower(name, e, Place{terms: func(term string) (bool, error) { return holds[term], nil }})
		if err != nil { // ( what no place comes to, or is said where it does )
			continue
		}
		out = append(out, v)
	}
	return out, true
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
				for _, term := range strings.Split(said, ",") {
					each(strings.TrimPrefix(strings.Join(strings.Fields(term), " "), "not "))
				}
			}
		}
		for _, x := range v {
			termsIn(x, each)
		}
	}
}
