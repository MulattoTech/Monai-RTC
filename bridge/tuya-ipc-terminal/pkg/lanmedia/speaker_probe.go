package lanmedia

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	speakerCommand      uint16 = 8
	speakerStartRequest uint32 = 0x10007
	speakerStopRequest  uint32 = 0x10008
	speakerReplyTimeout        = 2500 * time.Millisecond
)

type speakerProbe struct {
	ready     chan struct{}
	readyOnce sync.Once
	start     chan nativeReply
	stop      chan nativeReply
}

func newSpeakerProbe() *speakerProbe {
	return &speakerProbe{
		ready: make(chan struct{}),
		start: make(chan nativeReply, 1),
		stop:  make(chan nativeReply, 1),
	}
}

func (p *speakerProbe) observe(message []byte) {
	if isMonaiPCM16Description(message) {
		p.readyOnce.Do(func() { close(p.ready) })
		return
	}
	reply, ok := parseNativeReply(message)
	if !ok || reply.command != speakerCommand {
		return
	}
	var results chan nativeReply
	switch reply.requestID {
	case speakerStartRequest:
		results = p.start
	case speakerStopRequest:
		results = p.stop
	default:
		return
	}
	select {
	case results <- reply:
	default:
	}
}

func (p *speakerProbe) run(ctx context.Context, startupDone <-chan struct{}, write func([]byte) (int, error), key []byte, nextSequence uint32) error {
	select {
	case <-startupDone:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-p.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	start, err := buildNativeControl(nextSequence, speakerStartRequest, uint32(speakerCommand), []uint32{0, 0}, key)
	if err != nil {
		return err
	}
	stop, err := buildNativeControl(nextSequence+1, speakerStopRequest, uint32(speakerCommand), []uint32{0, 1}, key)
	if err != nil {
		return err
	}

	_, startErr := waitNativeReply(ctx, write, start, p.start, speakerReplyTimeout, 0, nil)
	// Even a missing start reply may leave the speaker open. Attempt STOP
	// using the next sequence without sending any audio data.
	_, stopErr := waitNativeReply(context.WithoutCancel(ctx), write, stop, p.stop, speakerReplyTimeout, 0, nil)
	if startErr != nil {
		startErr = fmt.Errorf("speaker start unconfirmed: %w", startErr)
	}
	if stopErr != nil {
		stopErr = fmt.Errorf("speaker stop unconfirmed: %w", stopErr)
	}
	return errors.Join(startErr, stopErr)
}

// CheckSpeaker verifies command acknowledgments on the active media session.
// It never writes PCM. If STOP cannot be confirmed, cancel that session so
// the supervisor can reconnect with a fresh media-control sequence.
func (c *recordingCalendar) CheckSpeaker(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.operation.TryLock() {
		return errors.New("camera media control is busy")
	}
	defer c.operation.Unlock()
	// Once START is attempted, finish cleanup even if the desktop client
	// disconnects. exchange still bounds each operation by the media session.
	operation := func(op uint32) (nativeReply, bool, error) {
		return c.exchange(c.ctx, speakerCommand, 0, speakerReplyTimeout, func() ([]byte, error) {
			return buildNativeControl(c.sequence, c.request, uint32(speakerCommand), []uint32{0, op}, c.key)
		})
	}
	_, attempted, startErr := operation(0)
	if !attempted {
		return startErr
	}
	// If START delivery is unknown, exchange refuses to send STOP with an
	// unverified sequence. A session reset is the only remaining cleanup.
	_, _, stopErr := operation(1)
	if stopErr != nil {
		stopErr = fmt.Errorf("speaker stop unconfirmed: %w", stopErr)
		c.disconnect(stopErr)
	}
	if startErr != nil {
		startErr = fmt.Errorf("speaker start unconfirmed: %w", startErr)
	}
	return errors.Join(startErr, stopErr)
}

func waitNativeReply(ctx context.Context, write func([]byte) (int, error), packet []byte, result <-chan nativeReply, timeout time.Duration, expectedReplyCode uint16, delivered <-chan struct{}) (nativeReply, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	retry := ticker.C
	send := true
	for {
		if err := ctx.Err(); err != nil {
			return nativeReply{}, err
		}
		select {
		case <-delivered:
			delivered, retry = nil, nil
			ticker.Stop()
			send = false
		default:
		}
		if send {
			n, err := write(packet)
			if err != nil {
				return nativeReply{}, err
			}
			if n != len(packet) {
				return nativeReply{}, io.ErrShortWrite
			}
			send = false
		}
		select {
		case reply := <-result:
			if reply.status != expectedReplyCode {
				return reply, fmt.Errorf("camera reported status %d", reply.status)
			}
			return reply, nil
		case <-ctx.Done():
			return nativeReply{}, ctx.Err()
		case <-delivered:
			delivered, retry = nil, nil
			ticker.Stop()
		case <-retry:
			send = true
		}
	}
}
