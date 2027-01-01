package openimage

// The job that gets an open project running, and what the console reads of a project. The command on the host
// and the server start the same job with the arguments made here.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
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
	Extras                                    []JobRuntime
	SignedIn                                  []string // who has signed in; nil: not told, empty: nobody
	CPUs, Memory                              string   // the installation's limits; "": none set
	Folder                                    string   // the project's folder on the host; "": the one the image names
}

// JobRuntime is one runtime beside the primary, with its two images.
type JobRuntime struct{ Name, Identity, Proxy string }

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
	for _, x := range j.Extras {
		args = append(args, "--extra-runtime="+x.Name, "--extra-identity-image="+x.Identity, "--extra-proxy-image="+x.Proxy)
	}
	if j.SignedIn != nil {
		args = append(args, "--signed-in="+strings.Join(j.SignedIn, ","))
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
const SayEnv = "UW_OPEN_ENTRIES"

// FormerSayEnv is the variable of a job that an earlier release started: its words are not entries, and are read by
// the former rule.
const FormerSayEnv = "UW_OPEN_SAY"

// packedMark begins a value of SayEnv that holds the words packed. No entry of the conversation begins with it: each
// begins with its speaker.
const packedMark = "gzip:"

// sayValue is words as SayEnv holds them: as they are, or packed when the variable would not hold them. Huffman codes
// alone have a bound: at most 10 bits for a byte of the person's text with the indent that its line adds.
func sayValue(words string) string {
	if len(words) <= entryMax {
		return words
	}
	var packed bytes.Buffer
	w, _ := gzip.NewWriterLevel(&packed, gzip.HuffmanOnly) // the level is valid, and a buffer takes every write
	io.WriteString(w, words)
	w.Close()
	return packedMark + base64.StdEncoding.EncodeToString(packed.Bytes())
}

// ReadSaid reads a value of SayEnv. Words that no entry of the conversation begins are refused: they are not what Join gave.
func ReadSaid(value string) (string, error) {
	packed, ok := strings.CutPrefix(value, packedMark)
	if !ok {
		return entries(value)
	}
	var words []byte
	r, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(packed)))
	if err == nil {
		words, err = io.ReadAll(r)
	}
	if err != nil {
		return "", fmt.Errorf("the words that this job was given cannot be read: %w", err)
	}
	if len(words) == 0 {
		return "", errNoEntries
	}
	return entries(string(words))
}

var errNoEntries = errors.New("the words that this job was given are not entries of the conversation")

// entries are words as Join gives them: none, or a first line that a speaker begins.
func entries(words string) (string, error) {
	if words == "" || strings.HasPrefix(words, TheUser) || strings.HasPrefix(words, UnderswellsNotice+":") {
		return words, nil
	}
	return "", errNoEntries
}

// Env is what the docker client's environment holds when it starts the job; the job takes it from there.
func (j Job) Env() []string {
	if j.Words == "" {
		return nil
	}
	return []string{SayEnv + "=" + sayValue(j.Words)}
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

// The page's reader (openweb) knows who speaks in two ways, and the cut follows them: up to the line FormMark by
// the heads of earlier releases, after it by FormSpeaker, whose group 2 is the user's name.
var FormSpeaker = regexp.MustCompile(`^(the user(?: ([a-z0-9._-]{1,64}|@host))?|the agent asks|the agent|Underswell's repeat|Underswell's notice):(?: |$)`)

var earlierSpeaker = regexp.MustCompile("^(the user: |the agent asks: |the agent: |Underswell's repeat:)")

// speakerAwk keeps in who the speaker of the last line before the cut that names one, in the same two ways: marked
// says that the line FormMark is past. No awk of an image needs intervals here, and \047 is the apostrophe.
const speakerAwk = `function head() { who = substr($0, 1, index($0, ":") - 1) } ` +
	`o < c && !marked && /^(the user: |the agent asks: |the agent: |Underswell\047s repeat:)/ { head() } ` +
	`o < c && marked && (/^(the user( @host)?|the agent asks|the agent|Underswell\047s (repeat|notice)):( |$)/ || ` +
	`/^the user [a-z0-9._-]+:( |$)/ && index($0, ":") <= 74) { head() }`

// Conversation is the end of the conversation that an image holds; an image without one holds "". The image is asked
// for the file's length, where its first whole line of the form starts, who speaks in the entry that the cut is in,
// and one byte more than is shown, which says whether the cut splits a line. A part that fails, or an answer that is not all of it, is an error.
func (d Docker) Conversation(ctx context.Context, image string) (string, error) {
	shown := strconv.Itoa(talkShown + 1)
	out, err := d.most(talkShown+256).run(ctx, nil, "run", "--rm", "--network=none", "--entrypoint=sh", image, "-c",
		"set -e; [ -e "+talkFile+" ] || { echo 0 -1; exit 0; }; n=$(wc -c <"+talkFile+"); "+
			"at=$(LC_ALL=C awk -v c=$((n-"+strconv.Itoa(talkShown)+")) '"+speakerAwk+" "+
			"$0 == \""+FormMark+"\" { marked = 1; if (at == \"\") at = o+0 } { o += length($0) + 1 } "+
			"END { print (at == \"\" ? -1 : at), who }' "+talkFile+"); "+
			"echo $n ${at:--1}; tail -c "+shown+" "+talkFile)
	if errors.Is(err, errTooMuch) {
		return "the conversation cannot be shown: " + errTooMuch.Error() + "\n", nil
	}
	if err != nil {
		return "", err
	}
	head, text, ok := strings.Cut(out, "\n")
	var size, mark int
	parts := append(strings.SplitN(head, " ", 3), "", "")
	if _, err := fmt.Sscan(head, &size, &mark); !ok || err != nil || len(text) != min(size, talkShown+1) {
		return "", errors.New("the conversation could not be read whole")
	}
	if size <= talkShown {
		return text, nil
	}
	cut := size - talkShown // where the part that is shown starts
	whole := text[0] == '\n'
	text = text[1:]
	if !whole {
		_, rest, _ := strings.Cut(text, "\n")
		cut, text = cut+len(text)-len(rest), rest
	}
	first, _, _ := strings.Cut(text, "\n")
	marked, speaker := mark >= 0 && mark < cut, earlierSpeaker
	if marked {
		speaker = FormSpeaker
	}
	if who := parts[2]; who != "" && first != FormMark && !speaker.MatchString(first) { // the entry keeps its speaker
		if marked {
			text = strings.TrimPrefix(text, "  ")
		}
		text = who + ": " + text
	}
	if marked { // the line of the form stands in the part left out
		text = FormMark + "\n" + text
	}
	return text, nil
}
