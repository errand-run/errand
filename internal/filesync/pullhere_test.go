package filesync

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWhatPullAsksComesBackFromAPlaceHere(t *testing.T) {
	place, project := t.TempDir(), t.TempDir()
	write := func(at, s string) {
		_ = os.MkdirAll(filepath.Dir(at), 0o755)
		if err := os.WriteFile(at, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(place, "dist", "mac.whl"), "mac")
	write(filepath.Join(place, "dist", "sub", "x.txt"), "x")
	write(filepath.Join(place, "other", "y.txt"), "y")
	write(filepath.Join(project, "dist", "linux.whl"), "linux")
	got, err := PullHere(place, project, []string{"dist/", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dist/mac.whl", "dist/sub/x.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("brought %v, want %v", got, want)
	}
	for _, f := range []string{"dist/mac.whl", "dist/sub/x.txt", "dist/linux.whl"} {
		if _, err := os.Stat(filepath.Join(project, f)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(project, "other")); err == nil {
		t.Fatal("other/ was not asked for")
	}
	if again, _ := PullHere(place, project, []string{"dist"}); len(again) != 0 {
		t.Fatalf("brought again %v", again)
	}
}
