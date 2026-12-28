#!/bin/sh
set -eu
export LC_ALL=C
[ "$#" -eq 0 ] || exit 1
rule='uwvessel ALL=(uwjob) NOPASSWD: /usr/local/libexec/uw-vessel-job'
validate_rule() {
  echo "$rule" | /usr/sbin/visudo -c -s -f - >/dev/null 2>&1 || exit 1
}
validate_rule
echo "$rule"
