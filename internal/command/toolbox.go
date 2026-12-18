package command

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/system"
)

// toolbox: the programs of the place of an environment, and what the project's lock says of them ( ADR 0057 ). Which version is
// taken is settled here, where the command is typed: with a lock, every machine then takes the same; without, each place keeps its
// own, in errand's store here, until `errand setup --update`
type toolbox struct {
	*survey
	env project.Env
}

// There: behind a scheduler, the nodes may not have what the machine that answers has: nothing is taken of them
func (b toolbox) There(finds []string) string {
	if scheduledOn(b.env) != nil {
		return ""
	}
	at := hostOf(b.env)
	key := fmt.Sprint(b.env.Place, at, finds)
	if said, ok := b.programs[key]; ok {
		return said
	}
	b.programs[key] = b.askProgram(at, finds)
	return b.programs[key]
}

func (b toolbox) askProgram(at *reach.HostSpec, finds []string) string {
	if at == nil || at.IsHere() { // ( found as whoever types would )
		return layer.ProgramVersion(finds, b.t.Environ)
	}
	l, err := reach.LinkTo(b.t, at)
	if err != nil {
		return ""
	}
	got, err := l.Ask(map[string]any{"op": "program", "words": finds})
	if err != nil { // ( an agent that does not know the question )
		return ""
	}
	said, _ := got["version"].(string)
	return said
}

// lockDir: where the versions taken are kept: the project's lock, else what errand keeps for this place
func (b toolbox) lockDir() string {
	if locks(b.doc) {
		return b.doc.Root
	}
	place := b.env.Place
	if place == "" {
		place = "here"
	}
	return filepath.Join(kit.VersionsKept(), keptName(b.doc.Root), place)
}

// keepRoot: the project's root written beside the versions it took here, for the agent's rounds ( Tidy )
func (b toolbox) keepRoot(at string) {
	if at != b.doc.Root {
		_ = os.WriteFile(filepath.Join(filepath.Dir(at), kit.VersionsRoot), []byte(b.doc.Root+"\n"), 0o644)
	}
}

// keptName: what a project's versions are kept under, here: its directory's name and what its path is
func keptName(root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Base(root) + "-" + hex.EncodeToString(sum[:])[:12]
}

// lock: the project's, then that of where the environment is declared, above it
func (b toolbox) Locked(key string) (layer.LockedTool, bool) {
	if b.update {
		return layer.LockedTool{}, false
	}
	above := b.env.Above
	if !locks(b.doc) {
		above = ""
	}
	for _, at := range []string{b.lockDir(), above} {
		if at == "" {
			continue
		}
		if lock, err := layer.ReadLock(at); err == nil {
			if t, ok := lock.Tools[key]; ok {
				return t, true
			}
		}
	}
	return layer.LockedTool{}, false
}

func (b toolbox) Installed(env, pkg string) string {
	lock, err := layer.ReadLock(b.lockDir())
	if err != nil || pkg == "" {
		return ""
	}
	return lock.VersionsOf("micromamba:" + env).Of(pkg)
}

func (b toolbox) Keep(key string, tool layer.LockedTool) {
	if b.looks {
		return
	}
	release, _, err := dirlock.Take(lockOfLock(b.doc), dirlock.Me(layer.LockName, ""), dirlock.How{Wait: time.Minute})
	if err == nil {
		defer release()
	}
	at := b.lockDir()
	lock, err := layer.ReadLock(at)
	if err == nil {
		lock.Tools[key] = tool
		lock.KeepTools(b.asked())
		if err = os.MkdirAll(at, 0o755); err == nil {
			err = lock.Write(at)
			b.keepRoot(at)
		}
	}
	if err != nil {
		b.t.Say("errand: " + layer.LockName + " could not be written: " + err.Error())
		return
	}
	if at == b.doc.Root {
		b.t.Say("  " + key + ": " + tool.Version + ", written into " + layer.LockName + " ( to commit )")
	}
}

// asked: what the environments of the project ask, as the lock calls it
func (b toolbox) asked() map[string]bool {
	out := map[string]bool{}
	for _, e := range append(b.doc.Bare(), b.env) {
		for _, key := range means.ToolKeys(e, b.doc.Root) {
			out[key] = true
		}
	}
	return out
}

