package layer

import (
	"reflect"
	"testing"
)

// ADR 0057: what is resolved for another place, or after a change, keeps the versions the lock has, where it can
func TestTheVersionsTheLockHasAreKept(t *testing.T) {
	l := &Lock{Envs: map[string]*LockedDecl{
		"a": {Name: "uv:e", Resolutions: []Resolution{{ID: "1", Python: "3.13.18", Resolved: "2026-12-17 on a", Pip: []PipPin{{Pin: "numpy==2.4.0"}, {Pin: "colorama==0.4.6 ; sys_platform == 'win32'"}}}}},
		"b": {Name: "micromamba:e", Resolutions: []Resolution{{ID: "2", Resolved: "2026-12-01 on b", Pip: []PipPin{{Pin: "NumPy==2.3.0"}, {Pin: "six==1.17.0"}},
			Conda: []string{"https://x/linux-64/gcc_linux-64-15.3.0-h1_2.conda#sha256:ab", "https://x/noarch/pip-26.1-pyh_0.conda#sha256:cd"}}}},
		"c": {Name: "uv:other", Resolutions: []Resolution{{ID: "3", Resolved: "2026-12-17 on c", Pip: []PipPin{{Pin: "torch==2.14.1"}}}}},
	}}
	k := l.VersionsOf("micromamba:e")
	if want := []string{"numpy==2.4.0", "colorama==0.4.6 ; sys_platform == 'win32'", "six==1.17.0"}; !reflect.DeepEqual(k.Pip, want) {
		t.Errorf("%q", k.Pip)
	}
	for asked, want := range map[string]string{"": "3.13.18", "3.13": "3.13.18", ">=3.11": "3.13.18", "3.12": "3.12", "3.13.5": "3.13.5"} {
		if got := k.PythonFor(asked); got != want {
			t.Errorf("%q: %q", asked, got)
		}
	}
	got, some := k.CondaFor([]string{"gcc_linux-64", "pip", "pip>=3", "python=3.13", "python=3.12", "cmake", "pytorch=2.14.1=*cuda*"})
	if want := []string{"gcc_linux-64==15.3.0", "pip==26.1", "pip>=3", "python==3.13.18", "python=3.12", "cmake", "pytorch=2.14.1=*cuda*"}; !some || !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
	if _, some := (&Lock{}).VersionsOf("uv:e").CondaFor([]string{"pip"}); some {
		t.Error("nothing is kept of nothing")
	}
}
