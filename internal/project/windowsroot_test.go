package project

import "testing"

// a copy on a Windows is as deep as what goes with it asks: `../../loom` lands beside it as it is here
func TestTheCopyOnWindowsIsDeepEnough(t *testing.T) {
	for _, c := range []struct {
		also []string
		want string
	}{
		{nil, "E:/sdot-ffi"},
		{[]string{"../sviz"}, "E:/sdot-ffi"},
		{[]string{"../sviz", "../../loom"}, "E:/sdot-ffi/roues/sdot-ffi"},
	} {
		if got := copyRoot("E:/", "/tmp/w/roues/sdot-ffi", c.also); got != c.want {
			t.Errorf("%v: %s, not %s", c.also, got, c.want)
		}
	}
}
