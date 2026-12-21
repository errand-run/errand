package means

import (
	"errors"
	"fmt"
	"slices"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// An environment in an image errand makes ( ADR 0057 ): the environment errand would build on the place, built by another of one's
// machines and carried there in one file -- where the place has no internet and runs images, or where it is said. What the project
// works on ( `develop`, the checkouts ) is not in it: it comes with the project, as everywhere.

// Imaging: what a place says of images, besides what it shows
type Imaging struct {
	Command, Machine string             // "image", "direct", as the command and the machine say it; "": as errand finds
	Tool             *project.ImageTool // how it runs them, where that cannot be seen
	Named            map[string]project.Image // the images one names ( `errand.add_image` ), which `via` may name
	// Builder: the first of one's machines that can make an image a place of these facts runs
	Builder func(for_ Facts) (Builder, error)
}

// Builder: a machine that makes images for others
type Builder struct {
	Name  string
	Reach []project.Layer // the layers that lead there
	Build string          // how its apptainer builds them: fakeroot, sudo
}

// inImage: whether an environment goes to the place in an image -- said by the command, the environment or the machine, else where the
// place has no internet and runs images -- and the image one names it goes in ( "": errand's own )
func inImage(said string, at Place) (bool, string, error) {
	if at.Images.Command != "" {
		said = at.Images.Command
	} else if said == "" {
		said = at.Images.Machine
	}
	if said == "direct" {
		return false, "", nil
	}
	if said != "" && said != "image" {
		return namedImage(said, at)
	}
	if said == "image" || at.Images.Builder != nil && at.Facts != nil { // ( only a place another can make images for is looked at )
		f, err := at.Facts()
		if err != nil {
			return false, "", err
		}
		runs := f.Images != "" || at.Images.Tool != nil
		if said == "image" {
			if f.System != "linux" || !runs {
				return false, "", fmt.Errorf("an image is asked for, and the place does not run images ( %s; `tools = [ errand.Singularity( … ) ]` says how it does )", f.Short())
			}
			return true, "", nil
		}
		return f.System == "linux" && !f.Internet && runs && at.Images.Builder != nil, "", nil
	}
	return false, "", nil
}

// namedImage: an image one names, where the place runs images of its processor -- none is emulated
func namedImage(name string, at Place) (bool, string, error) {
	image, ok := at.Images.Named[name]
	if !ok {
		return false, "", fmt.Errorf("via %s: no such image ( `errand.add_image( %q, base = … )` declares it; `image` is errand's own, `direct` none )", name, name)
	}
	if at.Facts == nil {
		return true, name, nil
	}
	f, err := at.Facts()
	if err != nil {
		return false, "", err
	}
	switch {
	case f.System != "linux" || f.Images == "" && at.Images.Tool == nil:
		return false, "", ErrUnsuited{fmt.Sprintf("the image %s goes where images run ( %s )", name, f.Short())}
	case image.Arch != "" && image.Arch != f.Arch:
		return false, "", ErrUnsuited{fmt.Sprintf("the image %s is for %s, and the place is %s", name, image.Arch, f.Arch)}
	}
	return true, name, nil
}

// Carried: an environment errand builds, put in an image -- its layer of errand's becomes the image, built where the place's builder
// is, and what is found in it; the place's module of the image tool is loaded before its scheduler, which only the login node has
func Carried(name string, e project.Env, at Place) (project.Env, error) {
	i := slices.IndexFunc(e.Stack, layer.StoreOwned)
	if i < 0 {
		return e, errors.New("an image holds an environment errand builds: this one has none")
	}
	f, err := at.Facts()
	if err != nil {
		return e, err
	}
	if at.Images.Builder == nil {
		return e, errors.New("an image is made by one of one's machines for another reached by ssh: here, nothing makes it")
	}
	builder, err := at.Images.Builder(f)
	if err != nil {
		return e, err
	}
	baked, inside, err := baked(e.Stack[i], at.Root)
	if err != nil {
		return e, err
	}
	tool := project.ImageTool{Program: f.Images}
	if at.Images.Tool != nil {
		tool = *at.Images.Tool
	}
	if tool.Program == "" {
		tool.Program = "apptainer"
	}
	image := project.Layer{"type": "Apptainer", "name": name, "environment": map[string]any(baked), "exe": tool.Program, "builder": builder.Name}
	if e.Image != "" { // a base one names: made first, the environment built inside it, the image made from it
		base := baseLayer(e.Image, at.Images.Named[e.Image], tool.Program, builder.Build)
		image["base_image"], baked["within"] = map[string]any(base), map[string]any(base)
		image["environment"] = map[string]any(baked)
	}
	image["build_on"] = layersAsData(append(append([]project.Layer{}, builder.Reach...), baked))
	if builder.Build == project.BuildsSudo {
		image["build"] = builder.Build
	}
	if e.UsesCard {
		image["flags"] = []any{"--nv"}
	}
	if tool.Install != "" {
		image["install"], image["run_in"] = tool.Install, tool.RunFrom
		if tool.Module != "" {
			image["module"] = tool.Module
		}
	}
	stack := append(append(append([]project.Layer{}, e.Stack[:i]...), image, inside), e.Stack[i+1:]...)
	if tool.Module != "" {
		at := slices.IndexFunc(stack, func(l project.Layer) bool { return l.Type() == "Slurm" || l.Type() == "Apptainer" })
		stack = slices.Insert(stack, at, project.Layer{"type": "ModuleLoad", "names": []any{tool.Module}})
	}
	e.Stack = stack
	return e, nil
}

// baked: a layer of errand's as an image holds it -- conda's, which brings its own Python, without what the project works on -- and
// what finds it there
func baked(l project.Layer, root string) (project.Layer, project.Layer, error) {
	out := project.Layer{}
	for k, v := range l {
		if k != "develop" {
			out[k] = v
		}
	}
	out["type"] = "Micromamba"
	if _, works := l["develop"]; works { // what it works on is not fetched under its name: what it needs is, in the image
		d, err := layer.DeclarationOf(project.Layer{"type": "Micromamba", "pip": l["pip"], "develop": l["develop"]}, root)
		if err != nil {
			return out, nil, err
		}
		out["pip"] = anys(d.Pip)
	}
	inside := project.Layer{"type": "Prefix", "path": layer.ImageEnv}
	for _, k := range []string{"programs", "develop"} {
		if v, ok := l[k]; ok {
			inside[k] = v
		}
	}
	return out, inside, nil
}

// baseLayer: the image of a base one names, as errand makes it on the machine that makes images
func baseLayer(name string, image project.Image, exe, build string) project.Layer {
	l := project.Layer{"type": "Apptainer", "name": name, "base": image.Base, "exe": exe}
	if image.Setup != "" {
		l["setup"] = image.Setup
	}
	if build == project.BuildsSudo {
		l["build"] = build
	}
	return l
}

func layersAsData(stack []project.Layer) []any {
	out := make([]any, len(stack))
	for i, l := range stack {
		out[i] = map[string]any(l)
	}
	return out
}
