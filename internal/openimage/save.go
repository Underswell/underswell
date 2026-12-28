package openimage

// Every turn that passed Underswell's repeat becomes a commit in the user's folder. Git does it, with its own
// three-way merge: the image holds the files as they were last saved or brought in (refs/underswell/seen); what
// changed since is merged into the folder's HEAD, whatever the user committed there meanwhile, in a container of
// the project's image, and a container of the base image, which the project's work never touched, takes the one
// commit into the folder with a fast-forward only. A conflict changes nothing. What the user undid stays undone:
// it is in seen and no longer new in the image. The commit that was offered (refs/underswell/next) counts as
// saved from the moment the folder has it.

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// LabelFolder is on the images of a project whose folder is known: its path on the host, in base64.
const LabelFolder = "uw.open.folder"

// The commit's message: the first when the user said nothing. What the user said never stands in it: an answer to the
// agent can be a password, and Git keeps a message for ever.
const (
	firstMessage = "Underswell: what the project needed to run here"
	workMessage  = "Underswell: work with the agent"
)

const (
	savedNamed  = 8   // the most files that a line names
	savedLooked = 200 // the most ignored files that are looked for in the folder
)

// gitShell is how every script calls Git: no hook, no watcher, no stash and no upkeep of anybody's.
const gitShell = `set -e
g() { git -c core.hooksPath=/dev/null -c core.fsmonitor=false -c core.quotePath=false -c gc.auto=0 -c maintenance.auto=false -c merge.autostash=false "$@"; }
`

// imageShell begins every script of the project's container: the user's own settings of that container do not
// count, and the commits that only carry state are Underswell's.
const imageShell = gitShell + `export GIT_CONFIG_GLOBAL=/dev/null
export GIT_COMMITTER_NAME=Underswell GIT_COMMITTER_EMAIL=underswell@underswell.invalid
export GIT_AUTHOR_NAME="${GIT_AUTHOR_NAME:-Underswell}" GIT_AUTHOR_EMAIL="${GIT_AUTHOR_EMAIL:-underswell@underswell.invalid}"
cd /project
have() { g rev-parse -q --verify "$1^{commit}" 2>/dev/null; }
files() { export GIT_INDEX_FILE=/tmp/uw-save.index; rm -f "$GIT_INDEX_FILE"; g read-tree "$1" && g add -A && g write-tree; }
`

// broughtRepository holds, in the images of a folder that had no Git, the files as they were brought in: what the
// agent changes is counted from them, also when the folder's first commit is made long after.
const broughtRepository = "/uw/brought.git"

// listScript names the files that are brought, under the ignore rules of the folder "" or of the part "$1" with its
// own repository; such a part is named with a slash.
const listScript = imageShell + `if [ -z "$1" ]; then
	g init --quiet --bare ` + broughtRepository + `
	g --git-dir=` + broughtRepository + ` --work-tree=. ls-files -z --others --exclude-standard
else
	g -C "$1" ls-files -z --cached --others --exclude-standard
fi
`

// ignoredScript names those of the files on stdin that the folder's own rules leave out.
const ignoredScript = imageShell + `g --git-dir=` + broughtRepository + ` --work-tree=. check-ignore --no-index -z --stdin || [ $? = 1 ]
`

const broughtScript = imageShell + `export GIT_DIR=` + broughtRepository + ` GIT_WORK_TREE=.
g update-index --add --remove -z --stdin
g update-ref refs/underswell/seen "$(g commit-tree "$(g write-tree)" -m seen)"
`

// adoptScript gives the repository that was just made in the folder, and copied into the container, what was
// brought. An image without that says "now": its files as they are count as brought.
const adoptScript = imageShell + `[ -z "$(have refs/underswell/seen || true)" ] || exit 0
g update-ref refs/underswell/base HEAD
if [ -e ` + broughtRepository + ` ]; then
	g fetch --quiet --no-write-fetch-head ` + broughtRepository + ` +refs/underswell/seen:refs/underswell/seen
else
	g update-ref refs/underswell/seen "$(g commit-tree "$(files HEAD)" -m seen)"
	rm -f /tmp/uw-save.index
	echo now
fi
`

