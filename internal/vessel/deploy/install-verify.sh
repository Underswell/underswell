# Sourced by uw-vessel-install.sh first. verify: the approved hash, then the tarball unpacked to a
# staging directory whose deploy/ must equal the directory this installer runs from; the install-*.sh
# files are then sourced from the staging copy.
verify() {
  [ -f "$tarball" ] || die "--tarball names no file"
  [[ "$expect" =~ ^[0-9a-f]{64}$ ]] || die "--expect-sha256 needs the 64 hex digits of the approved tarball"
  got="$(sha256sum "$tarball" | cut -d ' ' -f 1)"
  [ "$got" = "$expect" ] || die "the tarball's sha256 is $got, not the approved $expect"
  name="$(basename "$tarball" .tar.gz)"
  [[ "$name" =~ ^uw-vessel-[0-9A-Za-z.+-]+-linux-amd64$ ]] || die "unexpected tarball name $name"
  version="${name#uw-vessel-}"
  version="${version%-linux-amd64}"
  stage="$(mktemp -d)"
  trap 'rm -rf "$stage"' EXIT
  tar -xzf "$tarball" -C "$stage" --no-same-owner
  src="$stage/$name"
  diff -r -q "$src/deploy" "$here" >/dev/null || die "this installer's directory is not the deploy/ of the approved tarball"
  for f in "$src"/deploy/install-*.sh; do [ "$f" = "$src/deploy/install-verify.sh" ] || source "$f"; done
}
