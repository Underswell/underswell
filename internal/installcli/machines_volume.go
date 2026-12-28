package installcli

import "context"

// The records of the machines that projects run on live in their own volume, uw-machines, which the application
// alone mounts, at machinesDir. A release without it ignores it.

// ensureMachinesVolume creates the volume if it is missing and always sets its owner and mode, with no network and
// nothing else mounted: a preparation that was cut is done again. Every start of the application and every upgrade
// run it, since the composition names the volume.
func ensureMachinesVolume(ctx context.Context, env Env) error {
	res, err := env.Runner.Run(ctx, docker("volume", "inspect", "--format", "{{.Name}}", recordVolume))
	if err != nil {
		return err
	}
	present, err := inspectPresence("volume", recordVolume, res)
	if err != nil {
		return err
	}
	if !present {
		if _, err := must(ctx, env.Runner, "create the volume "+recordVolume, docker("volume", "create", recordVolume)); err != nil {
			return err
		}
	}
	_, err = must(ctx, env.Runner, "prepare the volume "+recordVolume, docker("run", "--rm", "--network=none",
		"--volume="+recordVolume+":"+machinesDir, "--entrypoint=sh", env.Images.App, "-c", "chown 0:0 "+machinesDir+" && chmod 700 "+machinesDir))
	return err
}
