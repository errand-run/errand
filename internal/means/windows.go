package means

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// An environment whose runs are on Windows ( ADR 0057 ): `system = "windows"`, or `--system windows`. A machine that has QEMU
// boots the Windows errand installs ( `errand.Windows`, made of it here ): the Python of python.org, the build tools of Visual
// Studio, and what pip installs, in its image; what the project works on comes with it, and is found on PYTHONPATH.

// onWindows: whether the runs of an environment are on Windows
func onWindows(said *project.Asks, at Place) bool {
	return cmp.Or(at.System, said.System) == "windows"
}

// OnWindows: whether the runs of an environment of modules are on the Windows a machine boots
func OnWindows(e project.Env, at Place) bool { return e.Asks != nil && onWindows(e.Asks, at) }

// inWindows: the layers of an environment that runs on the Windows the place boots, after those that reach the place
func inWindows(e project.Env, at Place) (project.Env, error) {
	guest, err := guestOf(at)
	if err != nil {
		return e, err
	}
	w, err := windowsAsks(e.Asks, guest)
	if err != nil {
		return e, err
	}
	box := project.Layer{"type": "Windows", "python": w.python}
	if at.Run.CPUs > 0 { // ( unsaid: half of the machine that boots it )
		box["cpus"] = math.Ceil(at.Run.CPUs)
	}
	if at.Run.RAM > 0 {
		box["ram"] = fmt.Sprintf("%dM", int(at.Run.RAM))
	}
	var provision []any
	if w.clang {
		provision = append(provision, llvmMingwInstalled)
		maps.Copy(w.vars, llvmMingwVars())
	}
	if len(w.pip) > 0 {
		provision = append(provision, pipInstalled(w.python, w.pip))
	}
	if len(provision) > 0 {
		box["provision"] = provision
	}
	if len(w.also) > 0 {
		box["also"] = anys(w.also)
	}
	e.Stack = append(append([]project.Layer{}, e.Stack...), box)
	if len(w.vars) > 0 {
		e.Stack = withVars(e.Stack, w.vars)
	}
	e.Asks, e.Without = nil, w.without
	return e, nil
}

// guestOf: the Windows a place boots, as the conditions of a project ask about it -> refused where the place cannot boot one
func guestOf(at Place) (Place, error) {
	if at.Facts == nil { // ( no machine, only the answers of a condition: see Variants ) -- and Windows has no lock of errand's
		return at, ErrUnsuited{"Windows is booted by a machine, and none is said here"}
	}
	f, err := at.Facts()
	if err != nil {
		return at, err
	}
	if !f.Qemu {
		return at, ErrUnsuited{"Windows is booted by QEMU, on an x86-64 machine with kvm ( there: " + f.Short() + Installing(f, "qemu") +
			"; `tools = [ errand.Qemu() ]` says it has it )"}
	}
	guest := Facts{System: "windows", Arch: "x86_64", CPUs: 4, Internet: f.Internet} // ( no card goes in it )
	at.Facts = func() (Facts, error) { return guest, nil }
	at.Tools, at.Modules, at.Images = nil, nil, Imaging{}
	return at, nil
}

// windowsAsks: what an environment needs of a Windows
type windowsNeeds struct {
	python    string
	pip, also []string
	vars      map[string]any
	without   []string
	clang     bool // C and C++ by llvm-mingw's clang, which errand installs, in place of Visual Studio's
}

func windowsAsks(said *project.Asks, guest Place) (windowsNeeds, error) {
	w := windowsNeeds{vars: map[string]any{}}
	var develop []string
	for _, t := range said.Tools {
		lacks, err := guest.lacks(t)
		if err != nil {
			return w, err
		}
		if lacks == "" && !onWindowsAlready(t) {
			lacks = "what errand does not install on Windows yet"
		}
		if lacks != "" && !t.Optional {
			return w, ErrUnsuited{t.Said + " needs " + lacks}
		}
		if lacks != "" {
			w.without = append(w.without, t.Said+": no "+lacks)
			continue
		}
		if t.Tool == "Python" {
			if err := w.takePython(t, guest, &develop); err != nil {
				return w, err
			}
		}
		vars, _ := varsOf(t.Vars, t).(map[string]any)
		if t.Tool == "C" || t.Tool == "Cpp" {
			switch compilerAsked(t).family {
			case "clang":
				w.clang = true
			case "":
				vars = msvcFlags(vars)
			default:
				return w, ErrUnsuited{t.Said + ": on Windows, Visual Studio's compiler, or clang ( `compiler = \"clang\"` )"}
			}
		}
		for k, raw := range vars {
			if v, there, err := valueOf(raw, guest); err != nil {
				return w, err
			} else if there {
				w.vars[k] = v
			}
		}
	}
	for k, raw := range said.Vars {
		if v, there, err := valueOf(raw, guest); err != nil {
			return w, err
		} else if there {
			w.vars[k] = v
		}
	}
	var err error
	if w.python, err = windowsPython(w.python); err != nil {
		return w, err
	}
	w.developed(develop, guest.Root)
	return w, nil
}

