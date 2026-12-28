package openrun

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// drop makes cmd run as the ordinary user. The pipe becomes that user's too, so a script can open /dev/stderr.
func (t *Tools) drop(cmd *exec.Cmd, pipe *os.File) error {
	uid, err := strconv.Atoi(t.user.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(t.user.Gid)
	if err != nil {
		return err
	}
	ids, err := t.user.GroupIds()
	if err != nil {
		return err
	}
	cred := &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
	for _, id := range ids {
		if g, err := strconv.Atoi(id); err == nil {
			cred.Groups = append(cred.Groups, uint32(g))
		}
	}
	cmd.SysProcAttr.Credential = cred
	cmd.Env = append(cmd.Env, "HOME="+t.user.HomeDir, "USER="+t.user.Username, "LOGNAME="+t.user.Username)
	return pipe.Chown(uid, gid)
}

// end kills the run: its process group, and whatever left the group but still carries the run's marker.
func (r *run) end() {
	_ = syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL)
	want := []byte("\x00" + r.marker + "\x00")
	for pass, found := 0, true; found && pass < 5; pass++ { // a process may fork while it is looked for
		found = false
		all, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, path := range all {
			env, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(append([]byte{0}, env...), want) {
				continue
			}
			if pid, err := strconv.Atoi(filepath.Base(filepath.Dir(path))); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				found = true
			}
		}
	}
}
