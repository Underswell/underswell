package installcli

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

// portRecord is the console's port on the host in the state directory, no secret: two installations of one host,
// under two accounts, each choose their own. No record: 7421.
const (
	portRecord  = "port"
	defaultPort = "7421"
)

var portPattern = regexp.MustCompile("^[1-9][0-9]{3,4}$")

// LoadPort reads the record of dir: empty when there is none; a record validPort refuses is an error.
func LoadPort(dir string) (string, error) {
	port, err := loadWord(dir, portRecord, portPattern)
	if err == nil && port != "" {
		if err = validPort(port); err != nil {
			return "", fmt.Errorf("the port record holds %s: %v; underswell port PORT replaces it", port, err)
		}
	}
	return port, err
}

// validPort: 1024 to 65535, and neither the forwarder's 7422 nor the database's 5434, which the server's network
// namespace holds.
func validPort(port string) error {
	n, err := strconv.Atoi(port)
	if !portPattern.MatchString(port) || err != nil || n < 1024 || n > 65535 || port == "7422" || port == "5434" {
		return errors.New("the port is a number from 1024 to 65535, not 7422 or 5434")
	}
	return nil
}

// SavePort records a valid port in dir; 7421 removes the record.
func SavePort(dir, port string) error {
	if err := validPort(port); err != nil {
		return err
	}
	if port == defaultPort {
		port = ""
	}
	return saveWord(dir, portRecord, port)
}
