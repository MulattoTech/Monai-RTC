// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Objective: Require a typed stop after every bounded PTZ movement.
package tuya

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"
)

func TestDPControlSkipsUnsolicitedStatus(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	session := &Lan302Session{conn: client, sessionKey: key}
	done := make(chan error, 1)
	go func() {
		if _, err := readV35Frame(camera, key); err != nil {
			done <- err
			return
		}
		if err := writeV35Frame(camera, lanFrame{Command: lanCmdStatus, Payload: []byte{0, 0, 0, 0}}, key); err != nil {
			done <- err
			return
		}
		done <- writeV35Frame(camera, lanFrame{Command: lanCmdControlNew, Payload: []byte{0, 0, 0, 0}}, key)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := session.SendDPControl(ctx, "116", true); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPTZStopIsBoolean(t *testing.T) {
	b, err := BuildLanDPControl("116", true)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Data struct {
			DPs map[string]any `json:"dps"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	if p.Data.DPs["116"] != true {
		t.Fatalf("stop must be boolean: %s", b)
	}
}

func TestPTZAlwaysStops(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "released", true: "direction_failed"}[failed], func(t *testing.T) {
			var ids []string
			released := make(chan struct{})
			close(released)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			send := func(c context.Context, id string, v any) error {
				ids = append(ids, id)
				if id == "119" && failed {
					cancel()
					return errors.New("lost acknowledgement")
				}
				if id == "116" && (v != true || c.Err() != nil) {
					t.Fatal("stop must use live context and boolean true")
				}
				return nil
			}
			err := MovePTZ(ctx, send, "0", 100*time.Millisecond, released)
			if failed && err == nil {
				t.Fatal("missing direction failure")
			}
			if len(ids) != 2 || ids[0] != "119" || ids[1] != "116" {
				t.Fatalf("commands %v", ids)
			}
		})
	}
}

func TestPTZStopFailureIsReported(t *testing.T) {
	released := make(chan struct{})
	close(released)
	err := MovePTZ(context.Background(), func(_ context.Context, id string, _ any) error {
		if id == "116" {
			return errors.New("stop rejected")
		}
		return nil
	}, "4", 100*time.Millisecond, released)
	if err == nil {
		t.Fatal("missing stop failure")
	}
}
