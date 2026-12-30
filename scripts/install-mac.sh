#!/bin/sh
# Installs Underswell on a Mac with an Apple chip, in a Linux of its own made by Lima (Apache-2.0):
#   curl -fsSL @URL@/install-mac.sh | sh
# It looks at each part first and makes what is missing: run it again after an error.
# It replaces nothing that is not its own. Lima asks for nothing: its INFO lines pass by for minutes.
# UNDERSWELL_TTY is for the tests only: the file that the word of --remove is read from.
set -eu
url="${UNDERSWELL_RELEASE_URL:-@URL@}"
uw="$HOME/.underswell"
say() { echo "underswell: $*"; }
stop() { echo "underswell: STOP: $*" >&2; exit 1; }

held="$uw/lock"
unlock() { [ "$(cat "$held/pid" 2> /dev/null)" != $$ ] || { rm -f "$held/pid"; rmdir "$held"; }; }
lock() {   # one installation or removal at a time
  if ! mkdir "$held" 2> /dev/null; then
    busy="another installation is running; this one changed nothing. If none runs, delete the folder $held and run the same line again."
    pid="$(cat "$held/pid" 2> /dev/null)" || pid=
    # a lock whose process is gone is renamed away: only one can win that
    [ -n "$pid" ] && ! kill -0 "$pid" 2> /dev/null && mv "$held" "$held.$$" 2> /dev/null || stop "$busy"
    [ "$(cat "$held.$$/pid" 2> /dev/null)" = "$pid" ] || { mv "$held.$$" "$held"; stop "$busy"; }
    rm -f "$held.$$/pid"
    rmdir "$held.$$"
    mkdir "$held" 2> /dev/null || stop "$busy"
  fi
  echo $$ > "$held/pid"
  trap unlock EXIT
  trap 'exit 1' INT TERM HUP
}

no_links() {   # a link would send a write or a removal to somewhere else
  for p in '' /lock /lock/pid /made.txt /made.txt.new /lima.tar.gz /lima.part /lima-2.3.2 /underswell.yaml /.DS_Store /l /l/underswell /l/_config /l/_networks /l/_disks /bin /bin/underswell /bin/underswell.new /folders; do
    [ ! -L "$uw$p" ] || stop "$uw$p is a symbolic link; nothing was changed. Move it away, then run the same line again."
  done
}

