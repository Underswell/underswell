package deliver

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
)

// bring copies the objects of tip that the folder lacks, the way the recipe's block 5 fills the
// volume: pack-objects on the volume, index-pack --strict in the folder, a kernel pipe between
// them and no transport. known are commits of the folder; those the volume holds too are left out.
func (d driver) bring(tip string, known ...string) error {
	if has(d.folder, tip) {
		return nil
	}
	revs := tip + newline
	for _, c := range known {
		if c != "" && has(d.source, c) {
			revs += "^" + c + newline
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	var packErr, indexOut, indexErr bytes.Buffer
	pack := d.source.command("pack-objects", "--stdout", "--revs", "--threads=1")
	pack.Stdin, pack.Stdout, pack.Stderr = strings.NewReader(revs), w, &packErr
	index := d.folder.command("index-pack", "--stdin", "--strict", "--threads=1")
	index.Stdin, index.Stdout, index.Stderr = r, &indexOut, &indexErr
	errPack := pack.Start()
	errIndex := errPack
	if errPack == nil {
		errIndex = index.Start()
	}
	r.Close()
	w.Close()
	if errPack != nil {
		return errPack
	}
	if errIndex != nil {
		pack.Wait()
		return errIndex
	}
	to, errIndex := finished(index.Wait(), &indexOut, &indexErr)
	from, errPack := finished(pack.Wait(), &bytes.Buffer{}, &packErr)
	if err := errors.Join(errPack, errIndex); err != nil {
		return err
	}
	if from.exit != 0 || to.exit != 0 || !has(d.folder, tip) {
		return fmt.Errorf("bring the commit: pack-objects exited %d (%s), index-pack exited %d (%s)", from.exit, from.said, to.exit, to.said)
	}
	return nil
}
