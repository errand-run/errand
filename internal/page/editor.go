// The editor the page opens a file in: `$ERRAND_EDITOR`, else `$VISUAL` or `$EDITOR` when it shows a window of its own --
// a server has no terminal to put one in --, else VS Code, else what else is there. The command is the person's, never
// what a run printed, and is started without a shell.

package page

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/errand-run/errand/internal/kit"
)

// editorsInATerminal: what cannot be opened from here
var editorsInATerminal = map[string]bool{"vim": true, "vi": true, "nvim": true, "view": true, "nano": true, "pico": true, "micro": true,
	"hx": true, "helix": true, "kak": true, "ed": true, "ex": true, "joe": true, "ne": true, "mcedit": true}

func inATerminal(words []string) bool {
	name := strings.TrimSuffix(filepath.Base(words[0]), ".exe")
	for _, w := range words[1:] {
		if (name == "emacs" || name == "emacsclient") && (w == "-nw" || w == "-t" || w == "--tty" || w == "--no-window-system") {
			return true
		}
	}
	return editorsInATerminal[name]
}

// atLine: the words that open `file` at a line and a column, as each editor wants them
func atLine(words []string, file string, line, col int) []string {
	name := strings.TrimSuffix(filepath.Base(words[0]), ".exe")
	words = append([]string{}, words...)
	said := false
	for i, w := range words { // the person wrote where they go
		if strings.Contains(w, "{file}") || strings.Contains(w, "{line}") || strings.Contains(w, "{col}") {
			said = true
			words[i] = strings.NewReplacer("{file}", file, "{line}", strconv.Itoa(max(line, 1)), "{col}", strconv.Itoa(max(col, 1))).Replace(w)
		}
	}
	if said {
		return words
	}
	if line <= 0 {
		return append(words, file)
	}
	l, c := strconv.Itoa(line), strconv.Itoa(max(col, 1))
	switch name {
	case "code", "code-insiders", "codium", "vscodium", "cursor", "windsurf":
		return append(words, "-g", file+":"+l+":"+c)
	case "zed", "zeditor", "subl", "sublime_text", "hx", "helix":
		return append(words, file+":"+l+":"+c)
	case "idea", "pycharm", "clion", "goland", "webstorm", "rustrover", "rider", "phpstorm":
		return append(words, "--line", l, "--column", c, file)
	case "mate":
		return append(words, "-l", l+":"+c, file)
	case "xed":
		return append(words, "-l", l, file)
	case "emacs", "emacsclient":
		return append(words, "+"+l+":"+c, file)
	case "gvim", "mvim", "gedit", "kate", "gnome-text-editor", "vim", "nvim", "vi", "nano":
		return append(words, "+"+l, file)
	}
	return append(words, file)
}

// editorArgv: the command that opens `file` at `line` ( 0: the file alone ), and what is to be said of the choice
func editorArgv(environ []string, look func(string) (string, bool), file string, line, col int) (argv []string, note string) {
	if words := strings.Fields(envOf(environ, "ERRAND_EDITOR")); len(words) > 0 {
		return atLine(words, file, line, col), ""
	}
	for _, name := range []string{"VISUAL", "EDITOR"} {
		words := strings.Fields(envOf(environ, name))
		if len(words) == 0 {
			continue
		}
		if inATerminal(words) {
			note = "$" + name + " is " + filepath.Base(words[0]) + ", which needs a terminal: set ERRAND_EDITOR to open it in one"
			continue
		}
		return atLine(words, file, line, col), ""
	}
	for _, e := range []string{"code", "cursor", "zed", "subl"} {
		if at, ok := look(e); ok {
			return atLine([]string{at}, file, line, col), note
		}
		if e == "code" && runtime.GOOS == "darwin" { // ( installed, its command never put on the PATH )
			home, _ := os.UserHomeDir()
			for _, apps := range []string{"/Applications", filepath.Join(home, "Applications")} {
				at := filepath.Join(apps, "Visual Studio Code.app", "Contents", "Resources", "app", "bin", "code")
				if _, err := os.Stat(at); err == nil {
					return atLine([]string{at}, file, line, col), note
				}
			}
		}
	}
	if runtime.GOOS == "darwin" {
		return []string{"open", "-t", file}, note
	}
	return []string{"xdg-open", file}, note
}

func envOf(environ []string, name string) string { v, _ := kit.EnvOf(environ, name); return v }

var editorNoted sync.Once

// openInEditor: started, not waited for -> what was done, in a few words
func openInEditor(file string, line, col int) (string, error) {
	// this server's surroundings depend on what started it: the person's are those of a login shell
	environ := kit.LoginEnviron()
	for _, name := range []string{"ERRAND_EDITOR", "VISUAL", "EDITOR"} { // ( one said to this very server wins )
		if v := os.Getenv(name); v != "" {
			environ = append(environ, name+"="+v)
		}
	}
	argv, note := editorArgv(environ, func(name string) (string, bool) {
		at, err := kit.LookIn(name, environ, "")
		return at, err == nil
	}, file, line, col)
	at, err := kit.LookIn(argv[0], environ, "")
	if err != nil {
		return "", err
	}
	cmd := &exec.Cmd{Path: at, Args: argv, Env: environ}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait() }()
	said := "opened " + filepath.Base(file)
	if line > 0 {
		said += ":" + strconv.Itoa(line)
	}
	said += " in " + strings.TrimSuffix(filepath.Base(argv[0]), ".exe")
	if note != "" {
		editorNoted.Do(func() { said += " ( " + note + " )" })
	}
	return said, nil
}
