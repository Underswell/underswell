package openimage

// What is asked of a machine, for showing only. Each list ends with the line foundEnd: without it the list was cut.
// Every command has its own short limit, and a value that was not got is named by a line "cut=". A tool that is not
// there is left out: that is an answer. The whole answer is cut at 16 KiB by what runs the list.
const foundEnd = "uw-end"

const linuxHead = `t() { timeout -k 1 5 "$@" </dev/null 2>/dev/null; }
`

const linuxVersion = `v=$(. /etc/os-release 2>/dev/null; echo "$PRETTY_NAME")
if [ -n "$v" ]; then echo "version=$(echo "$v ($(uname -m))" | head -c 300)"; else echo cut=version; fi
`

const linuxFound = linuxHead + linuxVersion + `if o=$(t df -Pk "$HOME"); then echo "free_kb=$(echo "$o" | awk 'NR==2{print $4}' | head -c 300)"; else echo cut=free; fi
for c in docker git go node java dotnet python3 cargo; do
  command -v $c >/dev/null || continue
  o=$(t $c $([ $c = go ] && echo version || echo --version))
  case $? in 0) echo "tool=$(echo "$o" | head -n 1 | head -c 300)" ;; *) echo "cut=$c" ;; esac
done
echo uw-end
`

// macOS has no timeout command: an alarm ends a command with status 142.
const macHead = `t() { perl -e 'alarm 5; exec @ARGV' "$@" </dev/null 2>/dev/null; }
`

const macVersion = `if v=$(t sw_vers -productVersion); then echo "version=$(echo "macOS $v ($(uname -m))" | head -c 300)"; else echo cut=version; fi
`

const macFound = macHead + macVersion + `if o=$(t df -Pk "$HOME"); then echo "free_kb=$(echo "$o" | awk 'NR==2{print $4}' | head -c 300)"; else echo cut=free; fi
for c in docker git go node java dotnet python3 cargo swift; do
  command -v $c >/dev/null || continue
  o=$(t $c $([ $c = go ] && echo version || echo --version))
  case $? in 0) echo "tool=$(echo "$o" | head -n 1 | head -c 300)" ;; *) echo "cut=$c" ;; esac
done
[ -d /Applications/Xcode.app ] && if o=$(t xcodebuild -version); then echo "tool=$(echo "$o" | head -n 1 | head -c 300)"; else echo cut=xcodebuild; fi
echo uw-end
`
