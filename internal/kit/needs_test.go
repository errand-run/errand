package kit

import "testing"

func TestAsManyCardsAsThereAre(t *testing.T) {
	for _, c := range []struct {
		asked     string
		has, want int
		fails     bool
	}{{"0-2", 0, 0, false}, {"0-2", 1, 1, false}, {"1-4", 8, 4, false}, {"2-4", 1, 0, true}} {
		least, most, err := GPURange(c.asked)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := CardsOf(least, most, c.has); n != c.want || (err != nil) != c.fails {
			t.Errorf("%s of %d: %d %v", c.asked, c.has, n, err)
		}
	}
	for _, bad := range []string{"2-1", "-1", "many"} {
		if _, _, err := GPURange(bad); err == nil {
			t.Errorf("%q is read", bad)
		}
	}
}
