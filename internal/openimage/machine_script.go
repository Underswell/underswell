package openimage

// enterScript runs in a short container that has the key file at /uw/key: $1 the user, $2 the host, $3 the host
// fingerprint that is wanted ("" for any), then the lists of Linux, macOS and Windows ("" to ask only what and which
// version), and $7 the port when it is not 22. Its own status says where it stopped; no sentence of ssh is searched.
const enterScript = `cd /tmp || exit 1
port=$7
[ -f /uw/key ] && key=$(ssh-keygen -y -P '' -f /uw/key 2>/dev/null) || exit 14
echo "key=$(echo "$key" | ssh-keygen -l -f - | awk '{print $2}')"
# scan prints the line of the wanted fingerprint, or of the first of the three types; 1: no answer, 2: another one.
scan() {
  ssh-keyscan -T 10 -t ed25519,ecdsa,rsa ${port:+-p $port} -- "$1" 2>/dev/null | grep -v '^#' >all
  [ -s all ] || return 1
  for t in ssh-ed25519 ecdsa- ssh-rsa; do grep " $t" all; done >sorted
  while read -r line; do
    p=$(echo "$line" | ssh-keygen -l -f - | awk '{print $2}')
    [ -z "$2" ] && { echo "$line" >kh; echo "$p" >fp; return 0; }
    [ "$p" = "$2" ] && { echo "$line" >kh; echo "$p" >fp; return 0; }
  done <sorted
  head -n 1 sorted | ssh-keygen -l -f - | awk '{print $2}' >fp
  return 2
}
scan "$2" "$3"; case $? in 1) exit 10 ;; 2) echo "offered=$(cat fp)"; exit 12 ;; esac
fp=$(cat fp); type=$(awk '{print $2}' kh)
echo "hostkey=$(cat kh)"; echo "fingerprint=$fp"
[ $type = ssh-rsa ] && type=rsa-sha2-512,rsa-sha2-256,ssh-rsa
on() {
  timeout "$1" ssh -F /dev/null -i /uw/key -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes \
    -o UserKnownHostsFile=/tmp/kh -o GlobalKnownHostsFile=/dev/null -o ConnectTimeout=10 -o ForwardAgent=no \
    -o HostKeyAlgorithms=$type -o PermitLocalCommand=yes -o "LocalCommand=touch /tmp/in" ${port:+-p $port} -l "$u" -- "$h" "$2" 2>/dev/null
}
u=$1 h=$2
{ on 20 'uname -s' </dev/null; echo $? >st; } | head -c 4096 >name
status=$(cat st) said=$(cat name)
if [ ! -e in ]; then
  [ $status = 255 ] && scan "$2" "$fp" && exit 11
  exit 10
fi
[ $status -lt 124 ] || exit 13
case $(echo "$said" | tail -n 1) in Linux) system=linux list=$4 ;; Darwin) system=macos list=$5 ;; *) system=windows list=$6 ;; esac
echo "system=$system"
{ if [ $system = windows ]; then on 60 "$list" </dev/null; else printf %s "$list" | on 60 'sh -s'; fi; echo $? >st; } | head -c 16384 >found
cat found
[ "$(cat st)" -lt 124 ] && [ "$(tail -n 1 found | tr -d '\r')" = uw-end ]
[ $? = 0 ] || exit 13`
