// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanstream

import (
	"context"
	"net"
	"testing"
	"time"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Join media teardown before the owner erases the shared session key.
func TestMediaWorkerStopWaitsForReceiverExit(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	cancelled := make(chan struct{})
	release := make(chan struct{})
	exited := make(chan struct{})
	errs, stop := startMediaWorker(context.Background(), left, func(ctx context.Context) error {
		<-ctx.Done()
		close(cancelled)
		<-release
		close(exited)
		return nil
	})
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("receiver was not cancelled")
	}
	select {
	case <-stopped:
		t.Fatal("stop returned while media still uses its key")
	default:
	}
	close(release)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("media worker did not join")
	}
	select {
	case <-exited:
	default:
		t.Fatal("receiver has not exited")
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	stop() // repeated cleanup is safe
}