// inRepository is in the images of a folder that is a part of a larger Git repository: nothing is saved there.
const inRepository = "/uw/in-repository"

// rememberScript notes what the folder and the image have in common when the folder was just brought.
const rememberScript = imageShell + `[ -z "$1" ] || { mkdir -p /uw; : >` + inRepository + `; }
[ -e .git ] && head=$(have HEAD) || exit 0
now=$(files "$head")
g update-ref refs/underswell/base "$head"
g update-ref refs/underswell/seen "$(g commit-tree "$now" -m seen)"
rm -f /tmp/uw-save.index
`

// folderScript says where the folder is and who commits in it, Underswell when its Git
// names nobody: nothing for a folder without a .git of its own.
const folderScript = gitShell + `[ -e /folder/.git ] || exit 0
cd /folder
g rev-parse --verify HEAD
g symbolic-ref -q HEAD || echo detached
g config user.name || echo Underswell
g config user.email || echo underswell@underswell.invalid
`

// lookScript asks whether the image has the folder's commit; if not, it names the last one that it knows.
const lookScript = imageShell + `[ -e .git ] || exit 0
if [ -n "$(have "$1" || true)" ]; then echo has; else echo "need $(have refs/underswell/base || true)"; fi
`

// bundleScript gives the folder's commits that the image lacks.
const bundleScript = gitShell + `cd /folder
if [ -n "$1" ] && g cat-file -e "$1^{commit}" 2>/dev/null; then g bundle create --quiet - HEAD "^$1"; else g bundle create --quiet - HEAD; fi
`

const fetchScript = imageShell + `cat >/tmp/uw-save.bundle
g fetch --quiet --no-write-fetch-head /tmp/uw-save.bundle HEAD
rm -f /tmp/uw-save.bundle
`

// savedScript counts the commit that was offered as saved.
const savedScript = `g update-ref refs/underswell/base refs/underswell/next
g update-ref refs/underswell/seen refs/underswell/next-seen
g update-ref -d refs/underswell/next
`

// NewFilesNote begins the line on a turn whose new files are not committed.
const NewFilesNote = "the new files are too large or too many"

// Far above a change made by hand, far below gin's 15967 files of 551 MB; over 512 MB no task starts.
const newBytes, newFiles = 20 << 20, 2000

// whichRepository is the folder's Git, or in a folder without one the Git of what was brought.
const whichRepository = imageShell + `[ -e .git ] || export GIT_DIR=` + broughtRepository + ` GIT_WORK_TREE=.
`

const turnScript = whichRepository + `seen=$(have refs/underswell/seen) || exit 0
echo "$seen $(files "$seen")"
`

// newSince is tooMuchNew for a container of a turn's image, "" also when it cannot tell: saving counts again.
func (d Docker) newSince(ctx context.Context, box string, output []string) string {
	out, err := d.inImage(ctx, nil, box, nil, turnScript)
	if f := strings.Fields(out); err == nil && len(f) == 2 {
		line, _ := d.tooMuchNew(ctx, box, f[0], f[1], nil, output)
		return line
	}
	return ""
}

// tooMuchNew is the line on what now has and from and tracked lack, "" while that can be a change made by hand.
func (d Docker) tooMuchNew(ctx context.Context, box, from, now string, tracked, output []string) (string, error) {
	held, err := d.inImage(ctx, nil, box, nil, whichRepository+`g ls-tree -r -z --name-only "$1"`, from)
	if err != nil {
		return "", err
	}
	all, err := d.inImage(ctx, nil, box, nil, whichRepository+`g ls-tree -r -l -z "$1"`, now)
	if err != nil {
		return "", err
	}
	return newLine(all, append(strings.Split(held, "\x00"), tracked...), output), nil
}

