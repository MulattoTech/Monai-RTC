package lanmedia

import (
	"context"
	"errors"
	"sync"
	"time"
)

// RecordingCalendar queries dates on the already-running media session.
type RecordingCalendar func(context.Context, time.Time) ([]int, error)

type recordingCalendar struct {
	ctx         context.Context
	startupDone <-chan struct{}
	write       func([]byte) (int, error)
	ready       chan struct{}
	readyOnce   sync.Once

	mu       sync.Mutex
	key      []byte
	sequence uint32
	request  uint32
	reply    chan nativeReply
	blocked  bool
}

func (c *recordingCalendar) observe(message []byte) {
	if isMonaiPCM16Description(message) {
		c.readyOnce.Do(func() { close(c.ready) })
		return
	}
	reply, ok := parseNativeReply(message)
	if !ok || reply.command != recordingMonthCommand {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reply != nil && reply.requestID == c.request {
		select {
		case c.reply <- reply:
		default:
		}
	}
}

func (c *recordingCalendar) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.key)
	c.key = nil
}

func (c *recordingCalendar) query(ctx context.Context, month time.Time) ([]int, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	select {
	case <-c.startupDone:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-c.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	c.mu.Lock()
	if c.reply != nil || c.blocked || c.key == nil || ctx.Err() != nil {
		c.mu.Unlock()
		return nil, errors.New("camera calendar control is unavailable")
	}
	packet, err := buildRecordingMonth(c.sequence, c.request, month, c.key)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	results := make(chan nativeReply, 1)
	c.reply = results
	c.mu.Unlock()

	reply, err := waitNativeReply(ctx, c.write, packet, results, 8*time.Second)
	c.mu.Lock()
	c.reply = nil
	if reply.requestID == c.request {
		c.sequence++
		c.request++
	} else {
		// Continuing after an unconfirmed delivery could leave a hole in the
		// request sequence. Keep live media running and wait for a new session.
		c.blocked = true
	}
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return recordingDays(month, reply.payload)
}
