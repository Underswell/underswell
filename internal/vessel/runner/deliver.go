package runner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

var errDropped = errors.New("runner: the proof build dropped the answer")

// deliver sends the sealed bytes (never re-sealed) with the present artifacts until an ack, the same
// ids every time. A 401 leaves the slot result_sealed (awaiting_credential); a 409 or a 422 stops
// discovery. Releasing the slot requires a matching ack and confirmed termination.
func (r *Runner) deliver(ctx context.Context, x wire.Execution) error {
	return r.deliverGuarded(ctx, x, nil)
}

// deliverGuarded is deliver with an optional fresh guard (manual Windows resolve): it is asked
// right after the answer or error of the delivery, before any block or the delivered save, and
// again by markDelivered and release. A nil guard is the service delivery, unchanged.
func (r *Runner) deliverGuarded(ctx context.Context, x wire.Execution, guard func() error) error {
	dir := r.Cfg.ExecDir(x.ExecutionID)
	b, err := os.ReadFile(filepath.Join(dir, "result.json"))
	if err != nil || wire.Sum(b) != r.st.ResultDigest {
		return fmt.Errorf("runner: the sealed result of %s is missing or changed", x.ExecutionID)
	}
	d, err := delivery(b, filepath.Join(dir, "work"))
	if err != nil {
		return err
	}
	var ack wire.Ack
	err = r.retry(ctx, true, func(ctx context.Context) error {
		a, err := r.Client.Deliver(ctx, x.ExecutionID, d)
		r.hold("result_sent")
		if err == nil && r.Hooks.DropAck != nil && r.Hooks.DropAck() {
			return errDropped
		}
		ack = a
		return err
	})
	if gerr := checkFreshGuard(guard); gerr != nil {
		return gerr
	}
	var he *HTTPError
	switch {
	case errors.As(err, &he) && he.Status == http.StatusConflict && strings.Contains(he.Body, wire.Abandoned):
		return r.block("the server settled " + x.ExecutionID + " as abandoned_by_administrator; run resolve --accept-abandoned")
	case errors.As(err, &he):
		return r.block("the server refused the result of " + x.ExecutionID + ": " + he.Error())
	case err != nil:
		return err
	case ack.ResultDigest != r.st.ResultDigest:
		return r.block("the ack names another result digest: " + ack.ResultDigest)
	}
	return r.finishDeliveryGuarded(x.ExecutionID, ack.AckID, guard)
}

func (r *Runner) finishDelivery(executionID, ackID string) error {
	return r.finishDeliveryGuarded(executionID, ackID, nil)
}

func (r *Runner) finishDeliveryGuarded(executionID, ackID string, guard func() error) error {
	if err := r.markDeliveredGuarded(ackID, guard); err != nil {
		return err
	}
	r.logf("delivered %s: ack %s", executionID, ackID)
	return r.releaseGuarded(guard)
}

func (r *Runner) markDelivered(ackID string) error { return r.markDeliveredGuarded(ackID, nil) }

// markDeliveredGuarded is markDelivered with an optional fresh guard, asked immediately before
// the delivered save.
func (r *Runner) markDeliveredGuarded(ackID string, guard func() error) error {
	if err := r.confirmReleaseGuarded(guard); err != nil {
		return err
	}
	if err := checkFreshGuard(guard); err != nil {
		return err
	}
	r.st.Phase, r.st.AckID = record.Delivered, ackID
	return r.save()
}