// newLine names the folders of what held lacks of all ("mode type sha size\tfile"), when that is over a bound.
func newLine(all string, held, output []string) string {
	has := map[string]bool{}
	for _, f := range held {
		has[f] = true
	}
	size, diff := map[string]int{}, &strings.Builder{}
	for _, e := range strings.Split(all, "\x00") {
		meta, file, _ := strings.Cut(e, "\t")
		if f := strings.Fields(meta); len(f) == 4 && !has[file] {
			n := 0
			fmt.Sscan(f[3], &n) // "-", a nested repository, is 0
			size[file] = n
			fmt.Fprintf(diff, ":000000 %s 0 %s A\x00%s\x00", f[0], f[2], file)
		}
	}
	entries, _ := turnEntries(diff.String(), held, output)
	folders, total, count := map[string]int{}, 0, 0
	for _, e := range strings.Split(entries, "\x00") {
		_, file, found := strings.Cut(e, "\t")
		if !found {
			continue
		}
		name, parts := file, strings.Split(file, "/")
		if len(parts) > 1 {
			name = strings.Join(parts[:min(2, len(parts)-1)], "/") + "/"
		}
		folders[name] += size[file]
		total, count = total+size[file], count+1
	}
	if total <= newBytes && count <= newFiles {
		return ""
	}
	names := slices.Sorted(maps.Keys(folders))
	slices.SortStableFunc(names, func(a, b string) int { return folders[b] - folders[a] })
	for i, name := range names {
		names[i] = name + " " + megabytes(folders[name])
	}
	return fmt.Sprintf("%s (%d files, %s): %s; move it out of the project or into its ignore rules", NewFilesNote, count, megabytes(total), named(names))
}

func megabytes(n int) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

// stateScript gives the commit of the files as they were last saved or brought in, and the files as they are now.
const stateScript = imageShell + `head=$1
next=$(have refs/underswell/next || true)
if [ -n "$next" ] && g merge-base --is-ancestor "$next" "$head" 2>/dev/null; then
` + savedScript + `fi
seen=$(have refs/underswell/seen) || seen=$(g merge-base HEAD "$head" 2>/dev/null) || seen=$(have HEAD)
echo "$seen $(files "$seen")"
`

// commitScript merges into the folder's commit ($1) what the entries on stdin change in the files of $2; $3 are
// the files now. Its first line: nothing (no change), "conflict" (the files follow), "same" (the folder has all of
// it) or "made COMMIT FILES" with the bundle below.
const commitScript = imageShell + `export GIT_INDEX_FILE=/tmp/uw-save.index
rm -f "$GIT_INDEX_FILE"
g read-tree "$2"
g update-index -z --index-info
tree=$(g write-tree)
rm -f "$GIT_INDEX_FILE"
[ "$tree" != "$(g rev-parse "$2^{tree}")" ] || exit 0
common=$(g commit-tree "$2^{tree}" -m common)
ours=$(g commit-tree "$1^{tree}" -p "$common" -m ours)
theirs=$(g commit-tree "$tree" -p "$common" -m theirs)
if merged=$(g merge-tree --write-tree "$ours" "$theirs"); then :; else
	code=$?
	[ $code = 1 ] || exit $code
	echo conflict
	printf '%s\n' "$merged" | sed -n 's/^[0-7]* [0-9a-f]* [123]\t//p' | sort -u
	exit 0
fi
tree=$(printf '%s\n' "$merged" | head -n 1)
if [ "$tree" = "$(g rev-parse "$1^{tree}")" ]; then
	g update-ref refs/underswell/seen "$(g commit-tree "$3" -m seen)"
	echo same
	exit 0
fi
commit=$(printf '%s\n' "$UW_MESSAGE" | g commit-tree "$tree" -p "$1" -F -)
g update-ref refs/underswell/next "$commit"
g update-ref refs/underswell/next-seen "$(g commit-tree "$3" -m seen)"
g diff-tree -r --no-renames --name-only "$1" "$tree" >/tmp/uw-save.names
echo "made $commit $(wc -l </tmp/uw-save.names)"
g bundle create --quiet - "$1..refs/underswell/next"
`

