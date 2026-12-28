package installcli

// tunnel is how another machine reaches the console of a host without a graphical interface: an SSH local forward
// of the same port to the host's loopback, so the browser sends the Host the server allows. The host's address is
// left for the person: its name here may not be the one the other machine reaches.
func tunnel(env Env) string {
	user := env.User
	if user == "" {
		user = "<you>"
	}
	return "ssh -N -L " + env.Images.consolePort() + ":" + env.Images.consoleAddr() + " " + user + "@<this host>,"
}
