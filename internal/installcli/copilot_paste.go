package installcli

import (
	"context"

	"underswell/internal/copilotrun"
)

// The paste: the terminal is read inside the container, so the token never passes through this
// command. $1 what is there (ours, other, none), $2 the candidate, $3 the prompt, $4 the answer to
// text that is no token. It ends 0 with a pasted candidate, 3 when the present token is kept, 4 when
// another installation's is to be used, 5 when the person leaves.
const copilotPasteScript = copilotDir + `umask 077; mkdir -p "$d" || exit 70
c="$d/token.$2"
while :; do
printf '%s ' "$3"
stty -echo 2>/dev/null
IFS= read -r t; r=$?
stty echo 2>/dev/null
echo
t=$(printf %s "$t" | tr -d ' \t\r')
[ "$r" -ne 0 ] && [ -z "$t" ] && exit 5
case "$1:$t" in
ours:) cp "$d/token" "$c" && exit 3; exit 70;;
*:) exit 5;;
other:use|other:usar) cp "$d/token" "$c" && exit 4; exit 70;;
esac
case "$t" in
github_pat_*[!A-Za-z0-9_]*) ;;
github_pat_?*) printf %s "$t" > "$c" && exit 0; exit 70;;
esac
printf '%s\n' "$4"
done`

// copilotAsk is the short question with exactly the candidate's token file: who answered, or why
// the run did not end well.
type copilotAsk func(ctx context.Context, candidate string) (answered string, why *copilotrun.Why, err error)
