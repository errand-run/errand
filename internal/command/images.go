package command

import (
	"fmt"
	"strings"

	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
)

// imaging: what is said of images for the place of an environment: by the command, by the machine; and, for a machine one reaches,
// who makes them for it ( ADR 0057 )
func (s *survey) imaging(env project.Env, offer project.Offer) means.Imaging {
	out := means.Imaging{Command: s.via, Machine: offer.Via, Tool: offer.ImageTool}
	if hostOf(env) != nil {
		out.Builder = func(f means.Facts) (string, []project.Layer, error) { return s.builder(env.Place, f) }
	}
	return out
}

// builder: the first of one's machines, as they are declared, that makes images for a place of these facts: of its system and
// processor, with the internet and a program that builds images, and not one that says it makes none. Not the head of a cluster,
// where nothing is computed, nor the place itself
func (s *survey) builder(place string, f means.Facts) (string, []project.Layer, error) {
	var why []string
	for _, name := range s.doc.MachineOrder {
		offer, declared := s.doc.Offers[name]
		switch {
		case name == place:
			continue
		case declared && (len(offer.Nodes) > 0 || offer.Builds != nil && !*offer.Builds):
			continue
		}
		layers := s.doc.Machines[name]
		got, err := s.facts(project.Env{Place: name, Stack: layers})
		switch {
		case err != nil:
			why = append(why, name+": "+err.Error())
		case got.System != f.System || got.Arch != f.Arch:
			why = append(why, name+": "+got.System+" "+got.Arch)
		case !got.Internet:
			why = append(why, name+": no internet")
		case got.Images == "":
			why = append(why, name+": no apptainer")
		default:
			return name, layers, nil
		}
	}
	if len(why) == 0 {
		return "", nil, fmt.Errorf("no machine of yours makes images for %s: another one, %s %s with the internet and apptainer, would", place, f.System, f.Arch)
	}
	return "", nil, fmt.Errorf("no machine of yours makes images for %s ( %s %s ): %s", place, f.System, f.Arch, strings.Join(why, "; "))
}
