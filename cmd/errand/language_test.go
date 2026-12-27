package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/lib"
)

// site: what the site of a language would have: an index, and its program in an archive. It writes its own lock when it installs
func site(t *testing.T) (index, packed string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "toy-1.2.3", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	program := "#!/bin/sh\ncase $1 in\n--version) echo 'toy version 1.2.3';;\ninstall) cp toy.txt toy.lock; echo done >> installed;;\n*) echo \"toy 1.2.3 runs $(basename $1) $2 in $TOY_HOME, $(cat toy.lock)\";;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "toy"), []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	packed = filepath.Join(dir, "toy.tar.gz")
	if out, err := exec.Command("tar", "-czf", packed, "-C", dir, "toy-1.2.3").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	text, _ := os.ReadFile(packed)
	sum := sha256.Sum256(text)
	system := map[string]string{"darwin": "macos"}[runtime.GOOS]
	if system == "" {
		system = runtime.GOOS
	}
	arch := map[string]string{"amd64": "x86_64"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	file := fmt.Sprintf(`{ "files": [ { "os": %q, "arch": %q, "url": "file://%s", "sha256": %q } ] }`, system, arch, packed, hex.EncodeToString(sum[:]))
	index = filepath.Join(dir, "versions.json")
	if err := os.WriteFile(index, []byte(`{ "1.2.3": `+file+`, "1.2.2": { "files": [] }, "1.3.0": `+file+`, "1.2.4-rc1": `+file+` }`), 0o644); err != nil {
		t.Fatal(err)
	}
	return index, packed
}

// What this program holds of the languages, for a directory nobody declared anything about, is what errand's Python says of them
func TestTheLanguagesErrandComesWith(t *testing.T) {
	env := python(t)
	cmd := exec.Command(strings.TrimPrefix(env[0], "ERRAND_DECLARE_PYTHON="), "-c",
		`import json, errand; print( json.dumps( { k: { "tool": k, **getattr( errand, k )( ).data() } for k in ( "Julia", "Rust" ) } ) )`)
	cmd.Env = append(os.Environ(), "PYTHONPATH=../../lib")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]project.Tool{}
	if err := json.Unmarshal(out, &said); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(said, project.Languages()) {
		t.Errorf("the two say different things:\n python: %+v\n here:   %+v", said, project.Languages())
	}
}

// a language errand does not know, said by a module of one's own: fetched from its site, its packages installed, its lock kept,
// its files run by it ( ADR 0057 )
func TestALanguageOfOnesOwn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a language written in sh")
	}
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	index, packed := site(t)
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.project( lock = True )
class Toy( errand.Tool ):
    files, lock = [ "toy.txt" ], "toy.lock"
    versions    = [ ( "toy.txt", r"(?m)^toy >= ([\d.]+)", ">=" ) ]
    finds       = [ "toy", "--version" ]
    archive     = errand.Archive( index = "file://`+index+`" )
    prepare     = [ "toy", "install" ]
    vars        = { "TOY_HOME": "{project}" }
errand.add_env( "e", Toy( "1.2" ) )
class Plain( errand.Tool ):
    archive = errand.Archive( url = "file://`+strings.Replace(packed, "toy.tar", "{system}.tar", 1)+`", system = { "macos": "toy", "linux": "toy" } )
errand.add_env( "plain", Plain( "1.2.3" ) )
errand.add_env( "vague", Plain( ">=1.2" ) )
errand.runners[ "toy" ] = errand.Script( ".toy", [ "toy", "{file}", "{args}" ] )
`)
	p.write("toy.txt", "toy >= 1.1\n")
	p.write("a.toy", "\n")
	o := p.errand("", "run", "a.toy", "x")
	if o.code != 0 || !strings.HasPrefix(o.out, "toy 1.2.3 runs a.toy x in ") || !strings.HasSuffix(o.out, ", toy >= 1.1\n") {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	lock, _ := os.ReadFile(filepath.Join(p.root, "errand-envs.lock"))
	if !strings.Contains(string(lock), `"toy 1.2"`) || !strings.Contains(string(lock), `"version": "1.2.3"`) {
		t.Errorf("the version taken is not written: %s", lock)
	}
	if text, _ := os.ReadFile(filepath.Join(p.root, "toy.lock")); string(text) != "toy >= 1.1\n" {
		t.Errorf("the lock of the language is not the project's: %q %q", text, o.err)
	}
	// nothing changed: nothing is fetched nor installed again
	if o = p.errand("", "run", "a.toy", "y"); o.code != 0 || strings.Contains(o.err, "fetching") || strings.Contains(o.err, "installing") {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
	if o = p.errand("", "envs"); !strings.Contains(o.out, "toy 1.2.3") {
		t.Errorf("%q %q", o.out, o.err)
	}
	// a site with no index: the version is said exactly, and the hash of what it gave is kept
	if o = p.errand("", "run", "--env", "plain", "toy", "--version"); o.code != 0 || o.out != "toy version 1.2.3\n" {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
	if lock, _ = os.ReadFile(filepath.Join(p.root, "errand-envs.lock")); !strings.Contains(string(lock), `"plain 1.2.3"`) || !strings.Contains(string(lock), `"toy 1.2"`) {
		t.Errorf("%s", lock)
	}
	if o = p.errand("", "run", "--env", "vague", "toy", "--version"); o.code == 0 || !strings.Contains(o.err, "to be said exactly") {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
	// what it needs changed
	p.write("toy.txt", "toy >= 1.1\nmore\n")
	if o = p.errand("", "run", "a.toy", "z"); o.code != 0 || !strings.Contains(o.err, "installing") {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
}

// a module says its packages in errand's Python: what an errand made of other files read of the project is read again
func TestDeclarationsKeptByAnotherErrandAreReadAgain(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ \"mine\" ] = stacks.Stack( [ layers.Vars( { \"A\": \"1\" } ) ] )\n")
	if o := p.errand("", "envs"); o.code != 0 || !strings.Contains(o.out, "mine") {
		t.Fatalf("envs: %d %q %q", o.code, o.out, o.err)
	}
	kept := filepath.Join(p.outputs(), "state", "declared.json")
	as := func(writer string) {
		d := kit.ReadJSON(kept)
		d["writer"], d["envs"].(map[string]any)["former"] = writer, d["envs"].(map[string]any)["mine"]
		data, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(kept, data, 0o644)
	}
	as(lib.Key())
	if o := p.errand("", "envs"); !strings.Contains(o.out, "former") {
		t.Fatalf("what this errand read is not believed: %d %q %q", o.code, o.out, o.err)
	}
	as("another")
	if o := p.errand("", "envs"); o.code != 0 || strings.Contains(o.out, "former") {
		t.Errorf("what another errand read is still believed: %d %q %q", o.code, o.out, o.err)
	}
}
