package filesync

import (
	"path/filepath"
	"testing"
)

func TestSamePairsAreBelievedUntilOneMoves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync", "box.same.json")
	here, there := entry{kind: "f", size: 3, mtimeNs: 10}, entry{kind: "f", size: 3, mtimeNs: 20}
	s := loadSamePairs(path)
	if s.has("a", here, there) {
		t.Error("believed before it was compared")
	}
	s.add("a", here, there)
	s.save()
	s = loadSamePairs(path)
	if !s.has("a", here, there) {
		t.Error("forgotten")
	}
	moved := there
	moved.mtimeNs = 21
	if s.has("a", here, moved) || s.has("b", here, there) {
		t.Error("believed of a file that changed, or of another")
	}
	var none *samePairs
	none.add("a", here, there)
	if none.has("a", here, there) {
		t.Error("nothing is remembered by none")
	}
}
