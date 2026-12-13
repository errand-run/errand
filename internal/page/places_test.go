package page

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestALineIsFoundAgain(t *testing.T) {
	saw := Place{Line: 3, rows: []sourceRow{{2, "a := 1"}, {3, "print a + b"}, {4, "}"}}}
	for _, c := range []struct {
		now   string
		state string
		line  int
	}{
		{"x\na := 1\nprint a + b\n}", placeSame, 3},
		{"new\nnew\nx\na := 1\nprint a + b\n}", placeMoved, 5},
		{"a := 1\nprint a + b\n}", placeMoved, 2},
		{"x\nb := 2\nprint a + b\n}", placeSame, 3},               // only around it
		{"x\ny\nz\nw\nprint a + b", placeMoved, 5},                // the line alone
		{"print a + b\nq\nz\nw\nv\nprint a + b", placeChanged, 1}, // twice: which one? said unsure, the nearest
		{"x\na := 1\nprint a + c\n}", placeChanged, 3},
		{"x", placeChanged, 1},
	} {
		state, line := findAgain(strings.Split(c.now, "\n"), saw)
		if state != c.state || line != c.line {
			t.Errorf("%q: %s %d, want %s %d", c.now, state, line, c.state, c.line)
		}
	}
	if p, ok := readPlace(map[string]any{"at": "a/b.tl:21:7", "rows": []any{[]any{21.0, "\tx "}}}); !ok || p.Path != "a/b.tl" || p.Line != 21 || p.Col != 7 || p.rows[0].text != "    x" {
		t.Errorf("read: %+v", p)
	}
}

func TestOnlyTheProjectsFilesAreOpened(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	write := func(p, text string) {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "sub", "a.tl"), "one\ntwo\n")
	write(filepath.Join(out, "secret"), "two\n")
	_ = os.Symlink(filepath.Join(out, "secret"), filepath.Join(root, "sub", "link"))
	at := func(p string) Place { return Place{Path: p, Line: 2, rows: []sourceRow{{2, "two"}}} }
	here := ranIn{root: root, project: "/far/project", cwd: "sub", file: "sub/tool"}
	for _, c := range []struct {
		r     ranIn
		p     string
		state string
	}{
		{here, "a.tl", placeSame},
		{here, "/far/project/sub/a.tl", placeSame},
		{here, "/cache/errand/main/places/project-1a2b/3/sub/a.tl", placeSame},
		{ranIn{root: root, file: "sub/tool"}, "a.tl", placeSame}, // no directory said: that of what ran
		{here, "link", placeGone},
		{here, "../../" + filepath.Base(out) + "/secret", placeGone},
		{here, filepath.Join(out, "secret"), placeGone},
		{here, "not-there.tl", placeGone},
		{ranIn{}, "a.tl", placeGone},
	} {
		if got := c.r.find(at(c.p)); got.State != c.state {
			t.Errorf("%s: %+v, want %s", c.p, got, c.state)
		}
	}
}

func TestTheEditorIsThePersons(t *testing.T) {
	look := func(name string) (string, bool) { return "/bin/" + name, name == "code" }
	for _, c := range []struct {
		env        []string
		want, note string
	}{
		{nil, "/bin/code -g /f.tl:3:7", ""},
		{[]string{"EDITOR=zed --wait"}, "zed --wait /f.tl:3:7", ""},
		{[]string{"EDITOR=subl", "VISUAL=idea"}, "idea --line 3 --column 7 /f.tl", ""},
		{[]string{"EDITOR=vim"}, "/bin/code -g /f.tl:3:7", "$EDITOR is vim"},
		{[]string{"EDITOR=emacsclient -t"}, "/bin/code -g /f.tl:3:7", "needs a terminal"},
		{[]string{"ERRAND_EDITOR=kitty vim +{line} {file}", "EDITOR=code"}, "kitty vim +3 /f.tl", ""},
		{[]string{"ERRAND_EDITOR=code -r"}, "code -r -g /f.tl:3:7", ""},
	} {
		argv, note := editorArgv(c.env, look, "/f.tl", 3, 7)
		if strings.Join(argv, " ") != c.want || !strings.Contains(note, c.note) {
			t.Errorf("%v: %q ( %q ), want %q ( %q )", c.env, argv, note, c.want, c.note)
		}
	}
	if argv, _ := editorArgv(nil, look, "/f.tl", 0, 0); strings.Join(argv, " ") != "/bin/code /f.tl" {
		t.Errorf("no line: %q", argv)
	}
}
