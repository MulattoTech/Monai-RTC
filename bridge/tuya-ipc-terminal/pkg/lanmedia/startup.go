// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Reliably request native video over the negotiated media transport.

// MediaStartConfig supplies rtc.config.password and the device local key. These
// are used only to build the encrypted AUTH PDU and must never be logged.
type MediaStartConfig struct {
	CameraPassword string
	LocalKey       []byte
	Clarity        int
	SpeakerProbe   bool
	RecordingMonth time.Time
	RecordingDays  func([]int)
	BindCalendar   func(RecordingCalendar)
}

type mediaProbe interface {
	observe([]byte)
	run(context.Context, <-chan struct{}, func([]byte) (int, error), []byte, uint32) error
}

type mediaStartSender struct {
	mu       sync.Mutex
	packets  [][]byte
	acked    []bool
	key      []byte
	done     chan struct{}
	complete bool
}

func newMediaStartSender(packets [][]byte, key []byte) *mediaStartSender {
	return &mediaStartSender{packets: packets, acked: make([]bool, len(packets)), key: key, done: make(chan struct{})}
}

func (s *mediaStartSender) pending() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	var pending [][]byte
	for i, p := range s.packets {
		if !s.acked[i] {
			pending = append(pending, p)
		}
	}
	return pending
}

// observe accepts cumulative UNA on any valid conv=0 segment and selective ACKs.
// Validate the entire authenticated datagram before changing sender state.
func (s *mediaStartSender) observe(datagram []byte) {
	receipts, ok := mediaControlReceipts(datagram, s.key)
	if !ok || receipts.una > uint32(len(s.packets)) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := uint32(0); i < receipts.una; i++ {
		s.acked[i] = true
	}
	for _, i := range receipts.selective {
		if i < uint32(len(s.acked)) {
			s.acked[i] = true
		}
	}
	for _, acked := range s.acked {
		if !acked {
			return
		}
	}
	if !s.complete {
		s.complete = true
		close(s.done)
	}
}

type controlReceipts struct {
	una       uint32
	selective []uint32
}

func mediaControlReceipts(datagram, key []byte) (controlReceipts, bool) {
	if len(datagram) < kcpHeaderLength || binary.LittleEndian.Uint32(datagram[:4]) != MediaControlConversation {
		return controlReceipts{}, false
	}
	body, _, err := authenticateKCPDatagram(datagram, key)
	if err != nil {
		return controlReceipts{}, false
	}
	var receipts controlReceipts
	for len(body) > 0 {
		if len(body) < kcpHeaderLength || binary.LittleEndian.Uint32(body[:4]) != MediaControlConversation {
			return controlReceipts{}, false
		}
		length := binary.LittleEndian.Uint32(body[20:24])
		if uint64(length) > uint64(len(body)-kcpHeaderLength) {
			return controlReceipts{}, false
		}
		command := body[4]
		if command != kcpPush && command != kcpACK && command != kcpWAsk && command != kcpWIns {
			return controlReceipts{}, false
		}
		una := binary.LittleEndian.Uint32(body[16:20])
		if una > receipts.una {
			receipts.una = una
		}
		if command == kcpACK {
			sn := binary.LittleEndian.Uint32(body[12:16])
			receipts.selective = append(receipts.selective, sn)
		}
		body = body[kcpHeaderLength+int(length):]
	}
	return receipts, true
}

func (s *mediaStartSender) run(ctx context.Context, conn net.Conn, retry, timeout time.Duration) error {
	ticker := time.NewTicker(retry)
	defer ticker.Stop()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		for _, packet := range s.pending() {
			if ctx.Err() != nil {
				return nil
			}
			n, err := conn.Write(packet)
			if err != nil {
				return err
			}
			if n != len(packet) {
				return io.ErrShortWrite
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-s.done:
			return nil
		case <-deadline.C:
			return errors.New("camera did not acknowledge media-start commands")
		case <-ticker.C:
		}
	}
}

type mediaStartConn struct {
	net.Conn
	sender   *mediaStartSender
	calendar *recordingCalendar
}

func (c mediaStartConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		select {
		case <-c.sender.done:
			if c.calendar != nil {
				c.calendar.observeTransport(p[:n])
			}
		default:
			c.sender.observe(p[:n])
		}
	}
	return n, err
}

// ServeMediaConnWithStartup sends AUTH/version/open-video while receiving the
// camera's control and media channels. KCP receipt does not prove AUTH succeeded;
// only authenticated, decoded video can establish stream health.
// This method owns and closes conn on return, cancellation, or startup failure.
func (r *UDPReceiver) ServeMediaConnWithStartup(ctx context.Context, conn net.Conn, mediaKey []byte, config MediaStartConfig, onVideo, onAudio func(*rtp.Packet) error) error {
	if conn == nil {
		return errors.New("ICE media connection is required")
	}
	packets, err := BuildMediaStartDatagrams(config.CameraPassword, config.LocalKey, mediaKey, config.Clarity)
	if err != nil {
		return err
	}
	sender := newMediaStartSender(packets, mediaKey)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	sendErr := make(chan error, 1)
	go func() {
		err := sender.run(ctx, conn, 250*time.Millisecond, 5*time.Second)
		sendErr <- err
		if err != nil {
			_ = conn.Close()
		}
	}()
	var probe mediaProbe
	if config.SpeakerProbe {
		probe = newSpeakerProbe()
	} else if config.RecordingDays != nil {
		probe = &recordingMonthProbe{
			month: config.RecordingMonth, report: config.RecordingDays,
			ready: make(chan struct{}), reply: make(chan nativeReply, 1),
		}
	}
	var probeResult chan error
	var calendar *recordingCalendar
	if probe != nil {
		r.controlProbe = probe
		defer func() { r.controlProbe = nil }()
		probeResult = make(chan error, 1)
		go func() {
			probeResult <- probe.run(ctx, sender.done, conn.Write, mediaKey, uint32(len(packets)))
			_ = conn.Close()
		}()
	} else if config.BindCalendar != nil {
		calendar = &recordingCalendar{
			ctx: ctx, startupDone: sender.done, write: conn.Write, disconnect: cancel, ready: make(chan struct{}),
			key: append([]byte(nil), mediaKey...), sequence: uint32(len(packets)), request: recordingMonthRequest,
		}
		r.controlProbe = calendar
		config.BindCalendar(calendar)
		defer func() {
			config.BindCalendar(nil)
			calendar.close()
			r.controlProbe = nil
		}()
	}
	readErr := r.ServeMediaConn(ctx, mediaStartConn{Conn: conn, sender: sender, calendar: calendar}, mediaKey, onVideo, onAudio)
	var startupErr error
	var senderStopped bool
	select {
	case startupErr = <-sendErr:
		senderStopped = true
	default:
	}
	cancel(nil)
	_ = conn.Close()
	if !senderStopped {
		<-sendErr
	}
	if probeResult != nil {
		probeErr := <-probeResult
		if startupErr != nil {
			return startupErr
		}
		return probeErr
	}
	if startupErr != nil && readErr != nil {
		return startupErr
	}
	if cause := context.Cause(ctx); cause != context.Canceled && cause != context.DeadlineExceeded {
		return cause
	}
	return readErr
}
