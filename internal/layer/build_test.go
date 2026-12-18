package layer

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// An interpreter named as for any system is where Windows has it; a venv of errand's is in its store, entered by its
// interpreter
func TestAVenvOnWindows(t *testing.T) {
	OnWindows = true
	defer func() { OnWindows = false }()
	ctx := Context{Root: t.TempDir()}
	got, err := Wrap([]project.Layer{{"type": "Venv", "python": ".venv/bin/python"}}, Command{Argv: []string{"python", "x.py"}}, ctx)
	if err != nil || got.Argv[0] != filepath.ToSlash(filepath.Join(ctx.Root, ".venv/Scripts/python.exe")) {
		t.Errorf("what runs: %v %v", got.Argv, err)
	}
	if p := VenvPython(`C:\s\uv\x`); p != filepath.Join(`C:\s\uv\x`, "Scripts", "python.exe") {
		t.Errorf("a venv's python: %s", p)
	}
	if len(Artefacts([]project.Layer{{"type": "Venv", "python": "py"}})) != 0 || len(Artefacts([]project.Layer{{"type": "Uv"}})) != 1 {
		t.Error("a Venv names an interpreter; a Uv is errand's")
	}
	if _, err := Wrap([]project.Layer{{"type": "Uv"}}, Command{Argv: []string{"python"}}, ctx); err == nil {
		t.Error("a venv of errand's not built: said")
	}
}

// ADR 0057: a run that does not say what it takes of a node of a cluster gets the processors that go with its cards
func TestTheProcessorsOfANode(t *testing.T) {
	node := project.Layer{"type": "Slurm", "node": map[string]any{"cpus": 64.0, "gpus": 2.0}}
	two := project.Layer{"type": "Slurm", "nodes": 2.0, "node": map[string]any{"cpus": 56.0, "gpus": 0.0}}
	for _, c := range []struct {
		l           project.Layer
		cpus        float64
		gpus, ranks int
		want        float64
	}{{node, 0, 0, 1, 64}, {node, 0, 1, 1, 32}, {node, 0, 2, 1, 64}, {node, 0, 1, 2, 32}, {node, 8, 1, 1, 8}, {two, 0, 0, 8, 14}, {project.Layer{"type": "Slurm"}, 0, 1, 1, 0}} {
		if got := SlurmCPUs(c.l, c.cpus, c.gpus, c.ranks); got != c.want {
			t.Errorf("%v: %v", c, got)
		}
	}
}

// a run given the whole node takes its memory with it; a share of it, one that says its memory, or a layer that says its
// processors, do not
func TestTheWholeNodeTakesItsMemory(t *testing.T) {
	node := func(more project.Layer) project.Layer {
		l := project.Layer{"type": "Slurm", "node": map[string]any{"cpus": 40.0, "gpus": 0.0}}
		for k, v := range more {
			l[k] = v
		}
		return l
	}
	for _, c := range []struct {
		l    project.Layer
		cpus float64
		ram  float64
		want bool
	}{{node(nil), 40, 0, true}, {node(nil), 10, 0, false}, {node(nil), 40, 8192, false}, {node(project.Layer{"cpus": 40.0}), 40, 0, false},
		{node(project.Layer{"extra": []any{"--mem=64G"}}), 40, 0, false}, {project.Layer{"type": "Slurm"}, 4, 0, false}} {
		flags := strings.Join(SlurmFlags(c.l, c.cpus, c.ram, 0, false, "", 1), " ")
		if got := strings.Contains(flags, "--mem 0"); got != c.want {
			t.Errorf("%v, %g cpus, %g MB: %s", c.l, c.cpus, c.ram, flags)
		}
	}
}