// takeScript takes the commit of the bundle on stdin into the folder, and then names which of the other
// arguments the folder does not have. $2 and $3 are the HEAD and the branch that the commit was made for: with
// others it takes nothing and says "moved". Underswell runs no filter program of the folder: with one in the
// repository's configuration (see internal/deliver/obstacle.go), or one that a changed file names, it takes nothing
// and says "filtered". The branch's own merge options do not count, and HEAD must be the commit afterwards.
const takeScript = gitShell + `bundle=$(mktemp)
cat >"$bundle"
cd /folder
[ "$(g rev-parse HEAD) $(g symbolic-ref -q HEAD || echo detached)" = "$2 $3" ] || { rm -f "$bundle"; echo moved; exit 0; }
g fetch --quiet --no-write-fetch-head "$bundle" refs/underswell/next
code=0
filters=$(g config --local --includes --get-regexp '^filter[.]') || code=$?
[ $code -le 1 ] || exit $code
changed=$(mktemp)
g diff-tree -r -z --no-renames --name-only HEAD "$1" >"$changed"
g check-attr -z --stdin filter <"$changed" >"$bundle"
if [ -n "$filters" ] || tr '\n\0' ' \n' <"$bundle" | awk 'NR % 3 == 0' | grep -qvx -e unspecified -e unset; then echo filtered; exit 0; fi
g merge --ff-only --no-squash --commit --no-verify-signatures --no-overwrite-ignore --quiet "$1"
[ "$(g rev-parse HEAD)" = "$1" ] || { echo "HEAD is not the commit after the merge" >&2; exit 1; }
rm -f "$bundle"
g rev-parse --short "$1"
shift 3
for f; do [ -e "$f" ] || [ -L "$f" ] || printf '%s\0' "$f"; done
`

// Remember is called on the container that the folder was just brought into.
func (d Docker) Remember(ctx context.Context, container string) error {
	nested := ""
	if partOfRepository(d.Folder) {
		nested = "nested"
	}
	if _, err := d.inImage(ctx, nil, container, nil, rememberScript, nested); err != nil {
		return err
	}
	if nested != "" || hasGit(d.Folder) {
		return nil
	}
	return d.keepBrought(ctx, container)
}

func hasGit(folder string) bool {
	_, err := os.Lstat(filepath.Join(folder, ".git"))
	return err == nil
}

// keepBrought notes the files of a folder without Git as they are in the container, which nothing has run in.
func (d Docker) keepBrought(ctx context.Context, container string) error {
	var files, parts []string
	var list func(dir string) error
	list = func(dir string) error {
		out, err := d.inImage(ctx, nil, container, nil, listScript, dir)
		if err != nil {
			return err
		}
		for _, entry := range strings.Split(out, "\x00") {
			switch {
			case entry == "":
			case strings.HasSuffix(entry, "/"):
				if err := list(dir + entry); err != nil {
					return err
				}
			case dir == "":
				files = append(files, entry)
			default:
				parts = append(parts, dir+entry)
			}
		}
		return nil
	}
	if err := list(""); err != nil {
		return err
	}
	if len(parts) > 0 { // the folder's own ignore rules hold in the parts too
		out, err := d.inImage(ctx, strings.NewReader(strings.Join(parts, "\x00")+"\x00"), container, nil, ignoredScript)
		if err != nil {
			return err
		}
		ignored := strings.Split(out, "\x00")
		files = append(files, slices.DeleteFunc(parts, func(f string) bool { return slices.Contains(ignored, f) })...)
	}
	all := ""
	if len(files) > 0 {
		all = strings.Join(files, "\x00") + "\x00"
	}
	_, err := d.inImage(ctx, strings.NewReader(all), container, nil, broughtScript)
	return err
}

// Adopt is called on the container that the folder's new repository was just copied into. counted says that the
// image did not say what was brought, so that what the agent changed before now is not counted.
func (d Docker) Adopt(ctx context.Context, container string) (counted bool, err error) {
	out, err := d.inImage(ctx, nil, container, nil, adoptScript)
	return strings.TrimSpace(out) == "now", err
}

// partOfRepository says whether folder has no .git of its own and lies under one that has.
func partOfRepository(folder string) bool {
	for dir := folder; folder != ""; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir != folder
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return false
}

