package filesync

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// samePairs: files of two sides found to have the same contents under two dates, by their key -- believed as long as neither
// side's size and date move
type samePairs struct {
	path  string // "": remembered nowhere
	found map[string]samePair
	moved bool
}

type samePair struct {
	Size  int64 `json:"size"`
	Here  int64 `json:"here"` // the date of each, in ns
	There int64 `json:"there"`
}

func loadSamePairs(path string) *samePairs {
	s := &samePairs{path: path, found: map[string]samePair{}}
	if data, err := os.ReadFile(path); path != "" && err == nil {
		if json.Unmarshal(data, &s.found) != nil || s.found == nil {
			s.found = map[string]samePair{}
		}
	}
	return s
}

func (s *samePairs) has(key string, here, there entry) bool {
	return s != nil && s.found[key] == samePair{here.size, here.mtimeNs, there.mtimeNs} && here.size == there.size
}

func (s *samePairs) add(key string, here, there entry) {
	if s != nil {
		s.found[key], s.moved = samePair{here.size, here.mtimeNs, there.mtimeNs}, true
	}
}

func (s *samePairs) save() {
	if s.path != "" && s.moved && os.MkdirAll(filepath.Dir(s.path), 0o755) == nil {
		_ = writeJSONWhole(s.path, s.found)
	}
}
