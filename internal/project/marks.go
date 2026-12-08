package project

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MarkName: the file by which a directory says what it is ( ADR 0047 )
const MarkName = ".errand"

// markWords: what a `.errand` may say -- `local`, kept here ( an exclude ), or the kind of zone the directory is
var markWords = map[string]string{"local": "", "cache": "cache", "back": "back", "build": "build"}

// notWalked: directories never looked into for a `.errand` -- what is never pushed, and the trees of tools
var notWalked = map[string]bool{".git": true, "__pycache__": true, ".errand-work": true, ".errand-versions": true,
	"node_modules": true, ".venv": true, ".mypy_cache": true, ".pytest_cache": true}

// readMark: the word of a `.errand` file
func readMark(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	word, n := "", 0
	in := bufio.NewScanner(f)
	for in.Scan() {
		n++
		line := in.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if _, ok := markWords[line]; !ok {
			return "", fmt.Errorf("%s, line %d: %q is not a word of a .errand file ( local, cache, back or build, alone on its line )", path, n, line)
		}
		if word != "" {
			return "", fmt.Errorf("%s, line %d: one word only ( %s already said )", path, n, word)
		}
		word = line
	}
	if err := in.Err(); err != nil {
		return "", err
	}
	if word == "" {
		return "", fmt.Errorf("%s: says nothing ( local, cache, back or build )", path)
	}
	return word, nil
}

// excluded: whether the directory at `rel` ( from the root, `/`-separated ) is excluded already by one of `excludes`
func excluded(rel, name string, excludes []string) bool {
	for _, raw := range excludes {
		if strings.HasPrefix(raw, "/") {
			if ok, _ := filepath.Match(strings.Trim(raw, "/"), rel); ok {
				return true
			}
		} else if p := strings.Trim(raw, "/"); !strings.Contains(p, "/") {
			if ok, _ := filepath.Match(p, name); ok {
				return true
			}
		}
	}
	return false
}

// marks: the `.errand` files below the root, merged into what the document says -- an exclude for `local`, a zone
// otherwise. One at the root is not read: it speaks for the project above.
func (d *Document) marks() error {
	outputs := d.OutputsDir()
	if !filepath.IsAbs(outputs) {
		outputs = filepath.Join(d.Root, outputs)
	}
	type mark struct{ rel, word string }
	var found []mark
	err := filepath.WalkDir(d.Root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == d.Root {
				return err
			}
			return nil // ( a directory one cannot read says nothing )
		}
		if !e.IsDir() {
			return nil
		}
		if path == d.Root {
			return nil
		}
		rel, _ := filepath.Rel(d.Root, path)
		rel = filepath.ToSlash(rel)
		if notWalked[e.Name()] || path == outputs || excluded(rel, e.Name(), d.Settings.Exclude) {
			return filepath.SkipDir
		}
		if st, err := os.Lstat(filepath.Join(path, MarkName)); err != nil || !st.Mode().IsRegular() {
			return nil
		}
		word, err := readMark(filepath.Join(path, MarkName))
		if err != nil {
			return err
		}
		found = append(found, mark{rel, word})
		if word == "local" {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, m := range found {
		key := "/" + m.rel
		if m.word == "local" {
			d.Settings.Exclude = append(d.Settings.Exclude, key)
			continue
		}
		kind := markWords[m.word]
		if was, ok := d.Settings.Zones[key]; ok && was != kind {
			return fmt.Errorf("%s says %s, and errand.configure( zones = … ) says %s: one of them is to go", filepath.Join(d.Root, m.rel, MarkName), m.word, was)
		}
		if d.Settings.Zones == nil {
			d.Settings.Zones = map[string]string{}
		}
		d.Settings.Zones[key] = kind
	}
	return nil
}
