// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Objective: Bound motor movement and send an explicit stop on release or failure.
package tuya

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// MovePTZ keeps the authenticated connection alive through the mandatory stop.
// A short minimum movement makes a click useful even when authentication finishes
// after the mouse is released. Duration is the maximum movement, capped at 2s.
func MovePTZ(ctx context.Context, send func(context.Context, string, any) error, direction string, duration time.Duration, released <-chan struct{}) (err error) {
	if direction != "0" && direction != "2" && direction != "4" && direction != "6" {
		return errors.New("PTZ direction must be 0, 2, 4 or 6")
	}
	if duration < 100*time.Millisecond || duration > 2*time.Second {
		return errors.New("PTZ duration must be between 100ms and 2s")
	}
	defer func() {
		// Cancellation of the movement must never cancel the motor stop.
		stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if stopErr := send(stopCtx, "116", true); stopErr != nil {
			err = errors.Join(err, fmt.Errorf("PTZ STOP NOT ACKNOWLEDGED: %w", stopErr))
		}
	}()
	if err = send(ctx, "119", direction); err != nil {
		return err
	}
	maximum := time.NewTimer(duration)
	defer maximum.Stop()
	minimum := time.NewTimer(100 * time.Millisecond)
	defer minimum.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-minimum.C:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-released:
	case <-maximum.C:
	}
	return nil
}
