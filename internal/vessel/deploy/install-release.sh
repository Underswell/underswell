# Sourced by uw-vessel-install.sh: the release directory, the current link, the units and the
# configuration (written once from the example with the measured mount; never overwritten).
lay_release() {
  dst="$opt/releases/$version"
  if [ -e "$dst" ]; then
    diff -r -q "$src" "$dst" >/dev/null || die "$dst exists with other content"
    say "release $version already laid"
  else
    install -d -m 0755 "$opt/releases"
    cp -a "$src" "$dst.new"
    chown -R root:root "$dst.new"
    chmod -R go-w "$dst.new"
    mv -T "$dst.new" "$dst"
  fi
  "$dst/uw-vessel" version
  ln -sfn "releases/$version" "$opt/current.new"
  mv -T "$opt/current.new" "$opt/current"
  for u in uw-vessel.service uw-vessel-preflight.service uw-vessel-resolve@.service; do
    install -m 0644 "$dst/deploy/$u" "$units/$u"
  done
  systemctl daemon-reload
  install -d -m 0755 "$etc"
  if [ -e "$etc/runner-config.json" ]; then
    say "kept $etc/runner-config.json"
  else
    sed -e "s#RUNNER_NAME#$runner_name#g" -e "s#MOUNT_SOURCE#$msrc#" -e "s#MOUNT_FSTYPE#$mfs#" "$dst/deploy/runner-config.json" > "$etc/runner-config.json"
    chmod 0644 "$etc/runner-config.json"
    say "wrote $etc/runner-config.json (mount $msrc $mfs)"
  fi
  say "current is $version"
}
