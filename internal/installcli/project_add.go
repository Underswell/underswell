package installcli

import (
	"context"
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
	project, err := registerProject(ctx, std, env, c.Project, c.Folder)
	if err != nil {
		return err
	}
	if err := startDatabase(ctx, env); err != nil {
		return err
	}
	return startApp(ctx, std, env, project)
}