// Resolve: what the site of a tool has: the newest version wanted, for every system at once. A command that only looks asks
// nobody: it is then not known which
func (b toolbox) Resolve(key, wants string, a project.Archive) (layer.LockedTool, error) {
	if b.looks {
		return layer.LockedTool{}, nil
	}
	var tool layer.LockedTool
	var err error
	if a.Index != "" {
		tool, err = b.fromIndex(wants, a)
	} else {
		tool, err = b.fromURL(key, wants, a)
	}
	if err != nil {
		return tool, fmt.Errorf("%s: %w", key, err)
	}
	b.Keep(key, tool)
	return tool, nil
}

// systems: those errand runs on, with the names a site has for them
func systems(a project.Archive, each func(name, system, arch string)) {
	called := func(names map[string]string, name string) string {
		if said, ok := names[name]; ok {
			return said
		}
		return name
	}
	for _, system := range []string{"linux", "macos", "windows"} {
		for _, arch := range []string{"arm64", "x86_64"} {
			each(system+"-"+arch, called(a.System, system), called(a.Arch, arch))
		}
	}
}

// indexed: a file of a version, as an index says it
type indexed struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

func (b toolbox) fromIndex(wants string, a project.Archive) (layer.LockedTool, error) {
	text, _, err := b.fetched(a.Index)
	if err != nil {
		return layer.LockedTool{}, err
	}
	var index map[string]struct {
		Files []indexed `json:"files"`
	}
	if err := json.Unmarshal(text, &index); err != nil {
		return layer.LockedTool{}, fmt.Errorf("%s is not an index of versions: %v", a.Index, err)
	}
	out := layer.LockedTool{Archives: map[string]layer.LockedArchive{}}
	for v := range index {
		before := strings.Contains(v, "-") && !strings.Contains(wants, "-") // ( a release to come is asked for by its name )
		if !before && layer.VersionMatches(v, wants) && (out.Version == "" || layer.CompareVersions(v, out.Version) > 0) {
			out.Version = v
		}
	}
	if out.Version == "" {
		return out, fmt.Errorf("no version %s in %s", wants, a.Index)
	}
	systems(a, func(name, system, arch string) {
		for _, f := range index[out.Version].Files {
			packed := strings.HasSuffix(f.URL, ".tar.gz") || strings.HasSuffix(f.URL, ".tar.xz")
			if packed && f.OS == system && f.Arch == arch && !strings.Contains(f.URL, "musl") {
				out.Archives[name] = layer.LockedArchive{URL: f.URL, SHA256: f.SHA256}
			}
		}
	})
	return out, nil
}

// fromURL: a site with no index: the version is the one asked, and the file of this place's system is read once for its hash
func (b toolbox) fromURL(key, wants string, a project.Archive) (layer.LockedTool, error) {
	out, known := b.Locked(key)
	out.Version = strings.TrimLeft(wants, "=")
	if out.Version == "" || strings.ContainsAny(out.Version, "<>,!") {
		return out, errors.New("its site has no index: the version is to be said exactly")
	}
	if !known || out.Archives == nil {
		out.Archives = map[string]layer.LockedArchive{}
	}
	f, err := b.facts(b.env)
	if err != nil {
		return out, err
	}
	systems(a, func(name, system, arch string) {
		if name != f.System+"-"+f.Arch {
			return
		}
		url := strings.NewReplacer("{version}", out.Version, "{system}", system, "{arch}", arch).Replace(a.URL)
		var sha string
		if _, sha, err = b.fetched(url); err == nil {
			out.Archives[name] = layer.LockedArchive{URL: url, SHA256: sha}
		}
	})
	return out, err
}

// fetched: a file of the internet, read here -> what it holds, and its hash
func (b toolbox) fetched(url string) ([]byte, string, error) {
	scratch := filepath.Join(system.Cache(), "tmp")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return nil, "", err
	}
	dir, err := os.MkdirTemp(scratch, "fetched-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	sha, err := download.FetchURL(url, dir, "file", "", b.t.Environ, nil)
	if err != nil {
		return nil, "", err
	}
	text, err := os.ReadFile(filepath.Join(dir, sha, "file"))
	return text, sha, err
}
