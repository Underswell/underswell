package installcli

// The fixed names of the installation: the compose project is uwinstall, so its containers are
// uwinstall-<service>-1.
const (
	netContainer = "uwinstall-net-1"
	dbContainer  = "uwinstall-db-1"
	appContainer = "uwinstall-app-1"
	stopGrace    = "540" // seconds: the server's two close waits
	marker       = secretsDir + "/.uw-installed"
	sourceVolume = "uw-source-secrets" // the package sources' credential files
)

// The volumes up creates, in order: the secrets, the database superuser's copy, the database, the landing backups, the
// session volumes a login fills: one per execution slot per vendor (lanes delivery B; opencode), and the package
// sources' credential files.
var volumes = []string{"uw-secrets", "uw-pgsecret", "uw-pgdata", "uw-backups", "uw-claude-session", "uw-codex-session", "uw-claude-session-2", "uw-codex-session-2", "uw-opencode-session", "uw-opencode-session-2", "uw-copilot-session", "uw-copilot-session-2", recordVolume, sourceVolume}
