package tuya

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"
)

func TestLiveControlsUseSignalingReader(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	s := &Lan302Session{conn: client, sessionKey: key}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	controls := s.LiveControls(ctx)
	statuses := make(chan string, 3)
	s.OnStatus = func(raw json.RawMessage) { statuses <- string(raw) }
	reads := make(chan error, 1)
	go func() { _, err := s.ReadIPC302(ctx); reads <- err }()
	done := make(chan error, 1)
	go func() {
		for i, cmd := range []uint32{lanCmdDPQuery, lanCmdControlNew, lanCmdDPQuery} {
			frame, err := readV35Frame(camera, key)
			if err != nil {
				done <- err
				return
			}
			if frame.Command != cmd {
				t.Errorf("command %d did not match", i)
			}
			if cmd == lanCmdControlNew && string(frame.Payload) !=
				`{"protocol":5,"t":"int","data":{"dps":{"239":false,"241":2}}}` {
				t.Errorf("expected one command containing both settings, got %s", frame.Payload)
			}
			for _, kind := range []uint32{lanCmdStatus, lanCmdHeartbeat, cmd} {
				payload := []byte{0, 0, 0, 0}
				if kind == lanCmdStatus {
					payload = append(payload, []byte(`{"dps":{"101":false}}`)...)
				} else if kind == lanCmdDPQuery {
					payload = append(payload, []byte(`{"dps":{"104":true}}`)...)
				}
				if err := writeV35Frame(camera, lanFrame{Command: kind, Payload: payload}, key); err != nil {
					done <- err
					return
				}
			}
		}
		done <- writeV35Frame(camera, lanFrame{Command: lanCmdIPC302, Payload: []byte{0, 0, 0, 0, '{', '}'}}, key)
	}()
	for i := 0; i < 2; i++ {
		raw, err := controls.Query(ctx)
		if err != nil || string(raw) != `{"dps":{"104":true}}` {
			t.Fatal("query failed", err)
		}
		if i == 0 {
			if err := controls.SetPoints(ctx, map[string]any{"239": false, "241": 2}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-reads; err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 3 {
		t.Fatalf("delivered %d status reports, want 3", len(statuses))
	}
	for len(statuses) > 0 {
		if got := <-statuses; got != `{"dps":{"101":false}}` {
			t.Fatalf("unexpected status report %s", got)
		}
	}
}

func TestLiveControlLateReplyCannotCompleteNextRequest(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	s := &Lan302Session{conn: client, sessionKey: key}
	lifetime, stop := context.WithCancel(context.Background())
	defer stop()
	controls := s.LiveControls(lifetime)
	ctx, cancel := context.WithCancel(lifetime)
	go func() { _, _ = readV35Frame(camera, key); cancel() }()
	if _, err := controls.Query(ctx); err == nil {
		t.Fatal("cancellation ignored")
	}
	if controls.ReplyOverdue(time.Now()) || !controls.ReplyOverdue(time.Now().Add(liveReplyDrainGrace)) {
		t.Fatal("unanswered query did not receive a bounded drain period")
	}
	timeout, end := context.WithTimeout(context.Background(), time.Second)
	defer end()
	if _, err := controls.Query(timeout); err == nil || timeout.Err() != nil {
		t.Fatal("operation allowed before old reply drained")
	}
	if !controls.accept(lanFrame{Command: lanCmdDPQuery, Payload: []byte{0, 0, 0, 0, '{', '}'}}) {
		t.Fatal("late response not consumed")
	}
	if controls.ReplyOverdue(time.Now().Add(liveReplyDrainGrace)) {
		t.Fatal("drained late reply still triggers a reconnect")
	}
	stop()
	if _, err := controls.Query(timeout); err == nil || timeout.Err() != nil {
		t.Fatal("closed session accepted a command")
	}
}

func TestLiveNudgeStopsEvenBeforeFirstAcknowledgement(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	s := &Lan302Session{conn: client, sessionKey: key}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	controls := s.LiveControls(ctx)
	go s.ReadIPC302(ctx)
	go func() {
		for i, id := range []string{"119", "116"} {
			v, err := readV35Frame(camera, key)
			if err != nil {
				return
			}
			var value any = "0"
			if i == 1 {
				value = true
			}
			req, _ := BuildLanDPControl(id, value)
			if v.Command != lanCmdControlNew || string(v.Payload) != string(req) {
				t.Errorf("invalid movement step %d", i)
			}
		}
		for i := 0; i < 2; i++ {
			_ = writeV35Frame(camera, lanFrame{Command: lanCmdControlNew, Payload: []byte{0, 0, 0, 0}}, key)
		}
	}()
	if err := controls.Nudge(ctx, "0"); err != nil {
		t.Fatal(err)
	}
	if err := controls.Nudge(ctx, "5"); err == nil {
		t.Fatal("unexpected direction accepted")
	}
}

func TestCanceledNudgeSendsStopAndDrainsBothReplies(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	deadline := time.Now().Add(3 * time.Second)
	if err := camera.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	lifetime, end := context.WithDeadline(context.Background(), deadline)
	defer end()
	key := []byte("0123456789abcdef")
	session := &Lan302Session{conn: client, sessionKey: key}
	controls := session.LiveControls(lifetime)
	ctx, cancel := context.WithCancel(lifetime)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- controls.Nudge(ctx, "0") }()

	first, err := readV35Frame(camera, key)
	move, _ := BuildLanDPControl("119", "0")
	if err != nil || first.Command != lanCmdControlNew || string(first.Payload) != string(move) {
		t.Fatalf("expected the movement command before canceling: %v", err)
	}
	cancel()
	last, err := readV35Frame(camera, key)
	stop, _ := BuildLanDPControl("116", true)
	if err != nil || last.Command != lanCmdControlNew || string(last.Payload) != string(stop) {
		t.Fatalf("expected STOP after caller cancellation: %v", err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected caller cancellation, got %v", err)
	}

	ack := lanFrame{Command: lanCmdControlNew, Payload: []byte{0, 0, 0, 0}}
	controls.accept(ack)
	if _, err := controls.reserve(lifetime, lanCmdControlNew, 1); err == nil {
		t.Fatal("a single delayed reply unblocked movement before STOP acknowledgment")
	}
	controls.accept(ack)
	if _, err := controls.reserve(lifetime, lanCmdControlNew, 1); err != nil {
		t.Fatalf("session did not recover after both delayed replies: %v", err)
	}
}
