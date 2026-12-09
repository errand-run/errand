package filesync

// What `@errand.memo` keeps ( ADR 0015 ), between two machines: a cache zone never replaces a file, but a memo that both
// sides computed before either had the other's ( a GPU, threads: other bytes ) would then stay two for good, and two
// machines would compare their results to two references. So, of a memo only: the one computed first wins, on both
// sides -- by the date of its `meta.json`, which every copy keeps. The other is moved into the zone's `.errand-work`,
// which no sync carries ( Hugo, 2026-12-08, after `bench_1d.reference_w2` differed between the Mac and lmo ).

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// memoDir: `…/memo/<function>/<key>/<file>` of the cache zone every project has ( memos.py: ZONE, SUB )
var memoDir = regexp.MustCompile(`^((?:.*/)?errand-cache/memo/[^/]+/[^/]+)/[^/]+$`)

// memoOf: the directory of the memo a key is in, "" when it is in none ( `.errand-work` is not a memo )
func memoOf(key string) string {
	m := memoDir.FindStringSubmatch(key)
	if m == nil || strings.Contains(m[1], "/memo/.errand-work") {
		return ""
	}
	return m[1]
}

// memoMeta: what says when a memo was computed
func memoMeta(dir string) string { return dir + "/meta.json" }

// computedAt: when a file was made where it was first made -- a copy keeps that date, or says it ( `from` )
func computedAt(e entry) int64 {
	if e.from != 0 {
		return e.from
	}
	return e.mtimeNs
}

// memoMargin: two dates closer than this say nothing of which came first ( the clocks of two machines, a disk that
// keeps its dates to the second )
const memoMargin = int64(2 * time.Second)

// firstOf: whether the memo computed at `a` came before the one computed at `b`
func firstOf(a, b int64) bool { return a > 0 && b > 0 && b-a > memoMargin }

// memoConflicts: of the conflicts of a sync, the memos ( their directories ), and the conflicts that are not of one
func memoConflicts(conflicts [][2]string) (map[string]bool, [][2]string) {
	dirs, rest := map[string]bool{}, [][2]string{}
	for _, c := range conflicts {
		if d := memoOf(c[0]); d != "" {
			dirs[d] = true
		} else {
			rest = append(rest, c)
		}
	}
	return dirs, rest
}

// memoReplaced: where a memo that lost is moved, under `root`: the memo zone's `.errand-work`, never synced
func memoReplaced(root, dir string) string {
	i := strings.Index(dir, "errand-cache/memo/")
	zone, rel := dir[:i+len("errand-cache/memo")], dir[i+len("errand-cache/memo/"):]
	return filepath.Join(root, filepath.FromSlash(path.Join(zone, ".errand-work", "replaced", time.Now().Format("2006-01-02_15h04m05"), rel)))
}

// setMemoAside: a memo that lost, its directory at `from`, moved whole to `to` -> whether it was
func setMemoAside(from, to string) bool {
	if _, err := os.Lstat(from); err != nil {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return false
	}
	return os.Rename(from, to) == nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
