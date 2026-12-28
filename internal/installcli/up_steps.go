package installcli

import (
	"context"
	"errors"
	"time"
)

// prepare creates the volumes and the secrets of a new installation.
func prepare(ctx context.Context, env Env) error {
	for _, v := range volumes {
		if _, err := must(ctx, env.Runner, "create the volume "+v, docker("volume", "create", v)); err != nil {
			return err
		}
	}
	_, err := must(ctx, env.Runner, "prepare the secrets", initCmd(env.Images))
	return err
}

// provision gives a new database its roles and schema, then writes the marker.
func provision(ctx context.Context, env Env) error {
	for _, sub := range []string{"provision", "migrate"} {
		if _, err := must(ctx, env.Runner, "uw-setup "+sub, setupCmd(env.Images, sub)); err != nil {
			return err
		}
	}
	_, err := must(ctx, env.Runner, "write the marker", markCmd(env.Images))
	return err
}

// The wait for the database: 30 probes, 2 seconds apart.
const (
	readyProbes = 30
	readyPause  = 2 * time.Second
)

// startDatabase starts the forwarder and the database and waits until the database accepts
// connections: the server exits when it starts before it (install proof 3). The console's port is
// checked first: a start after underswell port publishes the new one.
func startDatabase(ctx context.Context, env Env) error {
	if f := checkPort(ctx, env); f.Stop {
		return errors.New(f.Detail + "; next: " + f.Next)
	}
	text, err := Compose(env.Images, env.Socket, nil)
	if err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "start the database", composeCmd(text, "up", "-d", "net", "db")); err != nil {
		return err
	}
	for i := 0; i < readyProbes; i++ {
		res, err := env.Runner.Run(ctx, readyCmd())
		if err != nil {
			return err
		}
		if res.Exit == 0 {
			return nil
		}
		env.Sleep(readyPause)
	}
	return errors.New("the database did not accept connections in 60 seconds: docker logs " + dbContainer + " shows why")
}
