package openimage

// The job that gets an open project running, and what the console reads of a project. The command on the host
// and the server start the same job with the arguments made here.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// JobStopSeconds is the time a stopped job has to keep its work and remove its containers.
const JobStopSeconds = "300"

// JobName is the container of a project's job.
func JobName(prefix, project string) string {
	if prefix == "" {
		return "uw-open-job-" + project
	}
	return prefix + "job-" + project
}

// Job is what the job's container is made of: the application's image with its attempt mounts (the daemon's
// socket and the passwords) in the installation's network.
type Job struct {
	Name, Project, Words                      string   // the container, the project, and what the user says to the agent
	Said                                      []string // the IDs of the messages that are in Words
	Network, Socket, Secrets, SecretsDir, App string
	Runtime, Model, Identity, Proxy           string
	ExtraRuntime, ExtraIdentity, ExtraProxy   string
	CPUs, Memory                              string // the installation's limits; "": none set
	Folder                                    string // the project's folder on the host; "": the one the image names
}

// Args are the docker arguments that start the job.
func (j Job) Args() []string {
	args := []string{"run", "--detach", "--init", "--name=" + j.Name, "--label=uw.role=open-job", "--stop-timeout=" + JobStopSeconds,
		"--network=" + j.Network, "--volume=" + j.Socket + ":/run/docker.sock", "--volume=" + j.Secrets + ":" + j.SecretsDir + ":ro",
		j.App, "underswell", "--open-job=" + j.Project, "--pg-host=127.0.0.1", "--pg-port=5434", "--pg-database=underswell",
		"--pg-reader-password-file=" + j.SecretsDir + "/pg_reader_password",
		"--runtime=" + j.Runtime, "--model=" + j.Model, "--identity-image=" + j.Identity, "--proxy-image=" + j.Proxy}
	if j.Words != "" { // no value here: it is taken from the client's environment (Env)
		args = slices.Insert(args, slices.Index(args, j.App), "--env="+SayEnv)
	}
	if j.ExtraRuntime != "" {
		args = append(args, "--extra-runtime="+j.ExtraRuntime, "--extra-identity-image="+j.ExtraIdentity, "--extra-proxy-image="+j.ExtraProxy)
	}
	if j.CPUs != "" {
		args = append(args, "--sandbox-cpus="+j.CPUs)
	}
	if j.Memory != "" {
		args = append(args, "--sandbox-memory="+j.Memory)
	}
	if j.Folder != "" {
		args = append(args, "--open-folder="+j.Folder)
	}
	if len(j.Said) > 0 {
		args = append(args, "--open-said="+strings.Join(j.Said, ","))
	}
	return args
}

// SayEnv carries what the user says to the job: every account of the host can read the arguments of a process.
const SayEnv = "UW_OPEN_SAY"

// Env is what the docker client's environment holds when it starts the job; the job takes it from there.
func (j Job) Env() []string {
	if j.Words == "" {
		return nil
	}
	return []string{SayEnv + "=" + j.Words}
}

// NameTaken says whether docker run failed because a container of that name is there: the name is the lock that
// keeps a project at one job.
func NameTaken(err error) bool {
	return err != nil && strings.Contains(err.Error(), "is already in use")
}

// Output is what one docker command says on its standard output.
func (d Docker) Output(ctx context.Context, args ...string) (string, error) {
	return d.run(ctx, nil, args...)
}

// Logs are the last lines of a container's log, both outputs together.
func (d Docker) Logs(ctx context.Context, container string, lines int) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", "logs", "--tail="+strconv.Itoa(lines), container)
	cmd.Env = append(os.Environ(), d.Env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Projects are the project images of the daemon by project, oldest first.
func (d Docker) Projects(ctx context.Context) (map[string][]Image, error) {
	return d.byProject(ctx, "")
}

// Of are the images of one project, oldest first; none is no error. A daemon may hold thousands of images of others:
// what is asked of one project never reads them.
func (d Docker) Of(ctx context.Context, project string) ([]Image, error) {
	all, err := d.byProject(ctx, project)
	return all[project], err
}

func (d Docker) byProject(ctx context.Context, project string) (map[string][]Image, error) {
	out, err := d.run(ctx, nil, ListArgs(project)...)
	if err != nil {
		return nil, err
	}
	projects := map[string][]Image{}
	ids := strings.Fields(out)
	if len(ids) == 0 {
		return projects, nil
	}
	if out, err = d.describe(ctx, ids); err != nil {
		return nil, err
	}
	for _, i := range d.ParseImages(out) {
		projects[i.Project] = append(projects[i.Project], i)
	}
	return projects, nil
}

// talkShown is how much of the end of a conversation is shown.
const talkShown = 256 << 10

// Conversation is the end of the conversation that an image holds; an image without one holds "".
func (d Docker) Conversation(ctx context.Context, image string) (string, error) {
	out, err := d.most(talkShown).run(ctx, nil, "run", "--rm", "--network=none", "--entrypoint=sh", image, "-c",
		"if [ -e "+talkFile+" ]; then tail -c "+strconv.Itoa(talkShown)+" "+talkFile+"; fi")
	if errors.Is(err, errTooMuch) {
		return "the conversation cannot be shown: " + errTooMuch.Error() + "\n", nil
	}
	if len(out) == talkShown { // the first line is a part of one
		_, out, _ = strings.Cut(out, "\n")
	}
	return out, err
}
