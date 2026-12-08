package system

import (
	"path/filepath"
	"testing"
)

func TestToolCaches(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", "/zone")
	got := map[string]string{}
	ToolCaches(func(k, v string) { got[k] = v }, func(k string) bool { return k == "APPTAINER_CACHEDIR" })
	if got["XDG_CACHE_HOME"] != filepath.Join("/zone", "caches", "tools") || got["SINGULARITY_CACHEDIR"] == "" {
		t.Errorf("set: %v", got)
	}
	if _, set := got["APPTAINER_CACHEDIR"]; set {
		t.Error("a variable the person set was replaced")
	}
}
