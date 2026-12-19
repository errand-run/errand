package command

import (
	"fmt"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
)

// imaging: what is said of images for the place of an environment: by the command, by the machine; and, for a machine one reaches,
// who makes them for it ( ADR 0057 )
func (s *survey) imaging(env project.Env, offer project.Offer) means.Imaging {
	out := means.Imaging{Command: s.via, Machine: offer.Via, Tool: offer.ImageTool, Named: s.doc.NamedImages}
	if hostOf(env) != nil {
		out.Builder = func(f means.Facts) (means.Builder, error) { return s.builder(env.Place, f) }
	}
	return out
}

// builder: the place itself when it makes images, else the first of one's machines, as they are declared, that makes images for a
// place of these facts: of its system and processor, with the internet and a program that builds images, and not one that says it
// makes none. Not a front, where nothing runs, nor a node behind a scheduler
func (s *survey) builder(place string, f means.Facts) (means.Builder, error) {
	var why []string
	order := append([]string{place}, slices.DeleteFunc(slices.Clone(s.doc.MachineOrder), func(n string) bool { return n == place })...)
	for _, name := range order {
		offer, declared := s.doc.Offers[name]
		if _, known := s.doc.Machines[name]; !known {
			continue
		}
		switch {
		case declared && (!offer.Runs() || offer.Kind != "" || offer.Builds != nil && !*offer.Builds):
			continue
		}
		layers := s.doc.Machines[name]
		if scheduledOn(project.Env{Stack: layers}) != nil { // ( a node behind a scheduler would be waited for )
			continue
		}
		got, err := s.facts(project.Env{Place: name, Stack: layers})
		switch {
		case err != nil:
			why = append(why, name+": "+err.Error())
		case got.System != f.System || got.Arch != f.Arch:
			why = append(why, name+": "+got.System+" "+got.Arch)
		case !got.Internet:
			why = append(why, name+": no internet")
		case got.Images == "":
			why = append(why, name+": no apptainer"+means.Installing(got, "apptainer"))
		case builds(offer, got) == project.BuildsNone:
			why = append(why, name+": its apptainer cannot build an image there ( no namespace of users, no sudo )")
		default:
			return means.Builder{Name: name, Reach: layers, Build: builds(offer, got)}, nil
		}
	}
	if len(why) == 0 {
		return means.Builder{}, fmt.Errorf("no machine of yours makes images for %s: another one, %s %s with the internet and apptainer, would", place, f.System, f.Arch)
	}
	return means.Builder{}, fmt.Errorf("no machine of yours makes images for %s ( %s %s ): %s", place, f.System, f.Arch, strings.Join(why, "; "))
}

// builds: how a machine's apptainer builds images: as said of it, else as seen
func builds(offer project.Offer, f means.Facts) string {
	if t := offer.ImageTool; t != nil && t.Build != "" {
		return t.Build
	}
	return f.ImageBuild()
}
