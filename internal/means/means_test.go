package means

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

func envOf(t *testing.T, asks string) project.Env {
	t.Helper()
	var e project.Env
	if err := json.Unmarshal([]byte(`{ "asks": `+asks+` }`), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func place(f Facts, names ...string) Place {
	return Place{Facts: func() (Facts, error) { return f, nil }, Named: func(n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}}
}

var (
	mac  = place(Facts{System: "macos", Arch: "arm64"})
	lmo  = place(Facts{System: "linux", Arch: "x86_64", Cuda: "13.0"}, "lmo")
	old  = place(Facts{System: "linux", Arch: "x86_64", Cuda: "12.4"}, "n22", "cinaps")
	none = place(Facts{System: "linux", Arch: "x86_64"}, "n15", "cinaps")
)

func TestAConditionIsAboutThePlace(t *testing.T) {
	for _, c := range []struct {
		said  string
		holds [4]bool // mac, lmo, old, none
	}{
		{"macos", [4]bool{true, false, false, false}},
		{"linux, not cuda", [4]bool{false, false, false, true}},
		{"cuda", [4]bool{false, true, true, false}},
		{"cuda >= 13", [4]bool{false, true, false, false}},
		{"cuda>=12.4", [4]bool{false, true, true, false}},
		{"cuda < 13", [4]bool{false, false, true, false}},
		{"cuda = 12", [4]bool{false, false, true, false}},
		{"not  cuda", [4]bool{true, false, false, true}},
		{"machine = cinaps", [4]bool{false, false, true, true}},
		{"machine=n22", [4]bool{false, false, true, false}},
		{"not machine = lmo, x86_64", [4]bool{false, false, true, true}},
	} {
		for i, p := range []Place{mac, lmo, old, none} {
			if got, err := p.holds(c.said); err != nil || got != c.holds[i] {
				t.Errorf("%q on %d: %v %v", c.said, i, got, err)
			}
		}
	}
	if _, err := mac.holds("solaris"); err == nil {
		t.Error("a condition nobody knows is answered")
	}
}

const jax = `{ "python": "3.13", "pip": [ "optax", { "when": [ [ "cuda >= 13", [ "jax[cuda13]", "x" ] ], [ "cuda", "jax[cuda12]" ] ], "otherwise": "jax" } ],
  "packages": [ { "when": [ [ "linux", "conda:gmp" ] ] } ], "vars": { "A": "1", "D": { "when": [ [ "machine = lmo", "/data" ] ] } } }`

func TestWhatIsAskedBecomesLayers(t *testing.T) {
	ssh := project.Layer{"type": "Ssh", "host": "lmo"}
	e := envOf(t, jax)
	e.Stack = []project.Layer{ssh}
	got, err := Lower("jax", e, lmo)
	want := []project.Layer{ssh,
		{"type": "Micromamba", "name": "jax", "python": "3.13", "packages": []any{"gmp"}, "pip": []any{"optax", "jax[cuda13]", "x"}},
		{"type": "Vars", "values": map[string]any{"A": "1", "D": "/data"}}}
	if err != nil || got.Asks != nil || !reflect.DeepEqual(got.Stack, want) {
		t.Errorf("%v %v", got.Stack, err)
	}
	// nothing but PyPI's: uv, which needs no conda
	got, err = Lower("jax", envOf(t, jax), mac)
	want = []project.Layer{{"type": "Uv", "name": "jax", "python": "3.13", "pip": []any{"optax", "jax"}}, {"type": "Vars", "values": map[string]any{"A": "1"}}}
	if err != nil || !reflect.DeepEqual(got.Stack, want) {
		t.Errorf("%v %v", got.Stack, err)
	}
	// variables only: this machine as it is
	if got, err = Lower("v", envOf(t, `{ "vars": { "A": "1" } }`), mac); err != nil || len(got.Stack) != 1 {
		t.Errorf("%v %v", got.Stack, err)
	}
	// a compiler is asked by its language
	got, err = Lower("c", envOf(t, `{ "compilers": [ "c++23", "fortran", "c++", "cuda" ] }`), mac)
	if err != nil || !reflect.DeepEqual(got.Stack[0]["packages"], []any{"cxx-compiler", "fortran-compiler"}) || !reflect.DeepEqual(got.Stack[0]["compilers"], []any{"c++", "fortran"}) {
		t.Errorf("%v %v", got.Stack, err)
	}
	// CUDA's, where there is a card; and the lock keeps both
	cuda := envOf(t, `{ "compilers": [ "cuda" ] }`)
	if got, err = Lower("c", cuda, lmo); err != nil || !reflect.DeepEqual(got.Stack[0]["packages"], []any{"cuda-nvcc"}) {
		t.Errorf("%v %v", got.Stack, err)
	}
	if all, _ := Variants("c", cuda); len(all) != 2 {
		t.Errorf("%v", all)
	}
	// an interpreter of one's own is used, not added to
	if got, err = Lower("own", envOf(t, `{ "python": "~/envs/x/bin/python" }`), mac); err != nil || got.Stack[0].Type() != "Venv" {
		t.Errorf("%v %v", got.Stack, err)
	}
	if _, err = Lower("own", envOf(t, `{ "python": "/x/bin/python", "pip": [ "numpy" ] }`), mac); err == nil {
		t.Error("packages are promised to an interpreter errand does not own")
	}
}

func TestNothingIsAskedOfTheMachineForNothing(t *testing.T) {
	p := Place{Named: func(string) bool { return false }, Facts: func() (Facts, error) { t.Error("asked"); return Facts{}, nil }}
	if _, err := Lower("e", envOf(t, `{ "pip": [ "numpy", { "when": [ [ "machine = lmo", "x" ] ] } ] }`), p); err != nil {
		t.Error(err)
	}
}

// the lock keeps the versions of every place: what each comes to is listed, wherever the command is typed
func TestAllThatAnEnvironmentCanComeTo(t *testing.T) {
	all, known := Variants("jax", envOf(t, jax))
	if !known {
		t.Fatal("not listed")
	}
	for i, p := range []Place{mac, lmo, old, none} {
		here, err := Lower("jax", envOf(t, jax), p)
		if err != nil {
			t.Fatal(err)
		}
		there := false
		for _, v := range all {
			there = there || reflect.DeepEqual(v.Stack, here.Stack)
		}
		if !there {
			t.Errorf("what %d comes to is not listed: %v", i, here.Stack)
		}
	}
}

func TestHowFarADriverGoes(t *testing.T) {
	for said, want := range map[string]string{
		"| NVIDIA-SMI 580.95.05   Driver Version: 580.95.05   CUDA Version: 13.0 |":     "13.0",
		"| NVIDIA-SMI 595.10   KMD Version: 595.10   CUDA UMD Version: 13.2 |":          "13.2",
		"NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.": "",
	} {
		if got := cudaIn(said); got != want {
			t.Errorf("%q: %q", said, got)
		}
	}
}
