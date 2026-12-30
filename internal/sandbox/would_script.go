package sandbox

// WouldScript reads what a landing would bring: sh runs it with the base as $1, the candidate as $2 and GIT_DIR as the
// candidate's repository. It takes only that repository's objects (and its list of shallow commits), into an empty
// repository of its own: no configuration, attribute, hook, filter or replaced object of the project is read, and no
// command shows content through git's diff. It writes the raw commits; for each of them what differs from the base; and
// for each of them what differs from each of its parents (all three as a length line and the bytes). Then it writes the
// old and new files of what differs from the base, without those that are only deleted, then "end". Before all of it
// stands a line with how many commits and files it asked git for: a batch whose input is cut ends with 0. A step that
// fails, or a list of commits that was not handled whole, ends it with an error and no "end".
const WouldScript = `set -eu
src=$GIT_DIR t=${TMPDIR:-/tmp}
unset GIT_DIR
git init -q --bare --template= "$t/would.git"
if [ -f "$src/shallow" ]; then cp "$src/shallow" "$t/would.git/shallow"; fi
export GIT_DIR="$t/would.git" GIT_OBJECT_DIRECTORY="$src/objects"
git cat-file -e "$1^{commit}" || exit 3
git merge-base --is-ancestor "$1" "$2" || exit 4
git rev-list "$1..$2" >"$t/c"
m=$(wc -l <"$t/c")
[ "$m" -le 200 ] || exit 6
if [ -f "$GIT_DIR/shallow" ]; then
  found=0
  grep -qxFf "$GIT_DIR/shallow" "$t/c" || found=$?
  case $found in 0) exit 5 ;; 1) ;; *) exit 7 ;; esac
fi
git cat-file --batch <"$t/c" >"$t/commits"
: >"$t/paths"
: >"$t/raw"
: >"$t/steps"
n=0
d="git diff-tree -r --raw --no-abbrev --no-renames --ignore-submodules=none"
while read -r c; do
  n=$((n+1))
  $d -z "$1" "$c" >>"$t/paths"
  $d "$1" "$c" >>"$t/raw"
  $d -m --no-commit-id -z "$c" >>"$t/steps"
done <"$t/c"
[ "$n" -eq "$m" ] || exit 7
awk '$2 != "000000" && $2 != "160000" {print $4; if ($1 != ":000000" && $1 != ":160000") print $3}' "$t/raw" >"$t/all"
sort -u "$t/all" >"$t/ids"
k=$(wc -l <"$t/ids")
echo "$m $k"
for f in "$t/commits" "$t/paths" "$t/steps"; do wc -c <"$f"; cat "$f"; done
git cat-file --batch <"$t/ids"
echo end
`
