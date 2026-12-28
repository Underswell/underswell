package runner

import (
	"errors"
	"os"
	"path/filepath"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// recoverResult finishes the slot update if a previous seal wrote result.json before stopping.
// Only a missing file lets reconciliation apply the usual rule for an unsealed slot.
func (r *Runner) recoverResult(x wire.Execution) (bool, error) {
	b, err := r.readValidatedResult(x)
	if err != nil {
		return false, r.block(err.Error())
	}
	if b == nil {
		return false, nil
	}
	r.st.Phase, r.st.ResultDigest = record.ResultSealed, wire.Sum(b)
	r.st.TerminationUnconfirmed, r.st.Blocked = false, ""
	if err := r.save(); err != nil {
		return false, err
	}
	r.hold("result_sealed")
	return true, nil
}

// readValidatedResult returns the exact durable bytes, or nil if the result is absent.
func (r *Runner) readValidatedResult(x wire.Execution) ([]byte, error) {
	path := filepath.Join(r.Cfg.ExecDir(r.st.ExecutionID), "result.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("the durable result is unreadable")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("the durable result is unreadable")
	}
	var res wire.Result
	if err := wire.Decode(b, &res); err != nil {
		return nil, errors.New("the durable result is invalid")
	}
	if res.ExecutionID != r.st.ExecutionID || res.ClaimID != r.st.ClaimID || res.Check(x) != nil {
		return nil, errors.New("the durable result does not match the slot or execution spec")
	}
	return b, nil
}
