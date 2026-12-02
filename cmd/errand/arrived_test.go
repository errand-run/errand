package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A header edited here before a build over there, pushed after it: over there it is dated when it arrived, newer than
// what was built from its previous version -- make and ninja build again. A file that did not change keeps its date
// there, and nothing is built again for it; it is not sent again either.
func TestAPushedFileIsDatedWhenItArrives(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-envs.py", `import errand
errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = "box", root = "copy/proj" ) ] )
`)
	p.write("a.h", "int a;\n")
	p.write("b.h", "int b;\n")
	there := filepath.Join(p.far, "home", "copy", "proj")
	date := func(rel string) time.Time {
		st, err := os.Stat(filepath.Join(there, rel))
		if err != nil {
			t.Fatal(err)
		}
		return st.ModTime()
	}
	if o := p.errand("", "run", "-q", "--env", "box", "true"); o.code != 0 {
		t.Fatalf("first push: %d %q", o.code, o.err)
	}
	bWas := date("b.h")
	// edited here at 10:00; built over there at 10:05; pushed at 10:10
	edited := time.Now().Add(-10 * time.Minute)
	p.write("a.h", "int a2;\n")
	_ = os.Chtimes(filepath.Join(p.root, "a.h"), edited, edited)
	built := time.Now().Add(-5 * time.Minute)
	product := filepath.Join(there, "a.o")
	_ = os.WriteFile(product, nil, 0o644)
	_ = os.Chtimes(product, built, built)
	o := p.errand("", "run", "-v", "--env", "box", "true")
	if o.code != 0 {
		t.Fatalf("second push: %d %q", o.code, o.err)
	}
	if got, _ := os.ReadFile(filepath.Join(there, "a.h")); string(got) != "int a2;\n" {
		t.Fatalf("not sent: %q", got)
	}
	if !date("a.h").After(built) {
		t.Errorf("the edited header is dated %v over there, before what was built at %v", date("a.h"), built)
	}
	if !date("b.h").Equal(bWas) {
		t.Errorf("a file that did not change was dated again: %v, was %v", date("b.h"), bWas)
	}
	// nothing changed since: nothing is sent, and nothing is dated again
	aWas := date("a.h")
	o = p.errand("", "run", "-v", "--env", "box", "true")
	if !date("a.h").Equal(aWas) || strings.Contains(o.err, "↑ push") && !strings.Contains(o.err, "0 files") {
		t.Errorf("pushed again: a.h %v ( was %v ), said %q", date("a.h"), aWas, o.err)
	}
	// touched here, the same contents: its date over there stays, and the next push sees nothing to do
	now := time.Now()
	_ = os.Chtimes(filepath.Join(p.root, "b.h"), now, now)
	if o = p.errand("", "run", "-q", "--env", "box", "true"); o.code != 0 || !date("b.h").Equal(bWas) {
		t.Errorf("touched here: %d, dated %v over there ( was %v )", o.code, date("b.h"), bWas)
	}
	if o = p.errand("", "check", "box"); o.code != 0 {
		t.Errorf("errand check: %d\n%s\n%s", o.code, o.out, o.err)
	}
}