// onWindowsAlready: whether what a module needs is in the Windows errand boots: its Python and what pip installs, the compilers of
// Visual Studio, or nothing to install
func onWindowsAlready(t project.Tool) bool {
	switch t.Tool {
	case "Python", "C", "Cpp":
		return true
	}
	return t.Packages == nil && t.Archive == nil && t.Pip == nil
}

func (w *windowsNeeds) takePython(t project.Tool, guest Place, develop *[]string) error {
	if v, there, err := valueOf(t.Python, guest); err != nil {
		return err
	} else if there && v != nil {
		w.python = fmt.Sprint(v)
	}
	for _, l := range []struct {
		said any
		to   *[]string
	}{{t.Pip, &w.pip}, {t.Develop, develop}} {
		items, err := listOf(l.said, guest)
		if err != nil {
			return err
		}
		for _, item := range items {
			*l.to = added(*l.to, item)
		}
	}
	return nil
}

// developed: what the project works on, found on PYTHONPATH in the copy of the project the Windows has ( its `src/` when there
// is one ); what is outside the project goes with it
func (w *windowsNeeds) developed(develop []string, root string) {
	var paths []string
	for _, d := range develop {
		d, _, _ = strings.Cut(d, "[") // ( its extras: pip has installed what they need )
		d = path.Clean(filepath.ToSlash(d))
		if d == ".." || strings.HasPrefix(d, "../") {
			w.also = added(w.also, d)
		}
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(d), "src")); err == nil && st.IsDir() {
			d = path.Join(d, "src")
		}
		paths = append(paths, `{root}\`+strings.ReplaceAll(d, "/", `\`))
	}
	if len(paths) > 0 {
		w.vars["PYTHONPATH"] = strings.Join(paths, ";")
	}
}

var release = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// windowsPython: the release of python.org a Windows installs for a version asked: said whole, or the one errand knows
func windowsPython(wants string) (string, error) {
	switch {
	case wants == "" || strings.HasPrefix(project.GuestPython, wants+"."):
		return project.GuestPython, nil
	case release.MatchString(wants):
		return wants, nil
	case strings.ContainsAny(wants, "<>=!") && layer.VersionMatches(project.GuestPython, wants):
		return project.GuestPython, nil
	}
	return "", fmt.Errorf("Python( %q ) on Windows: say which release of python.org, Python( \"%s.0\" ) for instance", wants, wants)
}

// pipInstalled: what pip installs in the image, a line of PowerShell
func pipInstalled(python string, pip []string) string {
	major, minor, _ := strings.Cut(python, ".")
	minor, _, _ = strings.Cut(minor, ".")
	quoted := make([]string, len(pip))
	for i, p := range pip {
		quoted[i] = "'" + strings.ReplaceAll(p, "'", "''") + "'"
	}
	exe := `C:\Program Files\Python` + major + minor + `\python.exe`
	return "& '" + exe + "' -m pip install --no-warn-script-location " + strings.Join(quoted, " ") +
		`; if ( $LASTEXITCODE ) { throw "pip: exit $LASTEXITCODE" }`
}

var norm = regexp.MustCompile(`^-std=(c\+\+|c)(\d+)$`)

// msvcFlags: the norm of C and C++, as Visual Studio's compiler reads it: `-std=c++23` is `/std:c++latest`
func msvcFlags(vars map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range vars {
		s, _ := v.(string)
		if m := norm.FindStringSubmatch(s); m != nil {
			switch {
			case m[1] == "c++" && m[2] > "20":
				s = "/std:c++latest"
			case m[1] == "c" && m[2] > "17":
				s = "/std:clatest"
			default:
				s = "/std:" + m[1] + m[2]
			}
			out[k] = s
			continue
		}
		out[k] = v
	}
	return out
}

// bootsWindows: whether this machine boots the Windows errand installs at the speed of its processor: QEMU, on x86-64, with kvm
// ( or macOS's own )
func bootsWindows() bool {
	if runtime.GOARCH != "amd64" {
		return false
	}
	for _, p := range []string{"qemu-system-x86_64", "qemu-img"} {
		if _, err := exec.LookPath(p); err != nil {
			return false
		}
	}
	if runtime.GOOS == "darwin" {
		return true
	}
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err == nil {
		f.Close()
	}
	return err == nil
}
