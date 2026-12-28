package executor

import "golang.org/x/sys/unix"

const darwinZombie = 5 // SZOMB in Darwin's sys/proc.h.

func init() {
	readSystemAccountProcesses = readDarwinAccountProcesses
}

func readDarwinAccountProcesses() (acquired int, rows []accountProcess, err error) {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return 0, nil, err
	}
	return len(processes), mapDarwinAccountProcesses(processes), nil
}

func mapDarwinAccountProcesses(processes []unix.KinfoProc) []accountProcess {
	rows := make([]accountProcess, 0, len(processes))
	for _, process := range processes {
		rows = append(rows, accountProcess{
			PID:       int(process.Proc.P_pid),
			Real:      process.Eproc.Pcred.P_ruid,
			Effective: process.Eproc.Ucred.Uid,
			Saved:     process.Eproc.Pcred.P_svuid,
			Zombie:    process.Proc.P_stat == darwinZombie,
		})
	}
	return rows
}
