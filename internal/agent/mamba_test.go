package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// What conda gives is seen by its name and version, however it is installed: a conda package has no `==` in a freeze
func TestWhatCondaGives(t *testing.T) {
	said := `[{"name":"numpy","version":"2.5.3"},{"name":"torch","version":"2.10.0"},{"name":"Typing_Extensions","version":"4.15.0"}]`
	given, constraints, err := parseListed(said)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"numpy", "torch", "typing-extensions"} {
		if !given[n] {
			t.Errorf("%s is given by conda: %v", n, given)
		}
	}
	if got := strings.Join(constraints, " "); got != "Typing_Extensions==4.15.0 numpy==2.5.3 torch==2.10.0" {
		t.Errorf("constraints: %s", got)
	}
	if _, _, err := parseListed("warning: something\n[]"); err != nil {
		t.Errorf("what uv says before the list: %v", err)
	}
}

// The store keeps what a project's lock holds, and lets go of the rest once unused
func TestTheStoreIsTidied(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	t.Setenv("ERRAND_INSTANCE", "")
	root := t.TempDir()
	now := time.Now()
	old := now.Add(-40 * 24 * time.Hour).Format("2006-01-02 15:04:05")
	fresh := now.Add(-2 * 24 * time.Hour).Format("2006-01-02 15:04:05")
	made := func(dir, used string, replaced bool) string {
		prefix := filepath.Join(mambaDir(), dir)
		_ = os.MkdirAll(filepath.Join(prefix, "conda-meta"), 0o755)
		_ = writeStore(storeRecord{ID: dir, Dir: dir, Used: used, Replaced: replaced})
		return prefix
	}
	kept := made("declared", old, false)
	unusedLong := made("gone", old, false)
	unusedLately := made("recent", fresh, false)
	replaced := made("declared-2", fresh, true)
	// a project whose lock holds `declared`
	l := project.Layer{"type": "Micromamba", "packages": []any{"numpy"}}
	lock := &layer.Lock{Envs: map[string]*layer.LockedDecl{}}
	lock.Add("d", "micromamba", layer.Resolution{ID: "declared"})
	if err := lock.Write(root); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Dir(layer.RefPath(root, l)), 0o755)
	_ = kit.WriteRecord(layer.RefPath(root, l), layer.MambaRef{Root: root, Declaration: "d", ID: "declared", Prefix: kept, Seen: old})

	// images of the cache: the one the project's recipe makes stays, an old one goes
	_ = os.MkdirAll(filepath.Join(root, "c"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "c", "a.def"), []byte("Bootstrap: docker\n"), 0o644)
	app := project.Layer{"type": "Apptainer", "recipe": "c/a.def"}
	declaredImage := layer.ImageOf(app, root)
	_ = os.MkdirAll(layer.ImagesStore(), 0o755)
	oldImage := filepath.Join(layer.ImagesStore(), "a-0123.sif")
	for _, img := range []string{declaredImage, oldImage} {
		_ = os.WriteFile(img, []byte("sif"), 0o644)
		_ = os.WriteFile(img+".used", nil, 0o644)
		long := now.Add(-40 * 24 * time.Hour)
		_ = os.Chtimes(img+".used", long, long)
	}
	notedImage(root, app, declaredImage)
	_ = os.Chtimes(declaredImage+".used", now.Add(-40*24*time.Hour), now.Add(-40*24*time.Hour))

	gone := PurgeMambaStore(now, false, false, nil)
	if !kit.Exists(declaredImage) || kit.Exists(oldImage) {
		t.Errorf("images: the declared one there %v, the old one there %v", kit.Exists(declaredImage), kit.Exists(oldImage))
	}
	if len(gone) != 3 {
		t.Errorf("what went: %v", gone)
	}
	for p, want := range map[string]bool{kept: true, unusedLong: false, unusedLately: true, replaced: false} {
		if kit.IsDir(p) != want {
			t.Errorf("%s: there %v", filepath.Base(p), !want)
		}
	}
	// on a shared machine, a week is enough
	if gone := PurgeMambaStore(now.Add(6*24*time.Hour), true, false, nil); len(gone) != 1 || kit.IsDir(unusedLately) {
		t.Errorf("shared: %v", gone)
	}
	// the project gone, its environment is no longer declared
	_ = os.RemoveAll(root)
	if gone := PurgeMambaStore(now, false, false, nil); len(gone) != 2 || kit.IsDir(kept) || kit.Exists(declaredImage) {
		t.Errorf("a project that is gone: %v", gone)
	}
}

