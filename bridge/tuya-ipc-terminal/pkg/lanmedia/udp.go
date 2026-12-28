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
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/pion/rtp"
)

const udpReadPoll = 200 * time.Millisecond

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Track media datagram verification and video delivery counts.
type UDPStats struct {
	Datagrams             uint64
	Authenticated         uint64
	InvalidHMAC           uint64
	KCPMessages           uint64
	VideoRTPPacket        uint64
	VideoPayloadType      uint8
	AudioRTPPacket        uint64
	AudioSequenceGaps     uint64
	AudioDuplicatePackets uint64
	VideoSequenceGaps     uint64
	VideoDuplicatePackets uint64
	H264NALParseErrors    uint64
	H264SPSCount          uint64
	H264PPSCount          uint64
	H264IDRCount          uint64
	H264NonIDRSliceCount  uint64
	LastVideoPacketAt     time.Time
	LastAudioPacketAt     time.Time
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Bind the local UDP endpoint before LAN signaling advertises it.
type UDPReceiver struct {
	conn               *net.UDPConn
	closeOnce          sync.Once
	closeErr           error
	mu                 sync.Mutex
	stats              UDPStats
	haveVideoSequence  bool
	lastVideoSequence  uint16
	haveAudioSequence  bool
	lastAudioSequence  uint16
	loggedSPS          bool
	loggedPPS          bool
	diagnosticControls int
	diagnosticAudio    bool
	audioPCM16         bool
	controlProbe       interface{ observe([]byte) }
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Open an IPv4/IPv6 UDP endpoint for the camera media flow.
func ListenUDP(bindAddress string) (*UDPReceiver, error) {
	address, err := net.ResolveUDPAddr("udp", bindAddress)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", address)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(8 * 1024 * 1024)
	return &UDPReceiver{conn: conn}, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Expose the bound endpoint for LAN SDP and ICE candidate generation.
func (r *UDPReceiver) LocalAddr() *net.UDPAddr {
	if r == nil || r.conn == nil {
		return nil
	}
	address, _ := r.conn.LocalAddr().(*net.UDPAddr)
	return address
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Receive authenticated KCP media, ACK it, and deliver video RTP packets.
func (r *UDPReceiver) Serve(ctx context.Context, cameraIP net.IP, mediaKey []byte, onVideo func(*rtp.Packet) error) error {
	return r.ServeMedia(ctx, cameraIP, mediaKey, onVideo, nil)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #5
// Objective: Receive video and audio KCP channels and forward their original RTP packets independently.
func (r *UDPReceiver) ServeMedia(ctx context.Context, cameraIP net.IP, mediaKey []byte, onVideo, onAudio func(*rtp.Packet) error) error {
	if r == nil || r.conn == nil {
		return errors.New("UDP media receiver is closed")
	}
	conn := r.conn
	if len(mediaKey) != mediaKeyLength {
		return errors.New("media key must be 16 bytes")
	}
	if onVideo == nil && onAudio == nil {
		return errors.New("video or audio packet callback is required")
	}
	receivers := newKCPReceivers()
	buffer := make([]byte, 65535)
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		_ = conn.SetReadDeadline(time.Now().Add(udpReadPoll))
		n, remote, err := conn.ReadFromUDP(buffer)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return err
		}
		if cameraIP != nil && !remote.IP.Equal(cameraIP) {
			continue
		}
		if err := r.processDatagram(buffer[:n], mediaKey, receivers, func(ack []byte) error {
			_, err := conn.WriteToUDP(ack, remote)
			return err
		}, onVideo, onAudio); err != nil {
			return err
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Receive KCP datagrams over an ICE-selected UDP peer connection.
func (r *UDPReceiver) ServeConn(ctx context.Context, conn net.Conn, mediaKey []byte, onVideo func(*rtp.Packet) error) error {
	return r.ServeMediaConn(ctx, conn, mediaKey, onVideo, nil)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #5
// Objective: Forward video and audio RTP from the ICE-selected media connection.
func (r *UDPReceiver) ServeMediaConn(ctx context.Context, conn net.Conn, mediaKey []byte, onVideo, onAudio func(*rtp.Packet) error) error {
	if r == nil {
		return errors.New("UDP media receiver is closed")
	}
	if conn == nil {
		return errors.New("ICE media connection is required")
	}
	if len(mediaKey) != mediaKeyLength {
		return errors.New("media key must be 16 bytes")
	}
	if onVideo == nil && onAudio == nil {
		return errors.New("video or audio packet callback is required")
	}
	// ICE connections do not implement read deadlines. Close on cancellation
	// so an idle camera cannot strand this reader and its session resources.
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	buffer := make([]byte, 65535)
	receivers := newKCPReceivers()
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		_ = conn.SetReadDeadline(time.Now().Add(udpReadPoll))
		n, err := conn.Read(buffer)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := r.processDatagram(buffer[:n], mediaKey, receivers, func(ack []byte) error {
			_, err := conn.Write(ack)
			return err
		}, onVideo, onAudio); err != nil {
			return err
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Share authenticated KCP and IMM processing across raw UDP and ICE transports.
func newKCPReceivers() map[uint32]*KCPReceiver {
	return map[uint32]*KCPReceiver{
		MediaControlConversation: NewKCPReceiver(MediaControlConversation),
		VideoConversation:        NewKCPReceiver(VideoConversation),
		AudioConversation:        NewKCPReceiver(AudioConversation),
		ControlConversation:      NewKCPReceiver(ControlConversation),
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Share authenticated KCP and IMM processing across raw UDP and ICE transports.
func (r *UDPReceiver) processDatagram(datagram, mediaKey []byte, receivers map[uint32]*KCPReceiver, sendACK func([]byte) error, onVideo, onAudio func(*rtp.Packet) error) error {
	r.bump(func(stats *UDPStats) { stats.Datagrams++ })
	if len(datagram) < 4 {
		return nil
	}
	conversation := uint32(datagram[0]) | uint32(datagram[1])<<8 | uint32(datagram[2])<<16 | uint32(datagram[3])<<24
	receiver := receivers[conversation]
	if receiver == nil {
		return nil
	}
	messages, ack, err := receiver.FeedDatagram(datagram, mediaKey)
	if err != nil {
		r.bump(func(stats *UDPStats) { stats.InvalidHMAC++ })
		return nil
	}
	r.bump(func(stats *UDPStats) { stats.Authenticated++ })
	if len(ack) > 0 && sendACK != nil {
		if err := sendACK(ack); err != nil {
			return err
		}
	}
	for _, message := range messages {
		r.bump(func(stats *UDPStats) { stats.KCPMessages++ })
		if conversation != VideoConversation && conversation != AudioConversation {
			if r.controlProbe != nil {
				r.controlProbe.observe(message)
			}
			if isMonaiPCM16Description(message) {
				r.audioPCM16 = true
				log.Printf("Camera audio format confirmed: PCM16LE, 16000Hz, mono")
			}
			if os.Getenv("MONAI_MEDIA_DIAGNOSTICS") == "1" && r.diagnosticControls < 12 && len(message) >= 20 {
				r.diagnosticControls++
				log.Printf("camera control response: conv=%d header=%x bytes=%d", conversation, message[:20], len(message))
				if binary.LittleEndian.Uint32(message[12:16]) == 2 {
					log.Printf("camera audio description: %x", message[20:])
				}
			}
			continue
		}
		callback := onVideo
		if conversation == AudioConversation {
			if os.Getenv("MONAI_MEDIA_DIAGNOSTICS") == "1" && !r.diagnosticAudio {
				if offset, ok := locateIMMHeader(message); ok {
					log.Printf("camera audio wrapper: %x", message[:offset])
					r.diagnosticAudio = true
				}
			}
			callback = onAudio
		}
		if callback == nil {
			continue
		}
		packet, err := ParseIMMToRTP(message)
		if err != nil {
			continue
		}
		if conversation == AudioConversation && packet.PayloadType == 99 && (!r.audioPCM16 || len(packet.Payload)%2 != 0) {
			continue
		}
		if conversation == VideoConversation {
			r.observeVideoPacket(packet)
		} else {
			r.observeAudioPacket(packet)
		}
		if err := callback(packet); err != nil {
			return err
		}
		if conversation == VideoConversation {
			r.bump(func(stats *UDPStats) {
				stats.VideoRTPPacket++
				stats.LastVideoPacketAt = time.Now()
			})
		} else {
			r.bump(func(stats *UDPStats) {
				stats.AudioRTPPacket++
				stats.LastAudioPacketAt = time.Now()
			})
		}
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Track H.264 SPS/PPS/IDR/P-frame headers and RTP packet loss evidence.
func (r *UDPReceiver) observeVideoPacket(packet *rtp.Packet) {
	if r == nil || packet == nil {
		return
	}
	var logMessages []string
	r.mu.Lock()
	r.stats.VideoPayloadType = packet.PayloadType
	if r.haveVideoSequence {
		delta := uint16(packet.SequenceNumber - r.lastVideoSequence)
		switch {
		case delta == 0:
			r.stats.VideoDuplicatePackets++
		case delta < 0x8000:
			if delta > 1 {
				r.stats.VideoSequenceGaps += uint64(delta - 1)
			}
			r.lastVideoSequence = packet.SequenceNumber
		}
	} else {
		r.haveVideoSequence = true
		r.lastVideoSequence = packet.SequenceNumber
	}
	// This camera's verified HEVC stream uses PT 95. Its RTP is forwarded
	// unchanged; decoding and HEVC parameter-set validation belong to MediaMTX.
	if packet.PayloadType == 95 {
		r.mu.Unlock()
		return
	}
	units, parseErr := parseH264NALUnits(packet.Payload)
	if parseErr != nil {
		r.stats.H264NALParseErrors++
	} else {
		for _, unit := range units {
			if unit.Fragmented {
				continue
			}
			switch unit.Type {
			case 1:
				r.stats.H264NonIDRSliceCount++
			case 5:
				r.stats.H264IDRCount++
			case 7:
				r.stats.H264SPSCount++
				if !r.loggedSPS {
					r.loggedSPS = true
					logMessages = append(logMessages, fmt.Sprintf("camera H.264 SPS parsed: id=%d rtp_sequence=%d", unit.SPSID, packet.SequenceNumber))
				}
			case 8:
				r.stats.H264PPSCount++
				if !r.loggedPPS {
					r.loggedPPS = true
					logMessages = append(logMessages, fmt.Sprintf("camera H.264 PPS parsed: id=%d sps_id=%d rtp_sequence=%d", unit.PPSID, unit.SPSID, packet.SequenceNumber))
				}
			}
		}
	}
	r.mu.Unlock()
	for _, message := range logMessages {
		log.Print(message)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Stop a media receive loop by closing its UDP socket.
func (r *UDPReceiver) Close() error {
	if r == nil || r.conn == nil {
		return nil
	}
	r.closeOnce.Do(func() { r.closeErr = r.conn.Close() })
	return r.closeErr
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Read media receiver counters without exposing packet content.
func (r *UDPReceiver) Stats() UDPStats {
	if r == nil {
		return UDPStats{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Synchronize packet counters shared with observers.
func (r *UDPReceiver) bump(update func(*UDPStats)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	update(&r.stats)
}
