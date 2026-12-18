package command

import (
	"reflect"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// a node not seen yet takes the compilers seen on another node of its partition, not its other tools; one seen has its own
func TestANodeTakesThePartitionsCompilers(t *testing.T) {
	gxx := project.Installed{Kind: "Compiler", Name: "g++", Path: "/usr/bin/g++", Version: "14.2.0", Cpp: 26, C: 23}
	apptainer := project.Installed{Kind: "Apptainer", Path: "/usr/local/bin/apptainer", Version: "1.4.5"}
	own := project.Installed{Kind: "Compiler", Name: "g++", Path: "/opt/g++", Version: "15.1.0"}
	s := &survey{doc: &project.Document{Offers: map[string]project.Offer{
		"nodes":  {Kind: "partition", Through: []string{"front"}},
		"node14": {Through: []string{"nodes", "front"}, SeenTools: []project.Installed{apptainer, gxx}},
		"node18": {Through: []string{"nodes", "front"}},
		"node30": {Through: []string{"nodes", "front"}, SeenTools: []project.Installed{own}},
		"far1":   {Through: []string{"others", "front"}},
	}}}
	for place, want := range map[string][]project.Installed{"node18": {gxx}, "nodes": {gxx}, "node30": {own}, "far1": nil} {
		if got := s.seenTools(place); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, not %+v", place, got, want)
		}
	}
}