func (d Docker) inImage(ctx context.Context, stdin io.Reader, container string, env []string, script string, args ...string) (string, error) {
	a := []string{"exec", "--interactive", "--user=0:0"}
	for _, e := range env {
		a = append(a, "--env="+e)
	}
	return d.run(ctx, stdin, append(append(a, container, "sh", "-c", script, "sh"), args...)...)
}

// inFolder runs the script in a container of the base image that has the folder at /folder and no network.
func (d Docker) inFolder(ctx context.Context, stdin io.Reader, folder string, readOnly bool, script string, args ...string) (string, error) {
	fields := []string{"type=bind", "source=" + folder, "target=/folder"}
	if readOnly {
		fields = append(fields, "readonly")
	}
	mount := &strings.Builder{}
	w := csv.NewWriter(mount)
	w.Write(fields)
	w.Flush()
	a := []string{"run", "--rm", "--interactive", "--network=none", "--user=0:0", "--mount=" + strings.TrimSuffix(mount.String(), "\n"),
		"--entrypoint=sh", d.helper(), "-c", script, "sh"}
	return d.run(ctx, stdin, append(a, args...)...)
}

// FolderOf is the folder that the image's label names, "" for none.
func (d Docker) FolderOf(ctx context.Context, image string) string {
	out, err := d.run(ctx, nil, "image", "inspect", "--format", `{{with index .Config.Labels "`+LabelFolder+`"}}{{.}}{{end}}`, image)
	folder, bad := base64.StdEncoding.DecodeString(strings.TrimSpace(out))
	if err != nil || bad != nil {
		return ""
	}
	return string(folder)
}

// SaveGit commits into folder what image changed since the folder and it had the same commit. words are what the
// user said: only whether there are any is told in Git. It gives the lines to tell the user, and the project's image from now on: a new one when a commit
// was made, which holds it. It never fails the job: what was not saved stays in the image for the next turn.
func (d Docker) SaveGit(ctx context.Context, project, image, folder, words string) (next string, lines []string) {
	next, lines, moved := d.saveOnce(ctx, project, image, folder, words)
	if moved { // made once more, for where the folder is now
		next, lines, moved = d.saveOnce(ctx, project, next, folder, words)
	}
	if moved {
		lines = []string{"not saved in Git: your folder's branch or last commit changed while it was being saved; the work stays in the project's image and the next passed turn saves it"}
	}
	return next, lines
}

