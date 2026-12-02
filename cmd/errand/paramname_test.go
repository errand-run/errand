package main

import (
	"strings"
	"testing"
)

// A parameter whose name holds an underscore is given as it is declared, or with a dash: the entry reads it either way.
func TestAParameterAsItIsDeclared(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-envs.py", "import errand\n")
	p.write("e.py", `import errand
if p := errand.experiment( "e", alpha_all = errand.Param( 0 ) ):
    print( "alpha_all", p.alpha_all )
`)
	for _, given := range []string{"--alpha_all=1", "--alpha-all=1"} {
		if o := p.errand("", "run", "-q", "e.py::e", given); o.code != 0 || !strings.Contains(o.out, "alpha_all 1") {
			t.Errorf("%s: exit %d, %q %q", given, o.code, o.out, o.err)
		}
	}
}
