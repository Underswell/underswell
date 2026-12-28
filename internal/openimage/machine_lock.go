package openimage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The machines' lock: the removal of a machine and the command that publishes a project of one take turns. It is a
// container of this one name, which the daemon gives to one holder; a holder that died loses it when the sleep ends.
const (
	lockName = "uw-machines-lock"
	lockLife = "900"
)

// How long a holder is waited for, and how often it is asked.
var lockWait, lockRetry = time.Minute, 200 * time.Millisecond

// Hold takes the machines' lock with a container of image; release gives it back.
func (d Docker) Hold(ctx context.Context, image string) (release func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	label := "uw.open.lock=" + strconv.FormatInt(time.Now().UnixNano(), 36)
	var left error
	for {
		id, err := d.run(ctx, nil, "run", "--detach", "--rm", "--network=none", "--label="+label, "--name="+lockName, "--entrypoint=sleep", image, lockLife)
		if err == nil {
			return func() {
				after, done := cleanup(ctx)
				defer done()
				d.Remove(after, strings.TrimSpace(id))
			}, nil
		}
		// A client that was ended between the create and the start leaves a container that never ends: by this
		// call's own label, so that another holder's stays.
		if ctx.Err() != nil {
			after, done := cleanup(ctx)
			made, listed := d.run(after, nil, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label="+label)
			left = listed
			for _, id := range strings.Fields(made) {
				left = errors.Join(left, d.Remove(after, id))
			}
			done()
		}
		if !NameTaken(err) && ctx.Err() == nil { // else the wait ran out in the middle of a try
			return nil, fmt.Errorf("the machines' lock: %w", err)
		}
		select {
		case <-ctx.Done():
			err := errors.New("another change of the machines is running: try again")
			if left != nil {
				err = fmt.Errorf("%w; the machines' lock may be left: %w", err, left)
			}
			return nil, err
		case <-time.After(lockRetry):
		}
	}
}
