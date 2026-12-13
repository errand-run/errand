package page

import (
	"strings"
	"testing"
)

// The page reads chan ( ADR 0051 ): the library's JavaScript is in it, once, in place of its marker, and the page calls it.
func TestThePageCarriesChan(t *testing.T) {
	if strings.Contains(pageHTML, "/*chan.cjs*/") {
		t.Error("the marker is still there: chan.cjs was not put in the page")
	}
	if strings.Count(pageHTML, "var chan = (function") != 1 {
		t.Error("chan.cjs is not in the page exactly once")
	}
	if !strings.Contains(pageHTML, "chan.renderRecords(") {
		t.Error("the page does not read chan")
	}
	if !strings.Contains(pageSource, "/*chan.cjs*/") {
		t.Error("the page has no place for chan.cjs")
	}
}