// saveOnce is one try of SaveGit; moved says that the folder is no longer where the commit was made for.
func (d Docker) saveOnce(ctx context.Context, project, image, folder, words string) (next string, lines []string, moved bool) {
	next = image
	not := func(why string) (string, []string, bool) {
		return next, []string{"not saved in Git: " + why + "; the work stays in the project's image"}, false
	}
	out, err := d.inFolder(ctx, nil, folder, true, folderScript)
	if err != nil {
		return not("the folder " + folder + " could not be read (" + lastWords(err) + ")")
	}
	who := strings.Split(strings.TrimRight(out, "\n"), "\n")

	all, err := d.images(ctx, project)
	if err != nil {
		return not(lastWords(err))
	}
	at := slices.IndexFunc(all, func(i Image) bool { return i.ID == image })
	if at < 0 {
		return not("the image of this turn is not there")
	}
	box := d.name("save-" + project)
	if err := d.Clear(ctx, box); err != nil {
		return not(err.Error())
	}
	if err := d.Start(ctx, image, box, Limits{Offline: true}, nil, nil); err != nil {
		return not(lastWords(err))
	}
	defer d.Kill(context.WithoutCancel(ctx), box)

	if len(who) != 4 { // no .git of its own: the first turn of a folder without Git, or a part of a repository
		out, err := d.inImage(ctx, nil, box, nil, `[ ! -e `+inRepository+` ] || echo nested`)
		if err != nil || strings.TrimSpace(out) == "" {
			return next, nil, false
		}
		return not(folder + " is a part of a larger Git repository, and Underswell commits only in a folder that has its own")
	}
	head := who[0]

	env := []string{"GIT_AUTHOR_NAME=" + who[2], "GIT_AUTHOR_EMAIL=" + who[3]}
	if out, err = d.inImage(ctx, nil, box, env, lookScript, head); err != nil {
		return not(lastWords(err))
	}
	switch look := strings.Fields(out); {
	case len(look) == 0:
		return next, nil, false // the image has no Git
	case look[0] == "need":
		known := ""
		if len(look) > 1 {
			known = look[1]
		}
		bundle, err := d.inFolder(ctx, nil, folder, true, bundleScript, known)
		if err == nil {
			_, err = d.inImage(ctx, strings.NewReader(bundle), box, env, fetchScript)
		}
		if err != nil {
			return not("your folder's new commits could not be read (" + lastWords(err) + ")")
		}
	}
	if out, err = d.inImage(ctx, nil, box, env, stateScript, head); err != nil {
		return not(lastWords(err))
	}
	state := strings.Fields(out)
	if len(state) != 2 {
		return not("Git's answer in the project's container could not be read")
	}
	seen, now := state[0], state[1]
	changed, err := d.inImage(ctx, nil, box, nil, imageShell+`g diff-tree -r -z --no-renames "$1" "$2"`, seen, now)
	if err != nil {
		return not(lastWords(err))
	}
	tracked, err := d.inImage(ctx, nil, box, nil, imageShell+`g ls-tree -r -z --name-only "$1"`, head)
	if err != nil {
		return not(lastWords(err))
	}
	ignored, err := d.inImage(ctx, nil, box, nil, imageShell+`GIT_INDEX_FILE=/tmp/uw-save.index g ls-files -z --others --ignored --exclude-standard --directory; rm -f /tmp/uw-save.index`)
	if err != nil {
		return not(lastWords(err))
	}
	commands, _ := d.Commands(ctx, image) // without them only the usual names are known
	over, err := d.tooMuchNew(ctx, box, seen, now, strings.Split(tracked, "\x00"), commands.Output)
	if err != nil {
		return not(lastWords(err))
	}
	if over != "" {
		return not(over)
	}
	entries, left := turnEntries(changed, strings.Split(tracked, "\x00"), commands.Output)

	message := firstMessage
	if strings.TrimSpace(words) != "" {
		message = workMessage
	}
	out, err = d.inImage(ctx, strings.NewReader(entries), box, append(slices.Clone(env), "UW_MESSAGE="+message), commitScript, head, seen, now)
	if err != nil {
		return not(lastWords(err))
	}
	answer, bundle, _ := strings.Cut(out, "\n")
	// keep makes the container the project's newest image.
	keep := func() error {
		kept, err := d.commit(ctx, box, project, all[at].Checked, all[at].same())
		if err == nil && all[at].Passed {
			err = d.MarkPassed(ctx, project, kept)
		}
		if err == nil {
			next = kept
		}
		return err
	}
	said := strings.Fields(answer)
	switch {
	case len(said) == 0:
		return next, []string{"nothing new to save in Git"}, false
	case said[0] == "conflict":
		return not("the work changed what you changed, in " + named(strings.Split(strings.TrimRight(bundle, "\n"), "\n")) +
			"; nothing in your folder was changed: tell the agent how those files should read, or to take its change back, and the next passed turn saves it")
	case said[0] == "same":
		if err := keep(); err != nil {
			return not("the image could not note it (" + lastWords(err) + ")")
		}
		return next, []string{"nothing new to save in Git"}, false
	case len(said) != 3 || said[0] != "made":
		return not("Git's answer in the project's container could not be read")
	}
	commit, count := said[1], said[2]
	names := strings.FieldsFunc(ignored, func(r rune) bool { return r == 0 })
	names = append(names[:min(len(names), savedLooked)], left...)
	// The image holds the commit before the folder can have it: whatever happens next, the two can find each other.
	if err := keep(); err != nil {
		return not("the image could not keep the commit (" + lastWords(err) + ")")
	}
	out, err = d.inFolder(ctx, strings.NewReader(bundle), folder, false, takeScript, append([]string{commit, head, who[1]}, names...)...)
	if err != nil {
		return not(refusal(err))
	}
	switch strings.TrimSpace(out) {
	case "moved":
		return next, nil, true
	case "filtered":
		return not("your repository has a Git filter (such as LFS) for files here, which Underswell does not run; nothing in your folder was changed")
	}
	short, missing, _ := strings.Cut(out, "\n") // the commit's short hash, then each name with a zero byte after it
	word := "files"
	if count == "1" {
		word = "file"
	}
	lines = []string{fmt.Sprintf("saved in Git: %s, %s %s", short, count, word)}
	if out := strings.FieldsFunc(missing, func(r rune) bool { return r == 0 }); len(out) > 0 {
		lines = append(lines, "not in Git (ignored, or secrets, installed packages or build output): "+named(quoted(out)))
	}
	// Noted at once: a reset of this commit must not bring it back. If this fails, the next turn finds the commit
	// in the folder, as long as it is there.
	_, err = d.inImage(ctx, nil, box, env, imageShell+savedScript)
	if err == nil {
		err = keep()
	}
	if err != nil {
		lines = append(lines, "the project's image could not note that it is saved ("+lastWords(err)+")")
	}
	return next, lines, false
}

