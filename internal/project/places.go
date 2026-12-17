package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// A place ( ADR 0046 ) is a directory `<places>/<project>/<n>/`, marked by a file at its top; the places of a project
// share what is in `<places>/<project>/shared/`.
const (
	PlaceMark   = ".errand-place"
	PlaceShared = "shared"
)

// SharedByPlaces: where a file that errand builds into the project is, when `root` is the project's path in a place: in
// what the places share, so that the one built from a place is the one every place has -- under the same path as from the
// place. A place of the machine the project is on has it in the project itself. false when `root` is in no place, or the file is outside it.
func SharedByPlaces(root, rel string) (string, bool) {
	at := filepath.Clean(root)
	for i := 0; i < 12; i++ {
		if st, err := os.Stat(filepath.Join(at, PlaceMark)); err == nil && st.Mode().IsRegular() {
			in, err := filepath.Rel(at, filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil || in == ".." || strings.HasPrefix(in, ".."+string(filepath.Separator)) {
				return "", false
			}
			if live := liveSaid(filepath.Join(at, PlaceMark)); live != "" {
				return filepath.Join(live, filepath.FromSlash(rel)), true
			}
			return filepath.Join(filepath.Dir(at), PlaceShared, "built", in), true
		}
		up := filepath.Dir(at)
		if up == at {
			break
		}
		at = up
	}
	return "", false
}

// LiveOf: the project that the places of this machine are laid from, when `root` is its path in one of them; "" otherwise
func LiveOf(root string) string {
	for at := filepath.Clean(root); ; at = filepath.Dir(at) {
		if live := liveSaid(filepath.Join(at, PlaceMark)); live != "" {
			return live
		}
		if at == filepath.Dir(at) {
			return ""
		}
	}
}

// liveSaid: the project a place's mark names
func liveSaid(mark string) string {
	var said struct {
		Live string `json:"live"`
	}
	if b, err := os.ReadFile(mark); err != nil || json.Unmarshal(b, &said) != nil {
		return ""
	}
	return said.Live
}
