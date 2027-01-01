package installcli

import (
	"context"
	"fmt"
)

// projectAdd registers the one project of the installation: it reads the folder, seeds a new
// project volume by the recipe, writes the registration record and starts the application.
// The same project and folder again only start the application; another project is refused.
func projectAdd(ctx context.Context, std IO, env Env, c Command) error {
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
	project, err := registerProject(ctx, std, env, c.Project, c.Folder, func() (err error) {
		env.Images, err = chooseRuntimes(ctx, std, env)
		return err
	})
	if err != nil {
		return err
	}
	if err := startDatabase(ctx, env); err != nil {
		return err
	}
	if err := startApp(ctx, std, env, project); err != nil {
		return err
	}
	projectNext(ctx, std, env)
	return nil
}

// projectNext is project add's last line. A project added before there is an account needs one first.
func projectNext(ctx context.Context, std IO, env Env) {
	account, _ := accountOf(ctx, env)
	task := ""
	if env.Images.Console != "" {
		task = "open " + env.Images.consoleURL() + " and create a task"
	}
	switch nextStep(account, true, env.Images.Console != "") {
	case stepUnread:
		fmt.Fprintln(std.Stdout, accountUnread)
	case stepEnroll:
		next := "next: underswell enroll"
		if task != "" {
			next += ", then " + task
		}
		fmt.Fprintln(std.Stdout, next)
	default:
		if task != "" {
			fmt.Fprintln(std.Stdout, task)
		}
	}
}
