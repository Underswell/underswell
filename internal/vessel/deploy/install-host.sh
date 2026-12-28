# Sourced by uw-vessel-install.sh: the mount, the accounts, the data root, the pinned Go and the
# credential.
check_mount() {
  mountpoint -q /mnt/data || die "/mnt/data is not a mount point; nothing is written to the root filesystem"
  msrc="$(findmnt -n -o SOURCE --target /mnt/data)"
  mfs="$(findmnt -n -o FSTYPE --target /mnt/data)"
  say "mount /mnt/data: $msrc $mfs"
}

host_check() {
  for a in "$account" "$tunnel"; do
    if id -u "$a" >/dev/null 2>&1; then
      say "account $a exists (uid $(id -u "$a")); its groups are not changed"
    else
      useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin "$a"
      passwd -l "$a" >/dev/null
      say "account $a created (no shell, locked password)"
    fi
  done
  [ "$(id -u "$account")" != "$(id -u "$tunnel")" ] || die "the runner and tunnel accounts must differ"
  case "$data/" in /mnt/data/?*) ;; *) die "$data is not under /mnt/data" ;; esac
  [ -d "$data" ] || install -d -o "$account" -g "$account" -m 0700 "$data"
  [ "$(stat -c '%U %a' "$data")" = "$account 700" ] || die "$data must be $account 0700, it is $(stat -c '%U %a' "$data")"
  [ -d "$data/state" ] || install -d -o "$account" -g "$account" -m 0700 "$data/state"
  gv="$("$toolchain/bin/go" version 2>&1 || true)"
  case "$gv" in *" $goversion "*) say "toolchain: $gv" ;; *) die "the pinned Go at $toolchain answers '$gv', want $goversion" ;; esac
  [ "$(stat -c %U "$toolchain")" = root ] || die "$toolchain must be root-owned"
}

check_credential() {
  if [ -e "$cred" ]; then
    say "credential $cred present, $(stat -c '%U %a' "$cred") (not read)"
  else
    say "credential $cred absent: run sudo $opt/current/uw-vessel credential new"
  fi
}
