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
	start     chan uint16
	stop      chan uint16
}

func newSpeakerProbe() *speakerProbe {
	return &speakerProbe{
		ready: make(chan struct{}),
		start: make(chan uint16, 1),
		stop:  make(chan uint16, 1),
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
	var results chan uint16
	switch reply.requestID {
	case speakerStartRequest:
		results = p.start
	case speakerStopRequest:
		results = p.stop
	default:
		return
	}
	select {
	case results <- reply.status:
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

	startErr := waitSpeakerReply(ctx, write, start, p.start)
	// Even a missing start reply may leave the speaker open. Attempt STOP
	// using the next sequence without sending any audio data.
	stopErr := waitSpeakerReply(context.WithoutCancel(ctx), write, stop, p.stop)
	if startErr != nil {
		startErr = fmt.Errorf("speaker start unconfirmed: %w", startErr)
	}
	if stopErr != nil {
		stopErr = fmt.Errorf("speaker stop unconfirmed: %w", stopErr)
	}
	return errors.Join(startErr, stopErr)
}

func waitSpeakerReply(ctx context.Context, write func([]byte) (int, error), packet []byte, result <-chan uint16) error {
	ctx, cancel := context.WithTimeout(ctx, speakerReplyTimeout)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := write(packet)
		if err != nil {
			return err
		}
		if n != len(packet) {
			return io.ErrShortWrite
		}
		select {
		case status := <-result:
			if status != 0 {
				return fmt.Errorf("camera reported status %d", status)
			}
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
