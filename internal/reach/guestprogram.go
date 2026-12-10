package reach

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
)

// guestProgram: the program of a machine errand boots is given to that machine's agent by the agent, which is the errand that
// was sent there -- one program of its system only. Its own programs of other systems are those this errand was built with:
// the one of the guest is sent beside it ( `<cache>/bin/share/errand`, where the agent looks ), once for each build.
func (h HostSpec) guestProgram(goos, arch string) error {
	if h.Windows {
		return nil // ( a machine that is itself a guest: its agent is not asked for another system's )
	}
	info := h.known()
	if info == nil {
		var err error
		if info, err = h.probe(); err != nil {
			return err
		}
	}
	local, err := h.programFor(goos, arch)
	if err != nil {
		return err
	}
	sum, err := kit.HashOfFile(local)
	if err != nil {
		return err
	}
	dir, name := info.Cache+"/bin/share/errand", "errand-"+goos+"-"+arch
	if goos == "windows" {
		name += ".exe"
	}
	q := layer.Quote
	have := h.command(append(h.argv(), "sh -c "+q("[ \"$(cat "+q(dir+"/"+name+".sum")+" 2>/dev/null)\" = "+q(sum)+" ]")))
	if have.Run() == nil {
		return nil
	}
	data, err := os.ReadFile(local)
	if err != nil {
		return err
	}
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	_, _ = z.Write(data)
	_ = z.Close()
	h.said("  errand: sending its program for %s/%s to %s ( %.1f MB )", goos, arch, h.Host, float64(packed.Len())/1e6)
	f := q(dir + "/" + name)
	script := "mkdir -p " + q(dir) + " && gzip -dc > " + f + ".$$ && chmod 755 " + f + ".$$ && mv " + f + ".$$ " + f +
		" && printf %s " + q(sum) + " > " + q(dir+"/"+name+".sum")
	cmd := h.command(append(h.argv(), "sh -c "+q(script)))
	cmd.Stdin = &packed
	if said, err := cmd.CombinedOutput(); err != nil {
		if why := h.whyNot(cmd.ProcessState.ExitCode(), string(said)); why != "" {
			return fmt.Errorf("%s", why)
		}
		return fmt.Errorf("errand's program for %s/%s could not be written on %s, in %s: %s", goos, arch, h.Host, dir, kit.EndOf(string(said), 400))
	}
	return nil
}
