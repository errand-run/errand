package means

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"strings"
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
	mac  = place(Facts{System: "macos", Arch: "arm64", Flags: []string{"fp16", "i8mm", "bf16", "sme2"}})
	lmo  = place(Facts{System: "linux", Arch: "x86_64", Flags: []string{"avx512vl"}, Cards: 1, Card: Card{"sm75", 11, "13.0"}}, "lmo")
	old  = place(Facts{System: "linux", Arch: "x86_64", Flags: []string{"avx2"}, Cards: 2, Card: Card{"sm70", 32, "12.4"}}, "n22", "cinaps")
	none = place(Facts{System: "linux", Arch: "x86_64", Flags: []string{"avx2"}}, "n15", "cinaps")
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
		{"gpu", [4]bool{false, true, true, false}},
		{"sm >= 75", [4]bool{false, true, false, false}},
		{"sm < 75", [4]bool{false, false, true, false}},
		{"gpu_ram >= 24G", [4]bool{false, false, true, false}},
		{"gpu_ram >= 0.5T", [4]bool{false, false, false, false}},
		{"avx2, fma", [4]bool{false, true, true, true}},
		{"avx512f", [4]bool{false, true, false, false}},
		{"neon", [4]bool{true, false, false, false}},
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

const jax = `{ "tools": [ { "tool": "Python", "python": "3.13", "pip": [ "optax", { "when": [ [ "cuda >= 13", [ "jax[cuda13]", "x" ] ], [ "cuda", "jax[cuda12]" ] ], "otherwise": "jax" } ] },
  { "tool": "Packages", "packages": [ { "when": [ [ "linux", "conda:gmp" ] ] } ] } ], "vars": { "A": "1", "D": { "when": [ [ "machine = lmo", "/data" ] ] } } }`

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
	// an interpreter of one's own is used, not added to
	if got, err = Lower("own", envOf(t, `{ "tools": [ { "python": "~/envs/x/bin/python" } ] }`), mac); err != nil || got.Stack[0].Type() != "Venv" {
		t.Errorf("%v %v", got.Stack, err)
	}
	if _, err = Lower("own", envOf(t, `{ "tools": [ { "python": "/x/bin/python", "pip": [ "numpy" ] } ] }`), mac); err == nil {
		t.Error("packages are promised to an interpreter errand does not own")
	}
}

const (
	cpp      = `{ "tool": "Cpp", "said": "Cpp( 23 )", "packages": [ "cxx-compiler" ], "programs": { "CC": "cc", "CXX": "c++" } }`
	cuda     = `{ "tool": "Cuda", "said": "Cuda( '>=13.3' )", "needs": "cuda >= 13", "gpu": true, "packages": [ "cuda-nvcc>=13.3" ], "programs": { "CUDACXX": "nvcc" } }`
	cudaToo  = `{ "tool": "Cuda", "said": "Cuda( optional = True )", "optional": true, "needs": "cuda", "gpu": true, "packages": [ "cuda-nvcc" ], "programs": { "CUDACXX": "nvcc" } }`
	torchToo = `{ "tool": "Gpu", "said": "Gpu( optional = True )", "optional": true, "needs": "gpu", "gpu": true }`
)

func tools(all ...string) string { return `{ "tools": [ ` + strings.Join(all, ", ") + ` ] }` }

