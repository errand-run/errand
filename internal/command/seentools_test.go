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

// the modules of a partition's nodes are seen as a run arrives, after those it loads first, until one of its nodes was seen to have
// some; not on a cluster that has none
func TestThePartitionsModulesAreSeenOnce(t *testing.T) {
	cuda := project.Module{Name: "cuda/12.8.0", Seen: true}
	offers := map[string]project.Offer{
		"jz":      {Modules: []project.Module{cuda}},
		"jz-h100": {Kind: "partition", Through: []string{"jz"}, ModulesFirst: []string{"arch/h100"}},
		"jzn*":    {Kind: "pattern", Through: []string{"jz-h100", "jz"}},
		"jz-cpu":  {Kind: "partition", Through: []string{"jz"}},
		"bare":    {},
		"lab":     {},
		"lab-cpu": {Kind: "partition", Through: []string{"lab"}},
	}
	s := &survey{doc: &project.Document{Offers: offers}}
	for place, want := range map[string][]string{"jz-h100": {"arch/h100"}, "jzn*": {"arch/h100"}, "jz-cpu": nil} {
		got := s.modulesToSee(place)
		if got == nil || !reflect.DeepEqual(got.First, want) {
			t.Errorf("%s: %+v, not %v", place, got, want)
		}
	}
	if got := s.modulesToSee("lab-cpu"); got != nil {
		t.Errorf("a cluster without modules: %+v", got)
	}
	if got := s.modulesToSee("bare"); got != nil {
		t.Errorf("no partition: %+v", got)
	}
	offers["jzn12"] = project.Offer{Through: []string{"jz-h100", "jz"}, Modules: []project.Module{{Name: "cuda/13.0.3", Seen: true}}}
	if got := s.modulesToSee("jz-h100"); got != nil {
		t.Errorf("seen on a node: %+v", got)
	}
	// those seen on the partition are its nodes', those seen on its front are not
	offers["jz-h100"] = project.Offer{Kind: "partition", Through: []string{"jz"}, Modules: []project.Module{{Name: "cuda/13.0.3", Seen: true}}}
	if got := s.modulesOf("jzn*"); len(got) != 1 || got[0].Name != "cuda/13.0.3" {
		t.Errorf("%+v", got)
	}
}
