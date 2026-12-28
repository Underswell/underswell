# Sourced by uw-vessel-install.sh: update (K8: drain, drained, stop, lay, preflight, start) and
# uninstall (K9: refused while the slot holds an execution; keeps the data and configuration unless
# --purge).
status() { runuser -u "$account" -- "$opt/current/uw-vessel" status --config "$etc/runner-config.json" 2>&1 || true; }

stop_drained() {
  systemctl is-active -q uw-vessel || return 0
  runuser -u "$account" -- "$opt/current/uw-vessel" drain --config "$etc/runner-config.json"
  for _ in $(seq 1 360); do
    case "$(status)" in *"drain: drained"*) break ;; esac
    sleep 10
  done
  case "$(status)" in *"drain: drained"*) ;; *) die "not drained after an hour: $(status)" ;; esac
  systemctl stop uw-vessel
}

start_checked() {
  systemctl start uw-vessel-preflight.service || die "preflight failed (journalctl -u uw-vessel-preflight); $version is laid, uw-vessel stays stopped"
  systemctl start uw-vessel
  say "updated to $version; uw-vessel started"
}

uninstall() {
  if [ -x "$opt/current/uw-vessel" ] && [ -e "$etc/runner-config.json" ]; then
    case "$(status)" in "slot: idle"*) ;; *) die "the slot holds an execution; deliver it or resolve --server-lost first: $(status)" ;; esac
  fi
  systemctl disable --now uw-vessel.service 2>/dev/null || true
  rm -f "$units/uw-vessel.service" "$units/uw-vessel-preflight.service" "$units/uw-vessel-resolve@.service"
  systemctl daemon-reload
  rm -rf "$opt"
  remove_sshd
  if [ "$purge" = yes ]; then
    rm -rf "$data" "$etc" "$cred"
    say "purged $data, $etc and the credential"
  else
    say "kept $data and $etc (--purge removes them)"
  fi
}
