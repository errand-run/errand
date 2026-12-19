package layer

import (
	"sort"
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// On the Windows errand boots, what is worked on is found on PYTHONPATH in the copy that goes there, not installed over an environment
// ( ADR 0057 ): the checkouts of what its Python asks for leave `pip` for `develop`, before the environment is turned into that
// Windows -- whose pip line is written once, in its image. What they need themselves goes in `pip`.

// DevelopOnWindows: an environment's modules, with the checkouts of what their Python asks for in its `develop` -> and those taken
func (all Checkouts) DevelopOnWindows(asks *project.Asks) (*project.Asks, []Checkout) {
	if asks == nil || len(all.all) == 0 {
		return asks, nil
	}
	out := *asks
	out.Tools = append([]project.Tool{}, asks.Tools...)
	var took []Checkout
	for i, t := range out.Tools {
		if t.Tool != "Python" {
			continue
		}
		pip, develop, taken := all.splitPip(t.Pip)
		if len(taken) == 0 {
			continue
		}
		t.Pip, t.Develop = pip, append(anyList(t.Develop), develop...)
		out.Tools[i] = t
		took = append(took, taken...)
	}
	return &out, took
}

// splitPip: what pip is asked for, the checkouts apart -- with what they need -- and their paths from the project, with their extras.
// A condition ( `errand.when` ) is left as it is
func (all Checkouts) splitPip(said any) (pip, develop []any, took []Checkout) {
	items, _ := said.([]any)
	extras := map[string]map[string]bool{} // by the checkout's path
	seen := map[string]bool{}
	var order []Checkout
	for needs := items; len(needs) > 0; needs = needs[1:] {
		req, isText := needs[0].(string)
		c, ok := all.pythonPackage(requirementName(req))
		if !isText || !ok || c.Rel == "." || c.Holds() {
			if key := strings.TrimSpace(strings.ToLower(req)); !isText || !seen[key] {
				seen[key] = true
				pip = append(pip, needs[0])
			}
			continue
		}
		if extras[c.Path] == nil {
			extras[c.Path] = map[string]bool{}
			order = append(order, c)
			needs = append(append([]any{}, needs...), anyList(c.python.Deps)...)
		}
		if m := requirementExtras.FindStringSubmatch(req); m != nil {
			for _, e := range strings.Split(m[1], ",") {
				if e = normalName(e); e != "" && !extras[c.Path][e] {
					extras[c.Path][e] = true
					needs = append(append([]any{}, needs...), anyList(c.python.Extras[e])...)
				}
			}
		}
	}
	for _, c := range order {
		var with []string
		for e := range extras[c.Path] {
			with = append(with, e)
		}
		sort.Strings(with)
		at := c.Rel
		if len(with) > 0 {
			at += "[" + strings.Join(with, ",") + "]"
		}
		develop = append(develop, at)
	}
	return pip, develop, order
}

func anyList(v any) []any {
	switch l := v.(type) {
	case []any:
		return append([]any{}, l...)
	case []string:
		out := make([]any, len(l))
		for i, s := range l {
			out[i] = s
		}
		return out
	}
	return nil
}
