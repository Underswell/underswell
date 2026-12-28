package installcli

// consoleAddr is the console's address: the host publishes it, the server listens on it in its namespace and
// allows it as the Host a browser sends (internal/server: the Host and Origin allowlists come from --listen).
func (m Images) consoleAddr() string { return "127.0.0.1:" + m.consolePort() }

// consolePort is the recorded port, or 7421.
func (m Images) consolePort() string {
	if m.Port == "" {
		return defaultPort
	}
	return m.Port
}

// consoleURL is the console's page: /app/ with a console placed, else the sign-in page.
func (m Images) consoleURL() string {
	if m.Console != "" {
		return "http://" + m.consoleAddr() + "/app/"
	}
	return "http://" + m.consoleAddr() + "/console/sign-in"
}
