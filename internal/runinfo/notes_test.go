package runinfo

import "testing"

// a run followed and not ended here keeps its note: `errand attach` takes it again, and a grid says so of it
func TestHeld(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	t.Setenv("ERRAND_INSTANCE", "")
	n := RunNote{V: 1, ID: "510b65d8aaaa"}
	if Held(n.ID) {
		t.Fatal("held before it was written")
	}
	n.Write()
	if !Held(n.ID) {
		t.Fatal("not held once written")
	}
	n.Forget()
	if Held(n.ID) || Held("") {
		t.Fatal("held once forgotten")
	}
}
