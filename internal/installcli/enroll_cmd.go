package installcli

// accountsCmd asks the database how many console accounts exist. It runs psql inside the
// database container, as readyCmd runs pg_isready: no secret is read and none is passed.
func accountsCmd() Cmd {
	return docker("exec", dbContainer, "psql", "-X", "-At", "-v", "ON_ERROR_STOP=1", "-p", "5434", "-U", "underswell",
		"-d", "underswell", "-c", "select count(*) from uw.accounts")
}

// enrollCmd is uw-auth first-account in a one-shot application container with the person's
// terminal (-it): uw-auth asks the password twice with echo off and prints the otpauth line
// once. It joins the shared network namespace, where the database is the loopback address, and
// reads the secrets volume read-only.
func enrollCmd(m Images, user string) Cmd {
	return docker("run", "--rm", "-it", "--network=container:"+netContainer, "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--volume=uw-secrets:"+secretsDir+":ro", m.App, "uw-auth", "first-account",
		"--username", user, "--totp-key-file", secretsDir+"/totp_key", "--pg-password-file", secretsDir+"/pg_auth_password",
		"--pg-host", "127.0.0.1", "--pg-port", "5434", "--pg-database", "underswell")
}
