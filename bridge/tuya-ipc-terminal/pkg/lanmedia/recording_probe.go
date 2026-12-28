package lanmedia

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	recordingMonthCommand uint16 = 3
	recordingMonthRequest uint32 = 0x10007
)

type recordingMonthProbe struct {
	month     time.Time
	ready     chan struct{}
	readyOnce sync.Once
	reply     chan nativeReply
	report    func([]int)
}

func (p *recordingMonthProbe) observe(message []byte) {
	if isMonaiPCM16Description(message) {
		p.readyOnce.Do(func() { close(p.ready) })
		return
	}
	reply, ok := parseNativeReply(message)
	if ok && reply.requestID == recordingMonthRequest && reply.command == recordingMonthCommand {
		select {
		case p.reply <- reply:
		default:
		}
	}
}

func (p *recordingMonthProbe) run(ctx context.Context, startupDone <-chan struct{}, write func([]byte) (int, error), key []byte, sequence uint32) error {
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
	packet, err := buildRecordingMonth(sequence, recordingMonthRequest, p.month, key)
	if err != nil {
		return err
	}
	reply, err := waitNativeReply(ctx, write, packet, p.reply, 8*time.Second, 0, nil)
	if err != nil {
		return err
	}
	days, err := recordingDays(p.month, reply.payload)
	if err != nil {
		return err
	}
	p.report(days)
	return nil
}

func buildRecordingMonth(sequence, request uint32, month time.Time, key []byte) ([]byte, error) {
	return buildRecordingQuery(sequence, request, month, 0, 0, key)
}

func buildRecordingQuery(sequence, request uint32, date time.Time, variant uint16, day uint32, key []byte) ([]byte, error) {
	body := []uint32{0, uint32(date.Year()), uint32(date.Month()), day}
	command := uint32(recordingMonthCommand) | uint32(variant)<<16
	return buildNativeControl(sequence, request, command, body, key)
}

func recordingDays(month time.Time, payload []byte) ([]int, error) {
	var mask uint32
	switch len(payload) {
	case 16, 20:
		mask = binary.LittleEndian.Uint32(payload[12:16])
	case 80:
		mask = binary.LittleEndian.Uint32(payload[76:80])
	default:
		return nil, fmt.Errorf("unrecognized camera recording calendar response size: %d bytes", len(payload))
	}
	maxDay := time.Date(month.Year(), month.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	// Day zero is reserved in the SDK bitmap.
	if mask&1 != 0 || (maxDay < 31 && mask>>(maxDay+1) != 0) {
		return nil, errors.New("camera recording calendar contains an invalid day")
	}
	days := []int{}
	for day := 1; day <= maxDay; day++ {
		if mask&(uint32(1)<<day) != 0 {
			days = append(days, day)
		}
	}
	return days, nil
}
