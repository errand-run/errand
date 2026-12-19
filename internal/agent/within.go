package agent

import (
	"path/filepath"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

// An environment built inside an image one names ( `errand.add_image`, ADR 0057 ): its commands -- micromamba, uv, pip -- run in the
// image of the base and its setup, which sees errand's store at the same path. The environment is made where it would be without the
// image, with the same caches; what the image brings ( its glibc, its compilers ) is what it is made with.

// insideOf: the setting a layer of errand's is built in -- inside the image it says, when it says one
func (s setting) insideOf(l project.Layer) setting {
	base, ok := layer.Within(l)
	if !ok {
		return s
	}
	exe := base.String("exe")
	if exe == "" {
		exe = "apptainer"
	}
	var binds []string
	for _, dir := range []string{system.Cache(), system.ToolsCache(), s.root} { // the store, the caches of the tools, the project
		binds = append(binds, dir)
		if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
			binds = append(binds, real)
		}
	}
	s.within = []string{exe, "exec"}
	for _, b := range binds {
		s.within = append(s.within, "--bind", b)
	}
	s.within = append(s.within, layer.ImageOf(base, s.root))
	s.withinID = layer.Artefact{Layer: base}.Fingerprint(s.ctx())
	return s
}
