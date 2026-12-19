package layer

import (
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// The image of a base one names ( `errand.add_image`, ADR 0057 ): the base, and its setup run as root, made by errand on the machine that
// makes the image of the environment. The environment is built inside it ( `within`, on the layer of errand's ), then put in an image
// made from it.

// isBase: whether an Apptainer layer is the image of a base one names
func isBase(l project.Layer) bool {
	_, ofEnvironment := environmentOf(l)
	return l.Type() == "Apptainer" && l.String("base") != "" && !ofEnvironment
}

// Within: the image of a base a layer of errand's is built inside, when it is one
func Within(l project.Layer) (project.Layer, bool) {
	if base, ok := l["within"].(map[string]any); ok {
		return project.Layer(base), true
	}
	if base, ok := l["within"].(project.Layer); ok {
		return base, true
	}
	return nil, false
}

// baseSteps: what makes the image of a base: its definition, its setup copied in and run as root, the build
func baseSteps(target string, l project.Layer, build func(out, from string) string) []string {
	def, setup := target+".def", target+".setup.sh"
	bootstrap, from := bootstrapOf(l.String("base"))
	lines := []string{"Bootstrap: " + bootstrap, "From: " + from}
	write := ""
	if script := l.String("setup"); script != "" {
		write = "printf '%s' " + Quote(script) + " > " + Quote(setup) + " && "
		lines = append(lines, "", "%files", "    "+setup+" /opt/errand/setup.sh", "", "%post",
			"    if command -v bash >/dev/null 2>&1; then bash -e /opt/errand/setup.sh; else sh -e /opt/errand/setup.sh; fi",
			"    rm -f /opt/errand/setup.sh")
	}
	return []string{"mkdir -p \"$( dirname " + Quote(target) + " )\" && " + write + "printf '%s\\n' " + sh(lines...) + " > " + Quote(def) +
		" && " + build(target, def) + " && rm -f " + Quote(def) + " " + Quote(setup)}
}

// bootstrapOf: how apptainer is told where a base is -- an image file of the machine, or a registry's ( `docker://`, or a bare name )
func bootstrapOf(base string) (string, string) {
	switch {
	case strings.HasPrefix(base, "/"):
		return "localimage", base
	case strings.Contains(base, "://"):
		scheme, rest, _ := strings.Cut(base, "://")
		return scheme, rest
	}
	return "docker", base
}
