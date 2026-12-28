# Sourced by uw-vessel-install.sh: the tunnel's sshd drop-in and root-owned key file. The drop-in
# must change nothing for another account (sshd -T before and after) and must give uwtunnel its one
# listen address; sshd -t runs before any reload.
dropin=/etc/ssh/sshd_config.d/uw-vessel-tunnel.conf
keys=/etc/ssh/uw-vessel-tunnel.authorized_keys
probe() { sshd -T -C "user=$1,host=localhost,addr=127.0.0.1" 2>&1 | sort; }

lay_sshd() {
  before="$(probe root)"
  install -m 0644 -o root -g root "$src/deploy/uw-vessel-tunnel.conf" "$dropin"
  [ -e "$keys" ] || install -m 0644 -o root -g root /dev/null "$keys"
  if ! sshd -t; then rm -f "$dropin"; die "sshd -t refused the drop-in; it was removed"; fi
  if [ "$(probe root)" != "$before" ]; then rm -f "$dropin"; die "the drop-in changed sshd settings of another account; it was removed"; fi
  if ! probe "$tunnel" | grep -qx 'permitlisten 127.0.0.1:7422'; then rm -f "$dropin"; die "$tunnel does not get permitlisten 127.0.0.1:7422"; fi
  systemctl try-reload-or-restart ssh
  say "sshd drop-in laid; put the workstation's public key line in $keys (template deploy/uw-vessel-tunnel.authorized_keys)"
}

remove_sshd() {
  rm -f "$dropin" "$keys"
  sshd -t
  systemctl try-reload-or-restart ssh
}
