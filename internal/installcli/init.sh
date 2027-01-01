set -e
umask 077
chmod 700 /srv/underswell/.config/underswell/secrets-production /srv/underswell/landing-backups /srv/underswell/.config/underswell/package-sources
chmod 700 /srv/underswell/.config/underswell/machines
cd /srv/underswell/.config/underswell/secrets-production
[ -f pg_password ] || od -An -N24 -tx1 /dev/urandom | tr -dc 0-9a-f > pg_password
cp pg_password /pgsecret/pg_password
chown 999:999 /pgsecret/pg_password
chmod 400 /pgsecret/pg_password
chown 10001:10100 /session-claude /session-codex /session-claude-2 /session-codex-2 /session-opencode /session-opencode-2 /session-copilot /session-copilot-2
chmod 700 /session-claude /session-codex /session-claude-2 /session-codex-2 /session-opencode /session-opencode-2 /session-copilot /session-copilot-2
[ -f totp_key ] || uw-setup secrets --profile container
