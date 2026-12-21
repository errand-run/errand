package command

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/layer"
)

// of the wheels uv lists for a package, the first; a package with none is refused
func TestTheWheelsOfAPylock(t *testing.T) {
	pylock := `lock-version = "1.0"

[[packages]]
name = "Cycler"
version = "0.12.1"
wheels = [{ url = "https://f/cycler-0.12.1-py3-none-any.whl", upload-time = 2023-10-07T05:32:16Z, size = 8321, hashes = { sha256 = "` + strings.Repeat("a", 64) + `" } }]

[[packages]]
name = "fonttools"
version = "4.69.1"
wheels = [
    { url = "https://f/fonttools-4.69.1-cp312-cp312-manylinux2014_x86_64.whl", size = 1, hashes = { sha256 = "` + strings.Repeat("b", 64) + `" } },
    { url = "https://f/fonttools-4.69.1-py3-none-any.whl", size = 2, hashes = { sha256 = "` + strings.Repeat("c", 64) + `" } },
]
`
	got, err := wheelsIn(pylock)
	if err != nil || len(got) != 2 || got[0].Name != "cycler" || got[1].SHA256 != strings.Repeat("b", 64) || got[1].File() != "fonttools-4.69.1-cp312-cp312-manylinux2014_x86_64.whl" {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := wheelsIn(pylock + "\n[[packages]]\nname = \"x\"\nversion = \"1\"\nsdist = { url = \"https://f/x-1.tar.gz\" }\n"); err == nil {
		t.Error("a package with no wheel")
	}
}

// resolved by uv, for the module's system and Python: what only the module's packages need is not fetched, and what depends on them
// goes with their versions
func TestWhatAModulesPythonLacks(t *testing.T) {
	if c, err := net.DialTimeout("tcp", "pypi.org:443", 3*time.Second); err != nil {
		t.Skip("no way to PyPI")
	} else {
		c.Close()
	}
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	asked := layer.WheelsAsked{Python: "3.12.13", Platform: "x86_64-manylinux_2_28", Pip: []string{"torch", "torchvision", "pyyaml"},
		Provided: map[string]string{"torch": "2.9.0+cu130", "numpy": "2.3.4"}}
	got, err := resolveWheels(asked, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, w := range got {
		names[w.Name] = w.Version
		if !strings.Contains(w.File(), "x86_64") && !strings.Contains(w.File(), "none-any") {
			t.Errorf("not for the module's system: %s", w.File())
		}
	}
	if _, ok := names["torch"]; ok || names["torchvision"] != "0.24.0" || names["pyyaml"] == "" || names["nvidia-cublas-cu12"] != "" {
		t.Errorf("%v", names)
	}
	asked.Pip = []string{"antlr4-python3-runtime==4.9.3"} // ( a source archive only )
	if _, err := resolveWheels(asked, os.Environ()); err == nil || !strings.Contains(err.Error(), "via = \"image\"") {
		t.Errorf("%v", err)
	}
}
