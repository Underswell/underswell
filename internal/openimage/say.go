package openimage

// What the user says while a job works on his project waits for that job's end. Each message is one empty
// volume of the daemon that carries the words in a label: the command and the server both reach the daemon, it
// outlives a restart of either and the job's container, two senders at once make two volumes, and no shell or
// file has to hold the words. A volume of its own also marks the user's Stop.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	labelSay, labelWords, labelHold = "uw.open.say", "uw.open.words", "uw.open.hold"
	// labelBy is who said the words: the user name, or FromHost. Words kept by an earlier release have none.
	labelBy = "uw.open.by"

	// FromHost is the author of what the machine's command says: "@" is in no user name.
	FromHost = "@host"

	// sayMax bounds what one job is given: the words are one variable of the job's environment.
	sayMax = 64 << 10
	// entryMax bounds a value given as it is: the variable, its name included, has to be under the 128 KiB of the system.
	entryMax = 128<<10 - 64
	// saidMax bounds the messages of one job: their IDs are one argument of the job's command.
	saidMax = 100
)

// Kept says that the words are over sayMax: their volume stays. The message's own ID in an image, which an earlier
// release wrote, says that the notice was told or that the job was given the words: which of the two is not known.
func (m Message) Kept() bool { return TooLong(m.By, m.Words) != nil }

// TooLong refuses words over sayMax. What is counted is the person's text, not what Underswell adds to it, so that
// what an earlier release accepted is still given: an entry that no variable holds is packed (Env).
func TooLong(by, words string) error {
	if n := len(words); n > sayMax {
		return &Refused{Sentence: fmt.Sprintf("what you said is too long: it is %d bytes, and one message may be %d at most; "+
			"say it shorter, or put it in a file of the project and name the file; %s", n, sayMax, unchanged)}
	}
	return nil
}

// Command runs one docker command and gives its standard output.
type Command func(ctx context.Context, args ...string) (string, error)

// Message is what waits for the agent; job is the name of the project's job (JobName) in all of these. Noticed says
// that the conversation already says of this one that it is too long to be given.
type Message struct {
	ID, Words, By string
	Noticed       bool
}

// NoticedMark, after a message's ID, is told in its place: the notice about it was told, the message was not.
const NoticedMark = ".noticed"

// KeepSaid keeps words until a job takes them, with who said them: "" when nobody is known.
func KeepSaid(ctx context.Context, do Command, job, by, words string) (Message, error) {
	if err := TooLong(by, words); err != nil {
		return Message{}, err
	}
	tail := make([]byte, 4)
	rand.Read(tail)
	m := Message{ID: fmt.Sprintf("%s.say.%020d-%x", job, time.Now().UnixNano(), tail), Words: words, By: by}
	_, err := do(ctx, "volume", "create", "--label="+labelSay+"="+job, "--label="+labelBy+"="+by, "--label="+labelWords+"="+words, m.ID)
	return m, err
}

// Waiting are the messages that no job has taken, oldest first.
func Waiting(ctx context.Context, do Command, job string) (messages []Message, err error) {
	for range 3 { // a job that starts between the two commands takes its messages away
		var out string
		if out, err = do(ctx, "volume", "ls", "--quiet", "--filter", "label="+labelSay+"="+job); err != nil {
			return nil, unlisted(err)
		}
		names := strings.Fields(out)
		if len(names) == 0 {
			return nil, nil
		}
		slices.Sort(names)
		if out, err = do(ctx, append([]string{"volume", "inspect", "--format", "{{json .}}"}, names...)...); err != nil {
			continue
		}
		messages = nil
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			var v struct {
				Name   string
				Labels map[string]string
			}
			if err := json.Unmarshal([]byte(line), &v); err != nil {
				return nil, fmt.Errorf("reading what waits for the agent: %w", err)
			}
			messages = append(messages, Message{ID: v.Name, Words: v.Labels[labelWords], By: v.Labels[labelBy]})
		}
		slices.SortFunc(messages, func(a, b Message) int { return strings.Compare(a.ID, b.ID) })
		return messages, nil
	}
	return nil, err
}

// unlisted is a list of the waiting messages that Docker did not give.
func unlisted(err error) error {
	return &Refused{Sentence: "Docker did not answer, so what waits for the agent could not be read; " + unchanged + ", try again", Cause: err}
}

// Drop removes messages.
func Drop(ctx context.Context, do Command, messages ...Message) error {
	if len(messages) == 0 {
		return nil
	}
	args := []string{"volume", "rm", "--force"}
	for _, m := range messages {
		args = append(args, m.ID)
	}
	_, err := do(ctx, args...)
	return err
}

// Undo removes the messages of a request that err refused.
func Undo(ctx context.Context, do Command, err error, messages ...Message) error {
	return errors.Join(err, Drop(ctx, do, messages...))
}

// Unsure ends a failure that came after the volume of the user's words was made. A job may have read them before
// they were removed, or they may still wait: neither is proved, and this one sentence says it.
func Unsure(err error, project string) error {
	if err == nil {
		return nil
	}
	said := "it is not known whether the agent got what you said: look at the conversation on the page of " +
		project + " in the console; sending it again may give it twice"
	var no *Refused
	if !errors.As(err, &no) {
		return errors.Join(err, &Refused{Sentence: said, Unknown: true})
	}
	no.Unknown = true
	before := strings.Replace(no.Sentence, "; "+unchanged, "", 1)
	no.Sentence = strings.TrimSuffix(strings.TrimSuffix(before, ", try again"), ", then try again") + "; " + said
	return err
}

