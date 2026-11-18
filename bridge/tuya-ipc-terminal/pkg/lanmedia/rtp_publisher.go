package lanmedia

import (
	"errors"
	"net"
	"sync"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Send depacketized RTP frames to a MediaMTX UDP/RTP source.
type RTPPublisher struct {
	conn      *net.UDPConn
	closeOnce sync.Once
	closeErr  error
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Connect an RTP publisher to the configured MediaMTX ingest socket.
func NewRTPPublisher(address string) (*RTPPublisher, error) {
	remote, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, remote)
	if err != nil {
		return nil, err
	}
	_ = conn.SetWriteBuffer(8 * 1024 * 1024)
	return &RTPPublisher{conn: conn}, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Serialize one RTP packet and send it to MediaMTX over UDP.
func (p *RTPPublisher) WriteRTP(packet *rtp.Packet) error {
	if p == nil || p.conn == nil {
		return errors.New("RTP publisher is closed")
	}
	if packet == nil {
		return errors.New("RTP packet is required")
	}
	wire, err := packet.Marshal()
	if err != nil {
		return err
	}
	_, err = p.conn.Write(wire)
	return err
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Close the MediaMTX RTP publishing socket once.
func (p *RTPPublisher) Close() error {
	if p == nil || p.conn == nil {
		return nil
	}
	p.closeOnce.Do(func() { p.closeErr = p.conn.Close() })
	return p.closeErr
}
