package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/errand-run/errand/internal/runinfo"
)

// a run whose record says FAIL fails the command, whatever code came back through the way it was followed
func TestRecordedFollowsTheRecords(t *testing.T) {
	leaf := func(status string) *string {
		dir := t.TempDir()
		if status != "" {
			if err := os.WriteFile(filepath.Join(dir, runinfo.ResultName), []byte(`{"v":1,"name":"x","status":"`+status+`"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return &dir
	}
	empty, why := "", "the project could not be pushed"
	cases := []struct {
		name string
		code int
		runs []aRun
		want int
	}{
		{"all pass", 0, []aRun{{leaf: leaf("PASS")}, {leaf: leaf("PASS")}}, 0},
		{"all FAIL, code 0", 0, []aRun{{leaf: leaf("FAIL")}, {leaf: leaf("FAIL")}}, 1},
		{"one FAIL among passes", 0, []aRun{{leaf: leaf("PASS")}, {leaf: leaf("FAIL")}}, 1},
		{"skipped stays 77", 77, []aRun{{leaf: leaf("SKIP")}}, 77},
		{"a code of its own is kept", 3, []aRun{{leaf: leaf("FAIL")}}, 3},
		{"not started, no record", 0, []aRun{{leaf: &empty}, {}}, 0},
		{"refused before it started", 0, []aRun{{leaf: leaf("PASS")}, {leaf: &empty, refused: &why}}, 1},
	}
	for _, c := range cases {
		if got := recorded(c.code, c.runs); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
