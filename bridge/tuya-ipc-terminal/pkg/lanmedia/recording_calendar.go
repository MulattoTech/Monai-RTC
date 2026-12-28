package lanmedia

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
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
	disconnect  context.CancelCauseFunc
	ready       chan struct{}
	readyOnce   sync.Once

	operation sync.Mutex
	mu        sync.Mutex
	command   uint16
	key       []byte
	sequence  uint32
	request   uint32
	reply     chan nativeReply
	delivery  chan struct{}
	acked     bool
	blocked   bool
}

func (c *recordingCalendar) observeTransport(datagram []byte) {
	if len(datagram) < kcpHeaderLength || binary.LittleEndian.Uint32(datagram[:4]) != MediaControlConversation {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if (c.reply == nil && !c.blocked) || c.acked || c.key == nil {
		return
	}
	receipts, ok := mediaControlReceipts(datagram, c.key)
	// Only one request is in flight. A cumulative receipt beyond that
	// request does not describe this sender's sequence.
	if ok && receipts.una <= c.sequence+1 {
		c.acked = receipts.una == c.sequence+1 || slices.Contains(receipts.selective, c.sequence)
		if c.acked && c.delivery != nil {
			close(c.delivery)
		}
		if c.acked && c.blocked {
			c.advance()
		}
	}
}

func (c *recordingCalendar) observe(message []byte) {
	if isMonaiPCM16Description(message) {
		c.readyOnce.Do(func() { close(c.ready) })
		return
	}
	reply, ok := parseNativeReply(message)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if reply.command != c.command || reply.requestID != c.request {
		return
	}
	if c.blocked {
		c.advance()
		return
	}
	if c.reply != nil {
		c.acked = true
		select {
		case c.reply <- reply:
		default:
		}
	}
}

// advance is called while mu is held once delivery of the current request
// has been established by either the transport or the command layer.
func (c *recordingCalendar) advance() {
	c.sequence++
	c.request++
	c.blocked = false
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
	if !c.operation.TryLock() {
		return nativeReply{}, errors.New("camera media control is busy")
	}
	defer c.operation.Unlock()
	reply, _, err := c.exchange(ctx, recordingMonthCommand, variant, 8*time.Second, func() ([]byte, error) {
		return buildRecordingQuery(c.sequence, c.request, date, variant, day, c.key)
	})
	return reply, err
}

// exchange runs one command under operation, sharing the same sequence space
// across the recording and speaker commands. build runs with mu held.
func (c *recordingCalendar) exchange(ctx context.Context, command, status uint16, timeout time.Duration, build func() ([]byte, error)) (nativeReply, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	select {
	case <-c.startupDone:
	case <-ctx.Done():
		return nativeReply{}, false, ctx.Err()
	}
	select {
	case <-c.ready:
	case <-ctx.Done():
		return nativeReply{}, false, ctx.Err()
	}

	c.mu.Lock()
	if c.reply != nil || c.blocked || c.key == nil || ctx.Err() != nil {
		c.mu.Unlock()
		return nativeReply{}, false, errors.New("camera media control is unavailable")
	}
	packet, err := build()
	if err != nil {
		c.mu.Unlock()
		return nativeReply{}, false, err
	}
	results := make(chan nativeReply, 1)
	delivered := make(chan struct{})
	c.acked = false
	c.command = command
	c.reply = results
	c.delivery = delivered
	c.mu.Unlock()

	attempted := false
	reply, err := waitNativeReply(ctx, func(packet []byte) (int, error) {
		attempted = true
		return c.write(packet)
	}, packet, results, timeout, status, delivered)
	c.mu.Lock()
	c.reply = nil
	c.delivery = nil
	if reply.requestID == c.request || c.acked {
		c.advance()
	} else if attempted {
		// Without a command reply or a transport receipt, the receiver may
		// still be waiting for this sequence. Keep live media running.
		c.blocked = true
	}
	c.mu.Unlock()
	return reply, attempted, err
}