# the folder is ours only by made.txt, which is written first
head="The Underswell installer made this folder."
ours() {
  made="$(cat "$uw/made.txt")" || return 1
  [ "$made" = "$head
being made" ] || [ "$made" = "$head
finished" ]
}
record() {
  printf '%s\n%s\n' "$head" "$1" > "$uw/made.txt.new" && mv "$uw/made.txt.new" "$uw/made.txt" || stop "$uw/made.txt could not be written"
}
looked() {
  [ -e "$uw" ] || return 0
  if [ -e "$uw/made.txt" ]; then
    ours || stop "$uw/made.txt is not what this installer writes; nothing was changed. Move the folder $uw away, then run the same line again."
    return 0
  fi
  n="$(ls -A "$uw")" && n="$(printf '%s\n' "$n" | awk '$0 != "" && $0 != "lock" && $0 != "made.txt.new" { n++ } END { print n + 0 }')" || stop "$uw could not be read; nothing was changed"
  [ "$n" = 0 ] || stop "the folder $uw was not made by this installer; nothing was changed. Move it away, then run the same line again."
}

fetch_lima() {   # Lima in our own folder, taken only with the SHA-256 that is written here
  lima="$uw/lima-2.3.2"
  limactl="$lima/bin/limactl"
  export LIMA_HOME="$uw/l"
  [ ! -x "$limactl" ] || return 0
  say "downloading Lima 2.3.2 (53 MB)"
  from=https://github.com/lima-vm/lima/releases/download/v2.3.2
  curl --proto '=https' -fsSL -o "$uw/lima.tar.gz" "$from/lima-2.3.2-Darwin-arm64.tar.gz" || stop "Lima could not be downloaded; run the same line again"
  sum="$(shasum -a 256 "$uw/lima.tar.gz")"
  [ "${sum%% *}" = 40fcf4757d218735382c25ac69b82eb6cff87e85f55eb476352372080d92cf51 ] || stop "the download of Lima is not the expected file; nothing was unpacked. Run the same line again."
  rm -rf "$uw/lima.part" "$lima"
  mkdir "$uw/lima.part"
  tar -xzf "$uw/lima.tar.gz" -C "$uw/lima.part" || stop "Lima could not be unpacked; run the same line again"
  mv "$uw/lima.part" "$lima"
  rm -f "$uw/lima.tar.gz"
}

write_machine() {
  cpus="$(sysctl -n hw.ncpu)"
  memory=$(( $(sysctl -n hw.memsize) / 2147483648 ))
  [ "$memory" -ge 4 ] || memory=4
  cat > "$uw/underswell.yaml" <<Y
minimumLimaVersion: "2.3.0"
vmType: vz
arch: aarch64
images:
- location: "https://cloud-images.ubuntu.com/releases/noble/release-20261213/ubuntu-24.04-server-cloudimg-arm64.img"
  arch: aarch64
  digest: "sha256:ea34206e23c020547e9545654f3ac9369bfd6e02b5d29e0686b143a14cbe73a7"
cpus: $cpus
memory: ${memory}GiB
disk: 100GiB
user: {name: underswell}
mountType: virtiofs
mounts:
- location: "$HOME"
  writable: true
containerd: {system: false, user: false}
ssh: {loadDotSSHPubKeys: false, forwardAgent: false}
Y
}

machine() {   # "being made" with no machine goes on; with one, it was cut while it was made
  if [ -e "$LIMA_HOME/underswell" ]; then
    [ "$(sed -n 2p "$uw/made.txt")" = finished ] || stop "the machine underswell is not recorded as finished (cut while it was made); nothing in it was changed. If it holds nothing of yours, remove it with: curl -fsSL $url/install-mac.sh | sh -s -- --remove   Then run the same line again."
    state="$("$limactl" list --format '{{.Status}}' underswell)"
    [ "$state" = Running ] || "$limactl" start --tty=false underswell < /dev/null || stop "the machine did not start. Restart the Mac, then run the same line again."
    return 0
  fi
  record "being made"
  write_machine
  say "making the machine: it downloads Ubuntu (some minutes)"
  "$limactl" start --name=underswell --tty=false "$uw/underswell.yaml" < /dev/null || stop "the machine could not be made. Read the lines above, then run the same line again."
  record finished
}

inside() { "$limactl" shell --workdir / underswell "$@"; }

install_docker() {   # as root in the machine; it installs only what is missing
  inside sudo sh -s <<'ROOT' || stop "Docker could not be installed. Look at the lines above, then run the same line again."
set -eu
grep -qw "$(hostname)" /etc/hosts || echo "127.0.1.1 $(hostname)" >> /etc/hosts
missing=
for p in ca-certificates curl git uidmap dbus-user-session docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin docker-ce-rootless-extras qemu-user-static binfmt-support; do
  dpkg -s "$p" 2> /dev/null | grep -q '^Status: install ok installed$' || missing="$missing $p"
done
if [ -n "$missing" ]; then
  echo "installing Docker from docker.com (some minutes)"
  export DEBIAN_FRONTEND=noninteractive
  apt() { apt-get "$@" > /var/log/underswell-apt.log 2>&1 || { tail -n 5 /var/log/underswell-apt.log; exit 1; }; }
  dpkg --configure -a > /dev/null 2>&1 || true   # after a cut installation
  if ! command -v curl > /dev/null; then apt update; apt install -y ca-certificates curl; fi
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  . /etc/os-release
  echo "deb [arch=arm64 signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $VERSION_CODENAME stable" > /etc/apt/sources.list.d/docker.list
  apt update
  apt install -y $missing
fi
systemctl disable --now docker.service docker.socket > /dev/null 2>&1 || true
loginctl enable-linger underswell
cat > /etc/profile.d/underswell.sh <<'P'
if [ "$(id -un)" = underswell ]; then
  export XDG_RUNTIME_DIR="/run/user/$(id -u)" PATH="$HOME/.local/bin:$PATH"
  export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/docker.sock"
  unset DOCKER_CONTEXT
fi
P
ROOT
}

install_underswell() {   # as the machine's user; the braces make bash read the whole script first
  inside bash -ls -- "$url" <<'USER' || stop "Underswell did not start. Look at the lines above, then run the same line again. If they say that the port is in use, choose another first: LIMA_HOME=$LIMA_HOME $limactl shell underswell bash -lc 'underswell port 7431'"
{
set -euo pipefail
for i in $(seq 1 30); do [ -S "$XDG_RUNTIME_DIR/bus" ] && break; sleep 1; done
systemctl --user is-enabled docker > /dev/null 2>&1 || dockerd-rootless-setuptool.sh install > "$HOME/.docker-setup.log" 2>&1 || { tail -n 8 "$HOME/.docker-setup.log"; exit 1; }
systemctl --user start docker
curl -fsSL --proto '=https,file' --proto-redir '=https' "$1/install.sh" -o "$HOME/.underswell-install.sh"
# an installed command is not replaced: the end says how to switch to this release
UNDERSWELL_RELEASE_URL="$1" sh "$HOME/.underswell-install.sh" | sed '/^next: underswell upgrade /d'
underswell up
set +e   # Ubuntu's own ~/.bash_logout runs at this end, and it fails where there is no screen to clear
exit 0
}
USER
}

plist="$HOME/Library/LaunchAgents/io.lima-vm.autostart.underswell.plist"
# ours: Lima's label, and a program under our folder or our folder as its LIMA_HOME
key() { plutil -extract "$1" raw -o - "$plist" 2> /dev/null; }
plist_ours() {
  [ "$(key Label)" = io.lima-vm.autostart.underswell ] || return 1
  case "$(key ProgramArguments.0)" in "$uw"/*) return 0 ;; esac
  [ "$(key EnvironmentVariables.LIMA_HOME)" = "$uw/l" ]
}
# Lima starts, stops and removes through this file by the machine's name alone
check_start() {
  [ ! -e "$plist" ] || plist_ours || stop "$plist is there and is not ours; nothing was changed. Move it away, then run the same line again."
}
line='export PATH="$HOME/.underswell/bin:$PATH" # added by the Underswell installer'

at_sign_in() {
  check_start
  "$limactl" autostart enable underswell < /dev/null || stop "the start at your sign-in could not be set. Run the same line again."
  for f in "$HOME/.zprofile" "$HOME/.bash_profile"; do
    [ -e "$f" ] || [ "$f" = "$HOME/.zprofile" ] || continue
    ! grep -qxF "$line" "$f" 2> /dev/null || continue
    [ -z "$(tail -c 1 "$f" 2> /dev/null)" ] || echo >> "$f"
    echo "$line" >> "$f"
  done
}

mac_command() {   # underswell on the Mac: it runs the one in the machine, in the same folder
  mkdir -p "$uw/bin"
  cat > "$uw/bin/underswell.new" <<'C'
#!/bin/sh
# made by the Underswell installer
export LIMA_HOME="$HOME/.underswell/l"
stop() { echo "underswell: STOP: $*" >&2; exit 1; }
dir="$(pwd -P)"
home="$(cd "$HOME" && pwd -P)"
shared=
while IFS= read -r root; do
  [ -z "$root" ] || case "$dir/" in "$root"/*) shared=yes ;; esac
done <<R
$home
$(cat "$HOME/.underswell/folders" 2> /dev/null)
R
[ -n "$shared" ] || stop "this folder is not shared with Underswell's machine: $dir. Share it with: install-mac.sh --folder"
ls "$dir" > /dev/null 2>&1 || stop "macOS refuses this folder: $dir. Allow it in System Settings, Privacy & Security, Files and Folders"
exec "$HOME/.underswell/lima-2.3.2/bin/limactl" shell --workdir "$dir" underswell bash -lc 'exec underswell "$@"' underswell "$@"
C
  chmod 755 "$uw/bin/underswell.new" && mv "$uw/bin/underswell.new" "$uw/bin/underswell" || stop "the command underswell could not be written. Run the same line again."
}

console() {   # asks the port from the Mac itself: what listens there, and does it answer
  out="$(inside bash -lc 'underswell port' < /dev/null)" || stop "the port of the console could not be read. Run the same line again."
  port="$(echo "$out" | awk '{for (i = 1; i < NF; i++) if ($i == "port:") {print $(i+1); exit}}')"
  port="${port%%[!0-9]*}"
  [ -n "$port" ] || stop "the port of the console could not be read. Run the same line again."
  out="$(inside bash -lc 'underswell status' < /dev/null)" || stop "Underswell runs, but its state could not be read. Run the same line again."
  new=
  ! printf '%s\n' "$out" | grep -qxF 'project: none; next: underswell project add [NAME] FOLDER' || new=yes
  page="http://127.0.0.1:$port/console/sign-in"
  out="$(inside bash -lc 'underswell console' < /dev/null)" || out=
  ! printf '%s\n' "$out" | grep -q '^console: sha256:' || page="http://127.0.0.1:$port/app/"
  tries=0
  answer=
  while [ -z "$answer" ] && [ $tries -lt 30 ]; do
    rc=0
    code="$(curl -s -o /dev/null -m 2 -w '%{http_code}' "$page")" || rc=$?
    # before the first project it listens and has no page: an empty reply (52)
    if [ "$rc $code" = "0 200" ] || { [ -n "$new" ] && [ $rc = 52 ]; }; then
      answer=yes
    else
      tries=$((tries + 1))
      sleep 2
    fi
  done
  seen="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -Fc 2> /dev/null)" || seen=
  other="$(printf '%s\n' "$seen" | grep '^c' | grep -vx climactl | head -n 1)" || other=
  [ -z "$other" ] || stop "the program ${other#c} of this Mac listens on port $port: close it, then run the same line again"
  [ -n "$answer" ] || stop "Underswell runs, but this Mac gets no good answer from $page. Restart the Mac, then run the same line again."
  if printf '%s\n' "$seen" | grep -qx climactl; then
    say "installed. Next, in a new window of Terminal:"
  else
    say "WARNING: lsof could not show what listens on port $port of this Mac. Next, in a new window of Terminal:"
  fi
  echo "  underswell up"
  say "then open in your browser the address that it shows last: the page goes with you, step by step, through your password, your provider and your project"
  say "later the console is at $page"
}

newer() {   # the release of the line is placed beside an installed one: only underswell upgrade switches to it
  out="$(inside bash -lc 'grep ^version= ~/.underswell-install.sh; underswell version' < /dev/null)" || stop "the version that runs could not be read. Run the same line again."
  line="$(echo "$out" | awk -F'"' '/^version=/ {print $2}')"
  runs="$(echo "$out" | awk 'NF == 2 && $1 == "underswell" {print $2}')"
  [ -z "$line" ] || [ -z "$runs" ] || [ "$line" = "$runs" ] ||
    say "Underswell still runs $runs; to switch to $line, in a new window of Terminal type: underswell upgrade $line"
}

check_mac() {   # only looks
  ok=no
  case "$HOME" in *[\"\'\&\<\>]*) stop "the name of your home folder holds a quote, &, < or >: $HOME" ;; esac
  case "$url" in
    *[!A-Za-z0-9._~:/%+-]*) ;;
    https://?*|file:///?*) ok=yes ;;
  esac
  [ $ok = yes ] || stop "UNDERSWELL_RELEASE_URL must be a plain https:// address (or file:/// for a trial); the one given is not, and was not used"
  [ "$(uname -s) $(uname -m)" = "Darwin arm64" ] || stop "this needs a Mac with an Apple chip"
  [ "$(id -u)" != 0 ] || stop "run it as yourself, without sudo"
  v="$(sw_vers -productVersion)"
  [ "${v%%.*}" -ge 13 ] || stop "this needs macOS 13 or newer; this Mac has $v"
  sock="$uw/l/underswell/ssh.sock.1234567890123456"   # Lima's longest socket
  [ "$(printf %s "$sock" | wc -c)" -lt 104 ] || stop "the name of your home folder is too long for Underswell's machine: $HOME"
  if [ ! -e "$uw/l/underswell" ]; then
    free="$(df -Pk "$HOME" | awk 'NR==2 {print $4}')"
    [ "$free" -ge 20971520 ] || stop "20 GB of free disk space are needed"
  fi
}

remove() {   # only what this installer made: its machine, and the files named here
  [ -e "$uw" ] || { say "nothing to remove"; return 0; }
  looked
  [ -e "$uw/made.txt" ] || { say "nothing to remove"; return 0; }
  lock
  check_start
  export LIMA_HOME="$uw/l"
  limactl="$uw/lima-2.3.2/bin/limactl"
  [ ! -e "$LIMA_HOME/underswell" ] || [ -x "$limactl" ] || stop "Lima is gone from $uw: run the line without --remove first, then this one again."
  say "this removes Underswell WITH the projects, tasks and sessions kept in its machine. Your folders stay."
  printf '%s' "Write remove to go on: "
  word=
  read -r word < "${UNDERSWELL_TTY:-/dev/tty}" || word=
  [ "$word" = remove ] || stop "nothing was removed"
  no_links
  looked
  check_start
  if [ -e "$LIMA_HOME/underswell" ]; then
    [ ! -e "$plist" ] || "$limactl" autostart disable underswell < /dev/null || say "the start at your sign-in could not be ended"
    # disabled is not ended: launchd would start the machine again while it goes, and make its folder anew
    launchctl bootout "gui/$(id -u)/io.lima-vm.autostart.underswell" 2> /dev/null || true
    "$limactl" delete -f underswell < /dev/null || stop "the machine could not be removed; nothing else was. Run the same line again."
  fi
  rm -f "$plist"
  for f in "$HOME/.zprofile" "$HOME/.bash_profile"; do
    [ -e "$f" ] || continue
    rc=0
    grep -qxF "$line" "$f" || rc=$?
    [ $rc != 1 ] || continue
    [ $rc = 0 ] || stop "$f could not be read; it was not changed"
    kept="$(mktemp "$uw/profile.XXXXXX")" || stop "no temporary file could be made in $uw; $f was not changed"
    grep -vxF "$line" "$f" > "$kept" || rc=$?
    # 1: no other line was in it; the copy gets a name of its own
    saved=
    [ $rc -le 1 ] && saved="$(mktemp "$f.before-underswell-XXXXXX")" && cp -p "$f" "$saved" || { rm -f "$kept" ${saved:+"$saved"}; stop "$f could not be read or saved; it was not changed"; }
    say "your $f is saved as $saved"
    cat "$kept" > "$f"   # written over, so that its owner and mode stay
    rm -f "$kept"
  done
  rm -rf "$uw/lima-2.3.2" "$uw/lima.part"
  rm -f "$uw/bin/underswell" "$uw/bin/underswell.new"
  rmdir "$uw/bin" 2> /dev/null || true
  rm -f "$uw/underswell.yaml" "$uw/lima.tar.gz" "$uw/made.txt.new" "$uw/made.txt" "$uw/.DS_Store" "$uw/folders"
  rm -rf "$uw/l/_config" "$uw/l/_networks"   # Lima's own leftovers
  rmdir "$uw/l/_disks" 2> /dev/null || true
  rmdir "$uw/l" 2> /dev/null || true
  unlock
  if rmdir "$uw" 2> /dev/null; then
    say "removed"
  else
    say "removed; kept in $uw, as this installer did not make it: $(cd "$uw" && find . -mindepth 1 -maxdepth 2 | sed 's|^\./||' | tr '\n' ' ')"
  fi
}

share() {   # one more folder of the Mac that the machine sees
  looked
  [ -e "$uw/made.txt" ] && [ "$(sed -n 2p "$uw/made.txt")" = finished ] || stop "Underswell is not installed: run the line without --folder first"
  folder="$(cd "$1" 2> /dev/null && pwd -P)" || stop "there is no folder $1, or macOS refuses it; nothing was changed"
  case "$folder" in /|*[\"\\]*|*'{{'*) stop "this folder cannot be shared: $folder" ;; esac
  [ "$(printf %s "$folder" | wc -l)" -eq 0 ] || stop "this folder cannot be shared: its name has two lines"
  while IFS= read -r root; do
    [ -z "$root" ] || case "$folder/" in "$root"/*) say "$folder is already shared; nothing was changed"; return 0 ;; esac
  done <<R
$(cd "$HOME" && pwd -P)
$(cat "$uw/folders" 2> /dev/null)
R
  lock
  check_start
  export LIMA_HOME="$uw/l"
  limactl="$uw/lima-2.3.2/bin/limactl"
  state="$("$limactl" list --format '{{.Status}}' underswell)"
  if [ "$state" = Running ]; then
    busy="$(inside bash -lc 'docker ps --quiet --filter label=uw.attempt && docker ps --quiet --filter label=uw.role=open-job' < /dev/null)" || stop "it could not be seen whether a task runs; nothing was changed"
    [ -z "$busy" ] || stop "a task or a preparation is running and the restart would end it; nothing was changed. Run the same line again when it has ended."
    "$limactl" stop underswell < /dev/null || stop "the machine did not stop; nothing was changed"
  fi
  "$limactl" edit --tty=false --set ".mounts += [{\"location\": \"$folder\", \"writable\": true}]" underswell < /dev/null || stop "the folder could not be added. Run the line without --folder to start the machine."
  printf '%s\n' "$folder" >> "$uw/folders"
  "$limactl" start --tty=false underswell < /dev/null || stop "the folder is added, but the machine did not start. Restart the Mac."
  say "shared: $folder"
}

main() {
  case "${1:-}" in
    ''|--remove) ;;
    --folder) [ $# = 2 ] || stop "write one folder after --folder" ;;
    *) stop "unknown word $1: the words are --folder PATH and --remove" ;;
  esac
  no_links
  [ "${1:-}" != --remove ] || { remove; return 0; }
  [ "${1:-}" != --folder ] || { share "$2"; return 0; }
  check_mac
  say "nothing is asked of you: INFO lines of Lima, which makes the Linux, pass by for some minutes"
  looked
  check_start
  mkdir -p "$uw"
  lock
  [ -e "$uw/made.txt" ] || record "being made"
  fetch_lima
  machine
  install_docker
  install_underswell
  mac_command
  at_sign_in
  console
  newer
}
main "$@"