// A distribution is one name however it is spelt ( PEP 503 ): the lock's `ml-dtypes` is the installed `ml_dtypes`
func TestSpellingIsNotAChange(t *testing.T) {
	prefix := t.TempDir()
	site := filepath.Join(prefix, "lib", "python3.12", "site-packages")
	for name, version := range map[string]string{"ml_dtypes": "0.7.0", "Opt_Einsum": "3.4.0", "zope.interface": "7.2"} {
		info := filepath.Join(site, name+"-"+version+".dist-info")
		if err := os.MkdirAll(info, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(info, "METADATA"), []byte("Metadata-Version: 2.1\nName: "+name+"\nVersion: "+version+"\n\n"), 0o644)
		os.WriteFile(filepath.Join(info, "INSTALLER"), []byte("uv\n"), 0o644)
	}
	r := layer.Resolution{Pip: []layer.PipPin{{Pin: "ml-dtypes==0.7.0"}, {Pin: "opt-einsum==3.4.0 ; python_version >= '3.9'"}, {Pin: "zope-interface==7.2"}}}
	if said, _ := changedByHand(prefix, r); len(said) > 0 {
		t.Fatalf("one spelling for another is not a change:\n%s", strings.Join(said, "\n"))
	}
	r.Pip[0].Pin = "ml-dtypes==0.6.0"
	if said, _ := changedByHand(prefix, r); len(said) != 2 {
		t.Fatalf("another version is a change: %q", said)
	}
	if normal("Ml__Dtypes") != "ml-dtypes" || normal("a.-_b") != "a-b" {
		t.Fatal("PEP 503: lowercase, a run of -_. is one -")
	}
}

// a package of another platform is not one somebody took out
func TestAPinOfAnotherPlatformIsNotAChange(t *testing.T) {
	r := layer.Resolution{Pip: []layer.PipPin{{Pin: "colorama==0.4.6 ; sys_platform == 'win32'"}}}
	if said, _ := changedByHand(t.TempDir(), r); len(said) != 0 {
		t.Errorf("%q", said)
	}
	r.Pip = append(r.Pip, layer.PipPin{Pin: "rich==14.0"})
	if said, _ := changedByHand(t.TempDir(), r); len(said) != 1 {
		t.Errorf("one taken out: %q", said)
	}
}

// what conda put there is conda's, whether or not its package says so ( its wheel 0.48.0 does not ), and a pin it meets is met
func TestWhatCondaPutThereIsNotAChange(t *testing.T) {
	prefix := t.TempDir()
	site := filepath.Join(prefix, "lib", "python3.12", "site-packages")
	for _, p := range []string{"wheel-0.48.0", "packaging-26.4"} {
		name, version, _ := strings.Cut(p, "-")
		info := filepath.Join(site, p+".dist-info")
		_ = os.MkdirAll(info, 0o755)
		_ = os.MkdirAll(filepath.Join(prefix, "conda-meta"), 0o755)
		_ = os.WriteFile(filepath.Join(info, "METADATA"), []byte("Name: "+name+"\nVersion: "+version+"\n\n"), 0o644)
		_ = os.WriteFile(filepath.Join(prefix, "conda-meta", p+".json"),
			[]byte(`{ "name": "`+name+`", "version": "`+version+`", "url": "https://x/`+p+`-0.conda", "files": [ "lib/python3.12/site-packages/`+p+`.dist-info/METADATA" ] }`), 0o644)
	}
	_ = os.Symlink("python3.12", filepath.Join(prefix, "lib", "python3.1"))
	r := layer.Resolution{Conda: []string{"https://x/wheel-0.48.0-0.conda#sha256:a", "https://x/packaging-26.4-0.conda#sha256:b"}, Pip: []layer.PipPin{{Pin: "packaging==26.4"}}}
	if said, _ := changedByHand(prefix, r); len(said) != 0 {
		t.Errorf("%q", said)
	}
}
