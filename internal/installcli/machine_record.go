package installcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"golang.org/x/crypto/ssh"

	"underswell/internal/machines"
)

// The command has no sign-in: it reads the records of the machines through the daemon, from the volume read-only.

// readLimit is how long the daemon may take for a read.
const readLimit = 30 * time.Second

var errNoMachines = errors.New("this installation has no machines yet: add one on the console's Machines page")

func machineRecords(ctx context.Context, env Env) ([]machines.Machine, error) {
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", "--format", "{{.Name}}", recordVolume))
	if err != nil {
		return nil, err
	}
	// Without the volume, a run would make it, unprepared.
	present, err := inspectPresence("volume", recordVolume, res)
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, errNoMachines
	}
	res, err = must(ctx, env.Runner, "read the machines", docker("run", "--rm", "--network=none",
		"--volume="+recordVolume+":"+machinesDir+":ro", "--entrypoint=sh", env.Images.App, "-c",
		"f="+machinesDir+"/"+machines.FileName+"; [ ! -e $f ] || cat $f"))
	if err != nil || res.Stdout == "" {
		return nil, err
	}
	var list []machines.Machine
	return list, json.Unmarshal([]byte(res.Stdout), &list)
}

// machineByName is the record of name with the bytes of its key file, which must be the key that was checked.
func machineByName(ctx context.Context, env Env, name string) (m machines.Machine, key []byte, err error) {
	list, err := machineRecords(ctx, env)
	if err != nil {
		return m, nil, err
	}
	i := slices.IndexFunc(list, func(m machines.Machine) bool { return m.Name == name })
	if i < 0 {
		return m, nil, fmt.Errorf("there is no machine %s; nothing was changed", name)
	}
	m = list[i]
	if key, err = os.ReadFile(m.Key); err != nil {
		return m, nil, err
	}
	if signer, err := ssh.ParsePrivateKey(key); err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != m.KeyPrint {
		return m, nil, fmt.Errorf("The key file of %s is not the one that was checked: check the machine again", name)
	}
	return m, key, nil
}

// machineCalled is how a message names the machine of an id: its name, or else what stands in.
func machineCalled(ctx context.Context, env Env, id, otherwise string) string {
	list, _ := machineRecords(ctx, env)
	if i := slices.IndexFunc(list, func(m machines.Machine) bool { return m.ID == id }); i >= 0 {
		return list[i].Name
	}
	return otherwise
}
