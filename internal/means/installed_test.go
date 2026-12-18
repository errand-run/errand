package means

import (
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// What is installed is written with what errand found of it, and what is missing is said with how it is installed there
func TestWhatIsInstalledIsWrittenAndWhatIsMissingSaid(t *testing.T) {
	f := Facts{System: "linux", Arch: "x86_64", Installed: []project.Installed{
		{Kind: "Apptainer", Path: "/usr/bin/apptainer", Version: "1.4.1", Build: "fakeroot"}, {Kind: "Sudo"}, {Kind: "Apt"},
		{Kind: "Module", Name: "gcc/14.2.0"}}}
	want := `[ errand.Apptainer( path = "/usr/bin/apptainer", version = "1.4.1", build = "fakeroot" ), errand.Sudo(), errand.Apt(), errand.Module( "gcc/14.2.0" ) ]`
	if got := f.DeclaredTools(); got != want {
		t.Errorf("written:\n %s\nnot\n %s", got, want)
	}
	if got := f.ImageBuild(); got != "fakeroot" {
		t.Errorf("how it builds: %q", got)
	}
	if got := f.Installs("qemu"); got != "sudo apt install qemu-system-x86 qemu-utils" {
		t.Errorf("with sudo: %q", got)
	}
	f.Installed = []project.Installed{{Kind: "Dnf"}}
	if got := f.Installs("qemu"); got != "dnf install qemu-kvm qemu-img, by an administrator" {
		t.Errorf("without sudo: %q", got)
	}
	f.Installed = nil
	if got := f.Installs("qemu"); got != "" {
		t.Errorf("no packager: %q", got)
	}
	f.Installed = []project.Installed{{Kind: "Sudo"}, {Kind: "Apt"}}
	if _, err := Lower("win", project.Env{Asks: &project.Asks{System: "windows"}}, Place{Facts: func() (Facts, error) { return f, nil }}); err == nil ||
		!strings.Contains(err.Error(), "sudo apt install qemu-system-x86 qemu-utils") {
		t.Errorf("windows where there is no qemu: %v", err)
	}
}

// A program's version, as it says it
func TestTheVersionAProgramSays(t *testing.T) {
	for said, want := range map[string]string{"apptainer version 1.4.1-1.el9": "1.4.1", "QEMU emulator version 8.2.2 (Debian 1:8.2.2)": "8.2.2",
		"singularity-ce version 4.1": "4.1"} {
		if m := versionSaid.FindStringSubmatch(said); m == nil || m[1] != want {
			t.Errorf("%s -> %v", said, m)
		}
	}
}

// A module is written with what it provides: what errand knows by its name, loaded; nothing for one that leads nowhere
func TestAModuleIsWrittenWithWhatItProvides(t *testing.T) {
	f := Facts{Installed: []project.Installed{{Kind: "Module", Name: "cuda/12.8.0", Provides: []project.Provided{{Tool: "Cuda", Version: "12.8"}}},
		{Kind: "Module", Name: "Julia/1.11.6", Provides: []project.Provided{}}, {Kind: "Module", Name: "go/1.25.2"}}}
	want := `[ errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] ), errand.Module( "Julia/1.11.6", provides = [ ] ), errand.Module( "go/1.25.2" ) ]`
	if got := f.DeclaredTools(); got != want {
		t.Errorf("written:\n %s\nnot\n %s", got, want)
	}
	for module, want := range map[string]int{"Julia/1.11.6": 1, "cuda/12.8.0": 1, "rust/1.85": 1, "gcc/14.2.0": 1, "llvm/19": 1, "go/1.25.2": 0, "R/4.5.1": 0} {
		if got := len(providersNamed(module)); got != want {
			t.Errorf("%s: %d providers, not %d", module, got, want)
		}
	}
}