// a module the place has not what it needs: the environment does not go there, or is made without it
func TestAModuleIsNeededOrOnlyUseful(t *testing.T) {
	got, err := Lower("c", envOf(t, tools(cpp, cuda)), lmo)
	if err != nil || !reflect.DeepEqual(got.Stack[0]["packages"], []any{"cxx-compiler", "cuda-nvcc>=13.3"}) || !got.UsesCard ||
		!reflect.DeepEqual(got.Stack[0]["programs"], map[string]any{"CC": "cc", "CXX": "c++", "CUDACXX": "nvcc"}) {
		t.Errorf("%v %v", got.Stack, err)
	}
	for i, p := range []Place{mac, old, none} {
		if _, err := Lower("c", envOf(t, tools(cpp, cuda)), p); !Unsuited(err) || Suits(envOf(t, tools(cpp, cuda)), p) == nil ||
			!strings.Contains(err.Error(), "needs `cuda >= 13`") {
			t.Errorf("%d: %v", i, err)
		}
	}
	got, err = Lower("c", envOf(t, tools(cpp, cudaToo)), mac)
	if err != nil || !reflect.DeepEqual(got.Stack[0]["packages"], []any{"cxx-compiler"}) || got.UsesCard || len(got.Without) != 1 {
		t.Errorf("%v %v %v", got.Stack, got.Without, err)
	}
	// the lock keeps both
	if all, _ := Variants("c", envOf(t, tools(cpp, cudaToo))); len(all) != 2 {
		t.Errorf("%v", all)
	}
	if all, _ := Variants("c", envOf(t, tools(cpp, cuda))); len(all) != 1 {
		t.Errorf("%v", all)
	}
	// it can use a card, and installs nothing for it
	for p, uses := range map[*Place]bool{&lmo: true, &none: false} {
		if got, err := Lower("t", envOf(t, tools(torchToo)), *p); err != nil || got.UsesCard != uses {
			t.Errorf("%v %v", got.UsesCard, err)
		}
	}
}

// the share of a card a module says, where there is one: a condition is answered there, and two cannot differ
func TestTheShareOfACard(t *testing.T) {
	gpu := func(share string) string {
		return `{ "tool": "Gpu", "optional": true, "needs": "gpu", "gpu": true, "share": ` + share + ` }`
	}
	for p, want := range map[*Place]string{&lmo: "75%", &none: ""} {
		if got, err := Lower("t", envOf(t, tools(gpu(`"75%"`), cudaToo)), *p); err != nil || got.CardShare != want {
			t.Errorf("%q %v", got.CardShare, err)
		}
	}
	when := `{ "when": [ [ "machine = lmo", "24G" ] ], "otherwise": "50%" }`
	if got, err := Lower("t", envOf(t, tools(gpu(when))), lmo); err != nil || got.CardShare != "24G" {
		t.Errorf("%q %v", got.CardShare, err)
	}
	if _, err := Lower("t", envOf(t, tools(gpu(`"75%"`), gpu(`"50%"`))), lmo); err == nil || !strings.Contains(err.Error(), "two shares") {
		t.Errorf("%v", err)
	}
}

