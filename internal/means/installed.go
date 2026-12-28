package means

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/project"
)

// What is installed on a machine that errand makes use of is seen there and written among its tools, with what errand found of it
// ( ADR 0057 ): where its program is, its version, how apptainer builds images there. The packager says what to
// install where something is missing; errand installs nothing by itself, and never tries sudo to see whether it may: a refused one is
// reported to the administrators.

// InstalledHere: what is installed on this machine that errand makes use of; the modules of a cluster apart ( modules.go )
func InstalledHere() []project.Installed {
	var out []project.Installed
	if p := imageProgram(); p != "" {
		if t := seenProgram(strings.ToUpper(p[:1])+p[1:], p); t.Version != "" { // ( one that cannot say its version does not run: node18's )
			t.Build = imageBuild()
			out = append(out, t)
		}
	}
	if bootsWindows() {
		out = append(out, seenProgram("Qemu", "qemu-system-x86_64"))
	}
	out = append(out, CompilersHere()...)
	if p := packager(); p != "" {
		out = append(out, project.Installed{Kind: p})
	}
	return out
}

// seenProgram: a program on the PATH, where it is and its version
func seenProgram(kind, program string) project.Installed {
	path, _ := exec.LookPath(program)
	return project.Installed{Kind: kind, Path: path, Version: versionOf(path)}
}

var versionSaid = regexp.MustCompile(`\b(\d+\.\d+(?:\.\d+)?)`)

// versionOf: the version a program says it is, `apptainer version 1.4.1-1.el9` -> 1.4.1; "" where it says none
func versionOf(path string) string {
	if path == "" {
		return ""
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	out, _ := exec.CommandContext(ctx, path, "--version").Output()
	if m := versionSaid.FindStringSubmatch(string(out)); m != nil {
		return m[1]
	}
	return ""
}

// imageBuild: how apptainer builds an image with a `%post` here: in a namespace of one's own where the system gives one ( a line of
// /etc/subuid, or namespaces anybody may make ), else not: through sudo only where one says so
func imageBuild() string {
	if runtime.GOOS == "linux" && (subordinate() || namespaces()) {
		return project.BuildsFakeroot
	}
	return project.BuildsNone
}

// subordinate: whether /etc/subuid gives this user ids of its own
func subordinate() bool {
	me, err := user.Current()
	if err != nil {
		return false
	}
	said, _ := os.ReadFile("/etc/subuid")
	for _, line := range strings.Split(string(said), "\n") {
		if who, _, ok := strings.Cut(line, ":"); ok && (who == me.Username || who == me.Uid) {
			return true
		}
	}
	return false
}

// namespaces: whether anybody may make a namespace of users here
func namespaces() bool {
	most, err := os.ReadFile("/proc/sys/user/max_user_namespaces")
	if n, _ := strconv.Atoi(strings.TrimSpace(string(most))); err != nil || n == 0 {
		return false
	}
	clone, err := os.ReadFile("/proc/sys/kernel/unprivileged_userns_clone") // ( Debian's, where it is )
	return err != nil || strings.TrimSpace(string(clone)) != "0"
}

// packagers: the programs that install a system's packages, by what errand writes of them
var packagers = []struct{ kind, program string }{{"Apt", "apt-get"}, {"Dnf", "dnf"}, {"Brew", "brew"}}

// packager: what installs this machine's packages; "": none errand knows
func packager() string {
	for _, p := range packagers {
		if _, err := exec.LookPath(p.program); err == nil {
			return p.kind
		}
	}
	return ""
}

// packaged: what each packager calls a program errand makes use of
var packaged = map[string]map[string]string{
	"qemu":      {"Apt": "qemu-system-x86 qemu-utils", "Dnf": "qemu-kvm qemu-img", "Brew": "qemu"},
	"apptainer": {"Apt": "apptainer", "Dnf": "apptainer"},
}

// Installs: the command that installs a program errand makes use of on a place of these facts, to be copied by who administers it:
// `sudo apt install qemu-system-x86 qemu-utils`; "" where errand does not know
func (f Facts) Installs(program string) string {
	for _, p := range packagers {
		names, known := packaged[program][p.kind]
		if !known || !f.has(p.kind) {
			continue
		}
		line := strings.ToLower(p.kind) + " install " + names
		if p.kind == "Brew" {
			return line
		}
		return "sudo " + line
	}
	return ""
}

// Installing: `; to install it, if you administer that machine: sudo apt install …`, where errand knows how it is installed there: it
// does not know whether one may, and a sudo typed by who may not is reported
func Installing(f Facts, program string) string {
	line := f.Installs(program)
	switch {
	case line == "":
		return ""
	case strings.HasPrefix(line, "sudo "):
		return "; to install it, if you administer that machine: " + line
	}
	return "; to install it: " + line
}

// has: whether something of that kind was seen installed
func (f Facts) has(kind string) bool {
	return slices.ContainsFunc(f.Installed, func(t project.Installed) bool { return t.Kind == kind })
}

// imagesBy: the program the place runs images with, as seen; "": none that runs
func imagesBy(installed []project.Installed) string {
	for _, t := range installed {
		if t.Kind == "Apptainer" || t.Kind == "Singularity" {
			return strings.ToLower(t.Kind)
		}
	}
	return ""
}

// ImageBuild: how the place builds images with a `%post`, as seen
func (f Facts) ImageBuild() string {
	for _, t := range f.Installed {
		if t.Kind == "Apptainer" || t.Kind == "Singularity" {
			return t.Build
		}
	}
	return ""
}
