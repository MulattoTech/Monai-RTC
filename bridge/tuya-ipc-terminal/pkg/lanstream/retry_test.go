package lanstream

import (
	"context"
	"errors"
	"testing"
	"time"

	"tuya-ipc-terminal/pkg/lanmedia"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Retry failed stream attempts with bounded backoff until cancellation.
func TestRetryUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	wantFailure := errors.New("transient stream failure")
	err := retryUntilCancelled(ctx, time.Millisecond, 4*time.Millisecond, func() error {
		attempts++
		if attempts == 3 {
			cancel()
		}
		return wantFailure
	}, func(error, time.Duration) {})
	if err != nil {
		t.Fatalf("retry loop returned error after cancellation: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Verify a transient network failure recovers on the next supervised stream attempt within two seconds.
func TestRetryUntilCancelledRecoversAfterNetworkReturnsWithinTarget(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	networkRestored := make(chan struct{})
	failureObserved := make(chan struct{})
	resultCh := make(chan struct {
		attempts       int
		recoveredAfter time.Duration
		err            error
	}, 1)
	started := time.Now()
	wantFailure := errors.New("simulated network loss")
	go func() {
		attempts := 0
		var recoveredAfter time.Duration
		err := retryUntilCancelled(ctx, 250*time.Millisecond, 500*time.Millisecond, func() error {
			attempts++
			if attempts == 1 {
				return wantFailure
			}
			<-networkRestored
			recoveredAfter = time.Since(started)
			return nil
		}, func(err error, _ time.Duration) {
			if errors.Is(err, wantFailure) {
				close(failureObserved)
			}
		})
		resultCh <- struct {
			attempts       int
			recoveredAfter time.Duration
			err            error
		}{attempts: attempts, recoveredAfter: recoveredAfter, err: err}
	}()
	go func() {
		<-failureObserved
		close(networkRestored)
	}()
	select {
	case result := <-resultCh:
		if result.err != nil {
			t.Fatalf("retry loop returned error after network recovery: %v", result.err)
		}
		if result.attempts != 2 {
			t.Fatalf("stream attempts = %d, want 2", result.attempts)
		}
		if result.recoveredAfter >= 2*time.Second {
			t.Fatalf("recovered after %s, want under 2s", result.recoveredAfter)
		}
	case <-ctx.Done():
		t.Fatal("retry loop did not recover before the two-second target")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Stop a retry backoff promptly when the owner cancels the service context.
func TestRetryUntilCancelledInterruptsBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	err := retryUntilCancelled(ctx, time.Second, 2*time.Second, func() error {
		attempts++
		cancel()
		return errors.New("connection failure")
	}, func(error, time.Duration) {})
	if err != nil {
		t.Fatalf("retry loop returned error after cancellation: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Keep the configured reconnect delay strictly below the two-second recovery target.
func TestReconnectBackoffStaysBelowRecoveryTarget(t *testing.T) {
	initial, maximum := reconnectBackoff()
	if initial <= 0 || initial > maximum {
		t.Fatalf("reconnect backoff range = %s..%s, want positive ordered delays", initial, maximum)
	}
	if maximum >= 2*time.Second {
		t.Fatalf("maximum reconnect backoff = %s, want < 2s", maximum)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Detect a stalled stream quickly enough to begin sub-two-second recovery.
func TestMediaStallThresholdStaysBelowRecoveryTarget(t *testing.T) {
	if mediaStallTimeout <= 0 || mediaStallTimeout >= 2*time.Second {
		t.Fatalf("media stall timeout = %s, want > 0 and < 2s", mediaStallTimeout)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Bound local stall detection and retry scheduling below two seconds.
func TestRecoveryDetectionAndBackoffFitBelowTwoSeconds(t *testing.T) {
	_, maximum := reconnectBackoff()
	budget := mediaStallTimeout + mediaWatchdogInterval + maximum
	if budget >= 2*time.Second {
		t.Fatalf("local detection plus retry delay = %s, want < 2s", budget)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Allow initial camera media setup while retaining fast detection after video starts.
func TestMediaWatchdogAllowsStartupGraceThenDetectsStallQuickly(t *testing.T) {
	started := time.Unix(100, 0)
	if mediaStartupTimeout <= mediaStallTimeout {
		t.Fatalf("startup timeout = %s, active stream timeout = %s; startup grace must be longer", mediaStartupTimeout, mediaStallTimeout)
	}
	if mediaHasStalled(lanmedia.UDPStats{}, started, started.Add(4*time.Second), mediaStallTimeout) {
		t.Fatal("stream was marked stalled during initial media grace period")
	}
	if !mediaHasStalled(lanmedia.UDPStats{}, started, started.Add(6*time.Second), mediaStallTimeout) {
		t.Fatal("stream with no initial video was not marked stalled after startup grace")
	}
	stats := lanmedia.UDPStats{VideoRTPPacket: 1, LastVideoPacketAt: started.Add(5 * time.Second)}
	if !mediaHasStalled(stats, started, started.Add(6*time.Second+time.Millisecond), mediaStallTimeout) {
		t.Fatal("active stream stall was not detected using the short timeout")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Detect both a stream that never starts and a video flow that goes stale.
func TestMediaHasStalled(t *testing.T) {
	started := time.Unix(100, 0)
	if mediaHasStalled(lanmedia.UDPStats{}, started, started.Add(4*time.Second), 5*time.Second) {
		t.Fatal("stream marked stalled before timeout")
	}
	if !mediaHasStalled(lanmedia.UDPStats{}, started, started.Add(6*time.Second), 5*time.Second) {
		t.Fatal("stream that never started was not marked stalled")
	}
	stats := lanmedia.UDPStats{VideoRTPPacket: 1, LastVideoPacketAt: started.Add(3 * time.Second)}
	if mediaHasStalled(stats, started, started.Add(7*time.Second), 5*time.Second) {
		t.Fatal("recent video packet was marked stalled")
	}
	if !mediaHasStalled(stats, started, started.Add(9*time.Second), 5*time.Second) {
		t.Fatal("stale video packet was not marked stalled")
	}
}
