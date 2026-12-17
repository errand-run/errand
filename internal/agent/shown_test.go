package agent

import "testing"

func TestThePlaceIsSaidAsTheProject(t *testing.T) {
	const from, to = "/cache/places/p-12/3/", "/home/me/"
	say := func(chunks ...string) string {
		s, out := []*shown{{from: []byte(from), to: []byte(to)}}, ""
		for i, c := range chunks {
			out += string(passed(s, []byte(c), i == len(chunks)-1))
		}
		return out
	}
	for _, c := range []struct {
		chunks []string
		want   string
	}{
		{[]string{"File \"/cache/places/p-12/3/p/a.py\", line 2\n"}, "File \"/home/me/p/a.py\", line 2\n"},
		{[]string{"at /cache/pla", "ces/p-12/3/p/a.py"}, "at /home/me/p/a.py"},
		{[]string{"at /cache/pla", "in"}, "at /cache/plain"},
		{[]string{"ends /cache/pla"}, "ends /cache/pla"},
		{[]string{"a\x00", "/cache/places/p-12/3/p"}, "a\x00/cache/places/p-12/3/p"},
		{[]string{"/cache/places/p-12/31/p"}, "/cache/places/p-12/31/p"},
	} {
		if got := say(c.chunks...); got != c.want {
			t.Errorf("%q: %q, not %q", c.chunks, got, c.want)
		}
	}
	s := []*shown{{from: []byte(from), to: []byte(to)}}
	if got := string(passed(s, []byte("path: /"), false)); got != "path: /" {
		t.Errorf("a prompt is held back: %q", got)
	}
}
