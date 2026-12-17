// What a language's own site has ready to be unpacked ( ADR 0057 ): an `Archive` layer is one of them, named by its hash, kept in
// the store and never changed, and its programs are the first of the PATH. A `Prepare` layer is what the language's own tool
// installs of what the project says: it wraps nothing, it is done before a run.

package layer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

// ArchiveID: what names an archive in the store; "" when it is not known yet which one it is
func ArchiveID(l project.Layer) string {
	if sha := l.String("sha256"); len(sha) >= 16 {
		return strings.ToLower(sha)[:16]
	}
	return ""
}

// ArchivePrefix: where it is unpacked on this machine
func ArchivePrefix(l project.Layer) string {
	return filepath.Join(MambaStore(), "archive", ArchiveID(l))
}

func archiveName(l project.Layer) string {
	return strings.TrimSpace(l.String("name") + " " + l.String("version"))
}

// programsIn: the directory of the programs of an archive: its `bin`, under the one directory most are packed in
func programsIn(prefix string) string {
	var dirs []string
	entries, _ := os.ReadDir(prefix)
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(prefix, e.Name()))
		}
	}
	if len(dirs) == 1 && filepath.Base(dirs[0]) != "bin" {
		prefix = dirs[0]
	}
	if bin := filepath.Join(prefix, "bin"); isDir(bin) {
		return bin
	}
	return prefix
}

func wrapArchive(l project.Layer, c Command, ctx Context) (Command, error) {
	prefix := ArchivePrefix(l)
	if ArchiveID(l) == "" || !isDir(prefix) {
		return c, ErrDeclared(archiveName(l) + " is not on this machine: `errand setup` fetches it ( a run does, unless --no-setup )")
	}
	bin := programsIn(prefix)
	env := map[string]string{}
	for k, v := range c.Env {
		env[k] = v
	}
	path, said := env["PATH"]
	if !said {
		path = ctx.getenv("PATH")
	}
	env["PATH"] = bin + string(os.PathListSeparator) + path
	argv := append([]string{}, c.Argv...)
	if len(argv) > 0 && !strings.ContainsAny(argv[0], `/\`) { // ( whoever starts it looks in the PATH it has itself )
		if at, err := exec.LookPath(filepath.Join(bin, argv[0])); err == nil {
			argv[0] = at
		}
	}
	return Command{argv, env}, nil
}

// valueIn: a variable's value where it is set: `{root}` is the project's there, `{caches}` where the tools errand runs keep their
// caches; a list is a path, as this system writes one
func valueIn(v any, ctx Context) string {
	if list, ok := v.([]any); ok {
		parts := make([]string, len(list))
		for i, x := range list {
			parts[i] = valueIn(x, ctx)
		}
		return strings.Join(parts, string(os.PathListSeparator))
	}
	return placed(v, ctx)
}

func placed(v any, ctx Context) string {
	return strings.NewReplacer("{root}", ctx.Root, "{caches}", system.ToolsCache()).Replace(fmt.Sprint(v))
}

// PrepareCommand: what a `Prepare` layer runs, there
func PrepareCommand(l project.Layer, ctx Context) Command {
	argv := l.Strings("command")
	for i, w := range argv {
		argv[i] = placed(w, ctx)
	}
	return Command{Argv: argv, Env: map[string]string{}}
}
