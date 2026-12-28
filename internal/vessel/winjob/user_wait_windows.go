package winjob

import (
	"context"
	"errors"

	"golang.org/x/sys/windows"
)

func waitUserProcess(ctx context.Context, process windows.Handle) (uint32, error) {
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		ev, err := windows.WaitForSingleObject(process, 10)
		if err != nil {
			return 0, err
		}
		switch ev {
		case windows.WAIT_OBJECT_0:
			var code uint32
			if err := windows.GetExitCodeProcess(process, &code); err != nil {
				return 0, err
			}
			return code, nil
		case uint32(windows.WAIT_TIMEOUT):
			continue
		default:
			return 0, errors.New("winjob: unexpected wait result")
		}
	}
}

func userCreationTime(process windows.Handle) (uint64, error) {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &creation, &exit, &kernel, &user); err != nil {
		return 0, err
	}
	created := uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime)
	if created == 0 {
		return 0, errors.New("winjob: zero creation time")
	}
	return created, nil
}
