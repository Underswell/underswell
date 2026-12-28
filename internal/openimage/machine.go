package openimage

import (
	"context"
	"encoding/csv"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// mountOf is a read-only bind of one file; with --mount a missing file is an error, and no folder is made for it.
func mountOf(source, target string) string {
	var out strings.Builder
	w := csv.NewWriter(&out)
	w.Write([]string{"type=bind", "source=" + source, "target=" + target, "readonly"})
	w.Flush()
	return "--mount=" + strings.TrimSuffix(out.String(), "\n")
}

// Enter visits the machine from a container of the helper image, which must be there. It saves nothing.
func (d Docker) Enter(ctx context.Context, a Ask) Entered {
	user, host, port := SplitAddress(a.Address)
	if err := CheckOn(a.Address); err != nil || strings.HasPrefix(user, "-") || strings.HasPrefix(host, "-") || !filepath.IsAbs(a.Key) {
		return Entered{Err: errors.New("the address or the key file's path cannot be used")}
	}
	lists := []string{"", "", ""}
	if a.Full {
		lists = []string{linuxFound, macFound, winCommand()}
	} else {
		for i, l := range []string{linuxHead + linuxVersion, macHead + macVersion} {
			lists[i] = l + "echo " + foundEnd + "\n"
		}
		lists[2] = winVersionCommand()
	}
	label := "uw.open.look=" + strconv.FormatInt(time.Now().UnixNano(), 36)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := append([]string{"run", "--rm", "--label=" + label, "--user=0:0", mountOf(a.Key, "/uw/key"),
		"--entrypoint=timeout", d.helper(), "90", "sh", "-c", enterScript, "sh", user, host, a.Want}, lists...)
	if port != "" { // without one the helper is run with the words that it always had
		args = append(args, port)
	}
	out, err := d.most(64<<10).run(ctx, nil, args...)
	var left error
	if err != nil { // only what has this run's label is removed
		after, done := cleanup(ctx)
		defer done()
		made, listed := d.run(after, nil, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label="+label)
		left = listed
		for _, id := range strings.Fields(made) {
			left = errors.Join(left, d.Remove(after, id))
		}
	}
	r := readEntered(out, err)
	r.Left = left // Docker's words alone: the key is a file that no command prints
	return r
}
