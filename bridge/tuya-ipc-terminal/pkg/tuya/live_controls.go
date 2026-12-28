package tuya

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// LiveDeviceControls shares an already authenticated camera connection with
// the single IPC reader. Camera sequence numbers are global and cannot correlate
// replies. Permit one operation and drain any late reply before accepting more.
type LiveDeviceControls struct {
	session  *Lan302Session
	lifetime context.Context
	mu       sync.Mutex
	pending  *liveReply
}

type liveReply struct {
	command   uint32
	remaining int
	frames    chan lanFrame
	drainBy   time.Time
}

const liveReplyDrainGrace = 4 * time.Second

// LiveControls must be called once, after negotiation and before ReadIPC302 starts.
func (s *Lan302Session) LiveControls(ctx context.Context) *LiveDeviceControls {
	s.live = &LiveDeviceControls{session: s, lifetime: ctx}
	return s.live
}

func (c *LiveDeviceControls) reserve(ctx context.Context, cmd uint32, count int) (*liveReply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lifetime.Err() != nil || ctx.Err() != nil {
		return nil, context.Canceled
	}
	if c.pending != nil {
		return nil, errors.New("waiting for previous camera reply")
	}
	c.pending = &liveReply{command: cmd, remaining: count, frames: make(chan lanFrame, count)}
	return c.pending, nil
}

// Called only by the signaling reader. Never wait on an HTTP client here.
func (c *LiveDeviceControls) accept(frame lanFrame) bool {
	if frame.Command != lanCmdControlNew && frame.Command != lanCmdDPQuery {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending != nil && frame.Command == c.pending.command {
		c.pending.frames <- frame
		c.pending.remaining--
		if c.pending.remaining == 0 {
			c.pending = nil
		}
	}
	return true
}

func (c *LiveDeviceControls) receive(ctx context.Context, op *liveReply) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.lifetime.Done():
		return nil, context.Canceled
	case frame := <-op.frames:
		return stripLanReturnCode(frame.Payload)
	}
}

func (c *LiveDeviceControls) allowLateReply(op *liveReply) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == op {
		op.drainBy = time.Now().Add(liveReplyDrainGrace)
	}
}

// ReplyOverdue tells the bridge to replace this session instead of discarding
// an outstanding reply, which could then be mistaken for a later command.
func (c *LiveDeviceControls) ReplyOverdue(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pending != nil && !c.pending.drainBy.IsZero() && !now.Before(c.pending.drainBy)
}

func (c *LiveDeviceControls) request(ctx context.Context, cmd uint32, data []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	op, err := c.reserve(ctx, cmd, 1)
	if err != nil {
		return nil, err
	}
	defer c.allowLateReply(op)
	if err = c.session.writeCommand(ctx, cmd, data); err != nil {
		return nil, err
	}
	return c.receive(ctx, op)
}

func (c *LiveDeviceControls) Query(ctx context.Context) (json.RawMessage, error) {
	return c.request(ctx, lanCmdDPQuery, []byte(`{"data":{"dps":{}}}`))
}

func (c *LiveDeviceControls) Set(ctx context.Context, id string, value any) error {
	return c.SetPoints(ctx, map[string]any{id: value})
}

func (c *LiveDeviceControls) SetPoints(ctx context.Context, points map[string]any) error {
	payload, err := buildLanDPControls(points)
	if err != nil {
		return err
	}
	_, err = c.request(ctx, lanCmdControlNew, payload)
	return err
}

// Nudge reserves both replies before movement. The motor's STOP must never
// depend on receiving the first ACK or on the browser still being connected.
func (c *LiveDeviceControls) Nudge(ctx context.Context, direction string) error {
	if direction != "0" && direction != "2" && direction != "4" && direction != "6" {
		return errors.New("invalid direction")
	}
	op, err := c.reserve(ctx, lanCmdControlNew, 2)
	if err != nil {
		return err
	}
	defer c.allowLateReply(op)
	send := func(step context.Context, id string, v any) error {
		data, e := BuildLanDPControl(id, v)
		if e != nil {
			return e
		}
		write, cancel := context.WithTimeout(step, 500*time.Millisecond)
		defer cancel()
		return c.session.writeCommand(write, lanCmdControlNew, data)
	}
	err = MovePTZ(ctx, send, direction, 150*time.Millisecond, nil)
	if err != nil {
		return err
	}
	wait, end := context.WithTimeout(context.Background(), 1800*time.Millisecond)
	defer end()
	_, first := c.receive(wait, op)
	_, last := c.receive(wait, op)
	return errors.Join(first, last)
}
