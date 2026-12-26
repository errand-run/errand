package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cards: the scene given one card of 48 GB, which only says itself
func (p *scene) cards() {
	p.t.Helper()
	smi := `#!/bin/sh
case "$*" in
-L) echo "GPU 0: card";;
*compute_cap*) echo "8.6, 49140";;
*memory.total*) echo 49140;;
*--query*) ;;
*) echo "CUDA Version: 13.2";;
esac
`
	tools := p.tools()
	if err := os.WriteFile(filepath.Join(tools, "nvidia-smi"), []byte(smi), 0o755); err != nil {
		p.t.Fatal(err)
	}
	p.env = append(p.env, "PATH="+tools+":"+os.Getenv("PATH"), "CUDA_VISIBLE_DEVICES=0")
}

// A module says the share of a card a run takes when its command says nothing ( ADR 0057 )
func TestTheShareOfACardAModuleSays(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.cards()
	p.write("errand-conf.py", `import errand
errand.add_env( "e", errand.Gpu( optional = True, share = "75%" ) )
`)
	claim := `find "$XDG_RUNTIME_DIR" -name '*.json' -exec cat {} +` // ( its own, the only one )
	for _, c := range []struct {
		say  []string
		gpus int
		ram  any
	}{
		{nil, 1, "75%"},
		{[]string{"--gpu-ram", "30%"}, 1, "30%"},
		{[]string{"--gpus", "1"}, 1, "75%"},
		{[]string{"--gpus", "0"}, 0, nil},
	} {
		o := p.errand("", append(append([]string{"run"}, c.say...), "sh", "-c", claim)...)
		var got struct {
			GPUs   int `json:"gpus"`
			GPURam any `json:"gpu_ram"`
		}
		if err := json.NewDecoder(strings.NewReader(o.out)).Decode(&got); o.code != 0 || err != nil {
			t.Fatalf("%v: exit %d, %v %q %q", c.say, o.code, err, o.out, o.err)
		}
		if got.GPUs != c.gpus || got.GPURam != c.ram {
			t.Errorf("%v: claims %d cards, %v of each", c.say, got.GPUs, got.GPURam)
		}
	}
}
