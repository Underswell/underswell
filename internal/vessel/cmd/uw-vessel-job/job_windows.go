package main

import "errors"

// errNoWindowsHelper: uw-vessel-job is the Darwin job helper. Windows steps run under the job
// account through the service's own launcher and owned Job Objects (internal/vessel/winjob), so
// this command only refuses there; main has already refused any account but uwjob.
var errNoWindowsHelper = errors.New("the job helper is not used on Windows")

func run(command) error { return errNoWindowsHelper }

func reap(command) error { return errNoWindowsHelper }
