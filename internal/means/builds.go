// What a project builds ( ADR 0057 ): an `errand.Build` taken on a place -- its own needs added to the environment, its sources
// said as addresses ( a git branch's commit taken once and kept, as a tool's version ), its recipe and what it is built with
// written in the layer, so that the layer names the build wherever it is read ( layer.BuildID ).

package means

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// builds: a build of the project, its needs taken with the rest
func (a *asks) builds(t project.Tool, at Place) error {
	b := t.Build
	for _, w := range b.With {
		lacks, err := at.lacks(w)
		if err != nil {
			return err
		}
		if lacks != "" {
			return ErrUnsuited{t.Said + ": " + w.Said + " needs " + lacks}
		}
		if err := a.take(w, at); err != nil {
			return err
		}
	}
	l := project.Layer{"type": "Build", "name": b.Name, "variable": b.Variable}
	var sources []any
	for _, at2 := range append([]string{""}, sortedKeys(b.Also)...) {
		s := b.Sources
		if at2 != "" {
			s = b.Also[at2]
		}
		said, err := sourceOf(s, at)
		if err != nil {
			return fmt.Errorf("%s: %w", t.Said, err)
		}
		said["at"] = at2
		sources = append(sources, said)
	}
	l["sources"] = sources
	if b.Run != nil {
		run, recipe, err := recipeOf(b.Run, at.Root)
		if err != nil {
			return fmt.Errorf("%s: %w", t.Said, err)
		}
		l["run"], l["recipe"] = run, recipe
	}
	if b.Native {
		cpu, err := processorOf(at)
		if err != nil {
			return err
		}
		l["native"], l["cpu"] = true, cpu
	}
	a.built = append(a.built, l)
	return nil
}

// sourceOf: where sources are, as the layer says it
func sourceOf(s project.Source, at Place) (map[string]any, error) {
	switch {
	case s.Git != "":
		commit := s.Commit
		if commit == "" && at.Tools != nil {
			var err error
			if commit, err = at.Tools.Commit(s); err != nil {
				return nil, err
			}
		}
		if commit == "" { // ( a command that only looks )
			return map[string]any{"address": "git+" + s.Git}, nil
		}
		return map[string]any{"address": download.GitAddress(s.Git, commit, s.Submodules)}, nil
	case s.Archive != "":
		return map[string]any{"address": s.Archive, "sha256": s.SHA256}, nil
	case s.Path != "":
		clean := path.Clean(s.Path)
		if path.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			return nil, fmt.Errorf("sources = %q: a directory of the project, from its root", s.Path)
		}
		return map[string]any{"path": clean, "files": treeHash(filepath.Join(at.Root, filepath.FromSlash(clean)))}, nil
	}
	return nil, fmt.Errorf("no sources")
}

// recipeOf: the command of a recipe, there, and what it is: a script of the project is named by its contents
func recipeOf(run any, root string) ([]any, string, error) {
	switch r := run.(type) {
	case string:
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r)))
		if err != nil && root != "" {
			return nil, "", fmt.Errorf("run = %q: a script of the project ( %v )", r, err)
		}
		sum := sha256.Sum256(text)
		return []any{path.Join("{root}", path.Clean(r))}, hex.EncodeToString(sum[:])[:16], nil
	case []any:
		b, _ := json.Marshal(r)
		sum := sha256.Sum256(b)
		return r, hex.EncodeToString(sum[:])[:16], nil
	}
	return nil, "", fmt.Errorf("run: a script of the project, or a command as a list of words")
}

// processorOf: what a build for the processor it is built on is built for: its architecture and the instructions it has
func processorOf(at Place) (string, error) {
	if at.Facts == nil {
		return "", nil
	}
	f, err := at.Facts()
	if err != nil {
		return "", err
	}
	flags := append([]string{}, f.Flags...)
	sort.Strings(flags)
	return strings.TrimSpace(f.Arch + " " + strings.Join(flags, " ")), nil
}

// treeHash: what a directory of sources is, by the names, sizes and dates of its files
func treeHash(dir string) string {
	h := sha256.New()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if info, err := d.Info(); err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			fmt.Fprintf(h, "%s\x00%d\x00%d\x00", filepath.ToSlash(rel), info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func sortedKeys(m map[string]project.Source) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// withBuilds: the builds after the layers of the environment, each told what those are -- what it is built with is part of it
func withBuilds(stack, built []project.Layer) []project.Layer {
	if len(built) == 0 {
		return stack
	}
	var within []project.Layer
	for _, l := range stack {
		if l.Type() != "Ssh" && l.Type() != "Slurm" && l.Type() != "Store" && l.Type() != "StoreDir" && !layer.IsContainer(l) {
			within = append(within, l)
		}
	}
	b, _ := json.Marshal(within)
	sum := sha256.Sum256(b)
	env := hex.EncodeToString(sum[:])[:16]
	out := append([]project.Layer{}, stack...)
	for _, l := range built {
		l["env"] = env
		out = append(out, l)
	}
	return out
}

// GitKey: what the lock calls the commit a branch or a tag of a repository was taken at
func GitKey(s project.Source) string {
	ref := s.Branch
	if s.Tag != "" {
		ref = "tag " + s.Tag
	}
	return strings.TrimSpace("git " + s.Git + " " + ref)
}

// buildKeys: the commits a build's sources are kept at
func buildKeys(b project.BuildSaid) []string {
	var out []string
	for _, s := range append([]project.Source{b.Sources}, func() []project.Source {
		var also []project.Source
		for _, k := range sortedKeys(b.Also) {
			also = append(also, b.Also[k])
		}
		return also
	}()...) {
		if s.Git != "" && s.Commit == "" {
			out = append(out, GitKey(s))
		}
	}
	return out
}
