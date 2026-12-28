package filesync

import "testing"

func TestALongPushIsSaidBeforeItIsMade(t *testing.T) {
	entries := map[string]entry{"a": {size: 15e6}, "b": {size: 10e6}, "c": {size: 1e3}}
	for _, c := range []struct {
		send []string
		said string
	}{{[]string{"a", "b"}, "  ↑ pushing 2 files, 25 MB → box"}, {[]string{"a", "c"}, ""}} {
		said := ""
		if sayLongPush(c.send, entries, "box", func(s string) { said = s }); said != c.said {
			t.Errorf("%v: said %q", c.send, said)
		}
	}
}
