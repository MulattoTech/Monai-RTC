package lanmedia

import (
	"context"
	"errors"
	"sync"
	"time"
)

// RecordingCalendar queries recordings on the already-running media session.
type RecordingCalendar interface {
	Days(context.Context, time.Time) ([]int, error)
	Clips(context.Context, time.Time) ([]RecordingClip, error)
}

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

func (c *recordingCalendar) Days(ctx context.Context, month time.Time) ([]int, error) {
	reply, err := c.query(ctx, month, 0, 0)
	if err != nil {
		return nil, err
	}
	return recordingDays(month, reply.payload)
}

func (c *recordingCalendar) Clips(ctx context.Context, day time.Time) ([]RecordingClip, error) {
	reply, err := c.query(ctx, day, recordingClipVariant, uint32(day.Day()))
	if err != nil {
		return nil, err
	}
	return recordingClips(day, reply.payload)
}

func (c *recordingCalendar) query(ctx context.Context, date time.Time, variant uint16, day uint32) (nativeReply, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	select {
	case <-c.startupDone:
	case <-ctx.Done():
		return nativeReply{}, ctx.Err()
	}
	select {
	case <-c.ready:
	case <-ctx.Done():
		return nativeReply{}, ctx.Err()
	}

	c.mu.Lock()
	if c.reply != nil || c.blocked || c.key == nil || ctx.Err() != nil {
		c.mu.Unlock()
		return nativeReply{}, errors.New("camera calendar control is unavailable")
	}
	packet, err := buildRecordingQuery(c.sequence, c.request, date, variant, day, c.key)
	if err != nil {
		c.mu.Unlock()
		return nativeReply{}, err
	}
	results := make(chan nativeReply, 1)
	c.reply = results
	c.mu.Unlock()

	reply, err := waitNativeReply(ctx, c.write, packet, results, 8*time.Second, variant)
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
	return reply, err
}
