//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A node of a cluster with no way out, whose login node has none either ( Jean Zay ): what a run there asks for by its
// URL -- declared at launch, made while its environment is, or asked by the run itself -- is downloaded by whoever
// follows it and sent into the copies of the store they share. Before, nobody heard the node: the run waited until
// the allocation's time was up ( the wheels of a venv over a module of Jean Zay ).
func TestWhatANodeWithNoWayOutAsksForIsBroughtByWhoFollows(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.slurm()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("contents of " + r.URL.Path + "\n"))
	}))
	defer server.Close()
	p.write("errand-conf.py", `import errand
errand.envs[ "far" ] = errand.Env( [ errand.Ssh( host = "box" ), errand.Slurm( keep_alive = "30m" ) ] )
`)
	_ = os.WriteFile(filepath.Join(p.far, "offline"), nil, 0o644)
	declared, asked := server.URL+"/declared.txt", server.URL+"/asked.txt"
	o := p.errand("", "run", "--env", "far", "--data", declared, "sh", "-c",
		`cat "$("$ERRAND" download `+declared+`)" "$("$ERRAND" download `+asked+`)"`)
	if o.code != 0 || o.out != "contents of /declared.txt\ncontents of /asked.txt\n" {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	for _, url := range []string{declared, asked} {
		if !strings.Contains(o.err, "has no way to "+url+" -- downloading it here") {
			t.Errorf("not said for %s:\n%s", url, o.err)
		}
	}
	farData := filepath.Join(p.farCache(), "held", "data")
	for _, name := range []string{"declared.txt", "asked.txt"} {
		if kept, _ := filepath.Glob(filepath.Join(farData, "*", name)); len(kept) != 1 {
			t.Errorf("%s, in the copies over there: %v", name, kept)
		}
	}
}