// turnEntries are the lines of update-index --index-info for what diff-tree says, and the new
// files that stay out, each folder once.
func turnEntries(diff string, tracked, output []string) (entries string, left []string) {
	has := map[string]bool{}
	for _, f := range tracked {
		has[f] = true
	}
	built := slices.Collect(maps.Keys(OutputNames(output)))
	if !has[".gitignore"] {
		built = append(built, UsualOutput...)
	}
	removed, added := &strings.Builder{}, &strings.Builder{}
	for fields := strings.Split(diff, "\x00"); len(fields) >= 2; fields = fields[2:] {
		f, file := strings.Fields(fields[0]), fields[1] // ":old new oldsha newsha status"
		if len(f) != 5 {
			continue
		}
		mode, sha := f[1], f[3]
		switch {
		case mode == "000000":
			if !has[file] {
				continue
			}
			fmt.Fprintf(removed, "0 %s\t%s\x00", sha, file)
		case !has[file] && (mode == "160000" || Installed(file) || SecretFile(file) || privateName(file) || OutputFile(file, built) != ""):
			if out := OutputFile(file, built); out != "" {
				left = append(left, out)
			} else {
				left = append(left, ShortLeft(file))
			}
			continue
		default:
			fmt.Fprintf(added, "%s %s\t%s\x00", mode, sha, file)
		}
	}
	slices.Sort(left)
	return removed.String() + added.String(), slices.Compact(left)
}

// privateName is the name of a private key, whose content is not at hand here.
func privateName(file string) bool {
	base := path.Base(file)
	return strings.HasPrefix(base, "id_") && path.Ext(base) == ""
}

// refusal says why the fast-forward did not happen, with the files that Git names.
func refusal(err error) string {
	var files []string
	for _, line := range strings.Split(err.Error(), "\n") {
		if name, found := strings.CutPrefix(line, "\t"); found {
			files = append(files, name)
		}
	}
	if len(files) == 0 {
		return "Git did not take it into the folder (" + lastWords(err) + ")"
	}
	return "your folder has its own changes or files where the work writes (" + named(files) +
		"): commit them or put them aside (git stash -u) and the next passed turn saves it"
}

// quoted quotes a name that could break the line or turn the text around. Not for the names in Git's own words: those
// Git has quoted.
func quoted(files []string) []string {
	files = slices.Clone(files)
	for i, f := range files {
		if !utf8.ValidString(f) || strings.ContainsFunc(f, func(r rune) bool {
			return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp)
		}) {
			files[i] = strconv.Quote(f)
		}
	}
	return files
}

func named(files []string) string {
	s := strings.Join(files[:min(len(files), savedNamed)], ", ")
	if n := len(files) - savedNamed; n > 0 {
		s += fmt.Sprintf(" and %d more", n)
	}
	return s
}

// lastWords is the last line of what an error says.
func lastWords(err error) string {
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	return lines[len(lines)-1]
}
