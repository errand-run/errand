package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// places: the places of the project over there, by number ( ADR 0046 )
func (p *scene) places() []string {
	found, _ := filepath.Glob(filepath.Join(p.far, "cache", "*", "places", "*", "[0-9]*", filepath.Base(p.root)))
	sort.Slice(found, func(i, j int) bool {
		a, _ := strconv.Atoi(filepath.Base(filepath.Dir(found[i])))
		b, _ := strconv.Atoi(filepath.Base(filepath.Dir(found[j])))
		return a < b
	})
	return found
}

// there: the project's place over there that was pushed to last ( "" when there is none )
func (p *scene) there() string {
	best, at := "", -1.0
	for _, place := range p.places() {
		n := filepath.Dir(place)
		var m struct{ Pushed float64 }
		if data, err := os.ReadFile(n + ".json"); err == nil && json.Unmarshal(data, &m) == nil && m.Pushed > at {
			best, at = place, m.Pushed
		}
	}
	return best
}

// inPlace: whether a path over there is in one of the project's places
func (p *scene) inPlace(path string) bool {
	return strings.Contains(filepath.ToSlash(path), "/places/")
}