// a node of a scheduler: what the scheduler says of it is known; the rest is taken for the best, and checked by the run there
func TestANodeNobodyHasSeen(t *testing.T) {
	login := Facts{System: "linux", Arch: "x86_64", Flags: []string{"avx2"}, CPUs: 8}
	node22 := "NodeName=node22 Arch=x86_64 CoresPerSocket=32\n   CPUAlloc=0 CPUEfctv=64 CPUTot=64 CPULoad=0.1\n   Gres=gpu:a6000:2(S:0-1)\n"
	cards := login.OfNode(node22)
	if cards.CPUs != 64 || cards.Cards != 2 || !cards.CardUnseen || !cards.CPUUnseen {
		t.Errorf("%+v", cards)
	}
	if f := login.OfNode("   CPUTot=96 CPULoad=0.1\n   Gres=(null)\n"); f.CPUs != 96 || f.Cards != 0 || f.CardUnseen {
		t.Errorf("%+v", f)
	}
	if f := login.OfNode(""); !f.CardUnseen || f.CPUs != 0 {
		t.Errorf("%+v", f)
	}
	got, err := Lower("c", envOf(t, tools(cpp, cuda, `{ "tool": "Cpu", "needs": "avx512f" }`)), place(cards))
	if err != nil || !got.UsesCard || !reflect.DeepEqual(got.Assumes, map[string]bool{"cuda >= 13": true, "avx512f": true}) {
		t.Errorf("%v %v", got.Assumes, err)
	}
	there := Facts{System: "linux", Arch: "x86_64", Flags: []string{"avx2"}, Cards: 1, Card: Card{"sm86", 48, "13.2"}}
	if wrong := there.Unlike(got.Assumes); !reflect.DeepEqual(wrong, []string{"avx512f"}) {
		t.Errorf("%v", wrong)
	}
	// a run that took none of its cards sees none: nothing is said of them
	there.Cards, there.Card = 0, Card{}
	if there = there.There(node22); there.Cards != 2 || !there.CardUnseen || there.CPUs != 64 || !reflect.DeepEqual(there.Unlike(got.Assumes), []string{"avx512f"}) {
		t.Errorf("%+v", there)
	}
	// and one whose node has none knows it
	there.Cards = 0
	if there = there.There("   CPUTot=96 CPULoad=0.1\n   Gres=(null)\n"); there.CardUnseen || !reflect.DeepEqual(there.Unlike(got.Assumes), []string{"avx512f", "cuda >= 13"}) {
		t.Errorf("%+v", there)
	}
	if has := there.Declared(); has != `[ errand.Cpu( 96, "avx2" ) ]` {
		t.Error(has)
	}
	seen := Facts{System: "linux", Arch: "x86_64", CPUs: 64, Flags: []string{"avx2"}, Cards: 2, Card: Card{"sm86", 48, "13.2"}}
	if has := seen.Declared(); has != `[ errand.Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ), errand.Cpu( 64, "avx2" ) ]` || seen.Differs(seen.Has()) != "" {
		t.Error(has)
	}
	if d := seen.Differs(project.Has{GPU: &project.HasGPU{Count: 1, Arch: "sm75"}, CPU: &project.HasCPU{Flags: []string{"avx512f"}}}); d != "arch sm86, not sm75, cards: 2, not 1, no avx512f" {
		t.Error(d)
	}
	said := cards.With(project.Has{GPU: &project.HasGPU{Count: 2, Arch: "sm86", RAM: "48G", Cuda: "13.2"}, CPU: &project.HasCPU{Count: 64, Flags: []string{"avx2"}}})
	if said.CardUnseen || said.CPUUnseen || said.Card != (Card{"sm86", 48, "13.2"}) {
		t.Errorf("%+v", said)
	}
}

func TestWhatAMachineSaysOfItself(t *testing.T) {
	if n, c := cardsIn("8.6, 49140\n8.6, 49140\n"); n != 2 || c.Arch != "sm86" || c.RAM != 48 {
		t.Errorf("%d %v", n, c)
	}
	if n, _ := cardsIn("NVIDIA-SMI has failed\n"); n != 0 {
		t.Error("a driver that fails has cards")
	}
	arm := sysctlFlags("hw.optional.neon: 1\nhw.optional.arm.FEAT_BF16: 1\nhw.optional.arm.FEAT_EBF16: 0\nhw.optional.arm.FEAT_DotProd: 1\n")
	if !reflect.DeepEqual(arm, []string{"neon", "bf16", "dotprod"}) || !reflect.DeepEqual(leastOf(arm), []string{"bf16"}) {
		t.Errorf("%v %v", arm, leastOf(arm))
	}
	if got := leastOf(flagsIn("processor : 0\nflags\t\t: fpu sse4_2 avx fma f16c bmi2 avx2 avx512f avx512dq\n")); !reflect.DeepEqual(got, []string{"avx512dq"}) {
		t.Errorf("%v", got)
	}
}

// the same words on both sides: what a declaration may say is what is answered here
func TestTheInstructionsAreThoseOfTheLibrary(t *testing.T) {
	py, err := os.ReadFile("../../lib/errand/condition.py")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(py), "\nCPU ")
	list, _, _ = strings.Cut(list, " )\n")
	var said, known []string
	for _, m := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(list, -1) {
		said = append(said, m[1])
	}
	for _, i := range instructions {
		known = append(known, i.name)
	}
	if !reflect.DeepEqual(said, known) {
		t.Errorf("%v\n%v", said, known)
	}
}

func TestNothingIsAskedOfTheMachineForNothing(t *testing.T) {
	p := Place{Named: func(string) bool { return false }, Facts: func() (Facts, error) { t.Error("asked"); return Facts{}, nil }}
	if _, err := Lower("e", envOf(t, `{ "tools": [ { "pip": [ "numpy", { "when": [ [ "machine = lmo", "x" ] ] } ] } ] }`), p); err != nil {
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
