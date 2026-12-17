package layer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

func TestTheProgramsOfAnArchiveComeFirst(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	l := project.Layer{"type": "Archive", "name": "julia", "version": "1.11.9", "sha256": strings.Repeat("ab", 32)}
	c, ctx := Command{Argv: []string{"julia", "x.jl"}}, Context{Root: "/p", Environ: []string{"PATH=/usr/bin"}}
	if _, err := Wrap([]project.Layer{l}, c, ctx); err == nil {
		t.Error("an archive that is not there is entered")
	}
	bin := filepath.Join(ArchivePrefix(l), "julia-1.11.9", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "julia"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Wrap([]project.Layer{l, {"type": "Vars", "values": map[string]any{"P": "{root}/sim", "D": []any{"{caches}/julia", ""}}}}, c, ctx)
	sep := string(os.PathListSeparator)
	if err != nil || got.Argv[0] != filepath.Join(bin, "julia") || got.Env["PATH"] != bin+sep+"/usr/bin" || got.Env["P"] != "/p/sim" {
		t.Errorf("%v %v", got, err)
	}
	if d := got.Env["D"]; !strings.HasSuffix(d, "julia"+sep) || strings.Contains(d, "{") {
		t.Errorf("a list is a path: %q", d)
	}
}
