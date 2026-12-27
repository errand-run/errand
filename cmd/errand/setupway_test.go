package main

import (
	"strings"
	"testing"
)

// `errand setup` takes the form of an environment as `errand run` does, so that what a run says to set up can be
func TestSetupTakesTheSystemAsked(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", `import errand
errand.add_env( "e", errand.Python( "3.13" ) )
`)
	o := p.errand("", "setup", "--env", "e", "--system", "windows", "--dry-run")
	if said := o.out + o.err; strings.Contains(said, "not an option") || !strings.Contains(said, "QEMU") {
		t.Errorf("exit %d, said %q", o.code, said)
	}
	if o := p.errand("", "setup", "--system=linux"); o.code != 2 || !strings.Contains(o.out+o.err, "windows, the one") {
		t.Errorf("exit %d, said %q", o.code, o.out+o.err)
	}
}