// NotGiven ends a refusal that came before any job was given what the user said.
func NotGiven(err error) error {
	const said = "what you said was not given to the agent"
	var no *Refused
	if !errors.As(err, &no) {
		return errors.Join(err, &Refused{Sentence: said})
	}
	no.Sentence = strings.Replace(no.Sentence, "; "+unchanged, "", 1) + "; " + said
	return err
}

// Join is the words of one job: the messages as far as they fit, saidMax at most, oldest first, each an entry of the
// conversation in its form, with who said it. taken are the messages that are in words.
func Join(messages []Message) (words string, taken []Message) {
	for _, m := range messages {
		entry := strings.TrimSuffix(UserSaid(m.By, m.Words), "\n")
		if TooLong(m.By, m.Words) != nil { // kept by an earlier release: it stays, whole; said once, and the next go on
			if m.Noticed {
				continue
			}
			m.ID += NoticedMark
			whose := ""
			if m.By != "" {
				whose = " of " + m.By + ","
			}
			entry = strings.TrimSuffix(TalkEntry(UnderswellsNotice, fmt.Sprintf("a message%s %d bytes long was not given to the agent: one message may be "+
				"%d bytes at most; it is still kept whole: read it on the project's page or with underswell project status and its name, "+
				"then say it again, shorter", whose, len(m.Words), sayMax)), "\n")
		}
		if len(taken) == saidMax || (words != "" && len(words)+len(entry) >= sayMax) {
			break
		}
		if words != "" {
			words += "\n"
		}
		words, taken = words+entry, append(taken, m)
	}
	return words, taken
}

// saidFile names, in a project's image, the messages that its conversation holds.
const saidFile = "/uw/said"

// Tell writes into the container which messages its conversation now holds: the image made of it keeps that.
func (d Docker) Tell(ctx context.Context, container string, ids []string) error {
	_, err := d.run(ctx, nil, append([]string{"exec", "--user=0:0", container, "sh", "-c", `umask 0; printf '%s\n' "$@" >>` + saidFile, "sh"}, ids...)...)
	return err
}

// Told are the IDs of the messages that the image holds.
func Told(ctx context.Context, do Command, image string) ([]string, error) {
	out, err := do(ctx, "run", "--rm", "--network=none", "--entrypoint=sh", image, "-c", "if [ -e "+saidFile+" ]; then cat "+saidFile+"; fi")
	return strings.Fields(out), err
}

// Pending are the messages that the image, the project's newest, does not hold; those that it holds are removed.
// One that could not be removed is left out all the same.
func Pending(ctx context.Context, do Command, job, image string) ([]Message, error) {
	waiting, err := Waiting(ctx, do, job)
	if err != nil || len(waiting) == 0 {
		return nil, err
	}
	told, err := Told(ctx, do, image)
	if err != nil {
		return nil, err
	}
	var held, rest []Message
	for _, m := range waiting {
		if !m.Kept() && slices.Contains(told, m.ID) {
			held = append(held, m)
		} else {
			m.Noticed = slices.Contains(told, m.ID+NoticedMark) || slices.Contains(told, m.ID)
			rest = append(rest, m)
		}
	}
	Drop(ctx, do, held...) // tried again the next time
	return rest, nil
}

// Given are the IDs of the messages that a job's command carries.
func Given(cmd []string) []string {
	for _, arg := range cmd {
		if ids, ok := strings.CutPrefix(arg, "--open-said="); ok {
			return strings.Split(ids, ",")
		}
	}
	return nil
}

// Carried are the IDs of the messages that the job's container was given.
func Carried(ctx context.Context, do Command, job string) ([]string, error) {
	out, err := do(ctx, "inspect", "--type=container", "--format", "{{json .}}", job)
	if err != nil || strings.TrimSpace(out) == "" {
		return nil, err
	}
	var in struct{ Config struct{ Cmd []string } }
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		return nil, err
	}
	return Given(in.Config.Cmd), nil
}

// News says whether a job started now would get a message that the earlier one, which was given given, did not:
// only then does one start by itself.
func News(messages []Message, given []string) bool {
	_, taken := Join(messages)
	return slices.ContainsFunc(taken, func(m Message) bool { return !slices.Contains(given, m.ID) })
}

// Hold records the user's Stop: what waits is then not started by itself, until Release, which every message and
// every start that the user asks for does.
func Hold(ctx context.Context, do Command, job string) error {
	if _, err := holdThere(ctx, do, job); err != nil {
		return err
	}
	_, err := do(ctx, "volume", "create", "--label="+labelHold+"="+job, job+".held")
	return err
}

func Release(ctx context.Context, do Command, job string) error {
	if err := releaseRefused(ctx, do, job); err != nil {
		return err
	}
	there, err := holdThere(ctx, do, job)
	if err != nil || !there {
		return err
	}
	_, err = do(ctx, "volume", "rm", "--force", job+".held")
	return err
}

// holdThere says whether the volume of a Stop is there. Another's of that name is an error: it stays.
func holdThere(ctx context.Context, do Command, job string) (bool, error) {
	out, err := do(ctx, "volume", "ls", "--quiet", "--filter", "name="+job+".held")
	if err != nil {
		return false, unread("volume", job+".held", err)
	}
	if !slices.Contains(strings.Fields(out), job+".held") {
		return false, nil
	}
	return true, Volume(ctx, do, job+".held", labelHold, job)
}

func Held(ctx context.Context, do Command, job string) (bool, error) {
	out, err := do(ctx, "volume", "ls", "--quiet", "--filter", "label="+labelHold+"="+job)
	if err != nil {
		return false, unread("volume", job+".held", err)
	}
	return strings.TrimSpace(out) != "", nil
}
