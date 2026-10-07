// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"context"
	"errors"
	"net"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Join authenticated camera media reception to MediaMTX RTP publishing.
type RTPMediaBridge struct {
	receiver  *UDPReceiver
	publisher *RTPPublisher
	audio     *RTPPublisher
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Bind camera UDP before signaling and connect the MediaMTX ingest target.
func NewRTPMediaBridge(udpBindAddress, mediamtxRTPAddress string, audioRTPAddress ...string) (*RTPMediaBridge, error) {
	receiver, err := ListenUDP(udpBindAddress)
	if err != nil {
		return nil, err
	}
	publisher, err := NewRTPPublisher(mediamtxRTPAddress)
	if err != nil {
		_ = receiver.Close()
		return nil, err
	}
	bridge := &RTPMediaBridge{receiver: receiver, publisher: publisher}
	if len(audioRTPAddress) > 0 && audioRTPAddress[0] != "" {
		bridge.audio, err = NewRTPPublisher(audioRTPAddress[0])
		if err != nil {
			_ = receiver.Close()
			_ = publisher.Close()
			return nil, err
		}
	}
	return bridge, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Create a publisher for a media socket established by ICE negotiation.
func NewRTPMediaPublisher(mediamtxRTPAddress string, audioRTPAddress ...string) (*RTPMediaBridge, error) {
	publisher, err := NewRTPPublisher(mediamtxRTPAddress)
	if err != nil {
		return nil, err
	}
	bridge := &RTPMediaBridge{receiver: &UDPReceiver{}, publisher: publisher}
	if len(audioRTPAddress) > 0 && audioRTPAddress[0] != "" {
		bridge.audio, err = NewRTPPublisher(audioRTPAddress[0])
		if err != nil {
			_ = publisher.Close()
			return nil, err
		}
	}
	return bridge, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Expose the media socket that the LAN offer must advertise.
func (b *RTPMediaBridge) LocalAddr() *net.UDPAddr {
	if b == nil || b.receiver == nil {
		return nil
	}
	return b.receiver.LocalAddr()
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Authenticate and demux camera UDP packets, then publish video RTP to MediaMTX.
func (b *RTPMediaBridge) Serve(ctx context.Context, cameraIP net.IP, mediaKey []byte) error {
	if b == nil || b.receiver == nil || b.publisher == nil {
		return errors.New("RTP media bridge is closed")
	}
	return b.receiver.ServeMedia(ctx, cameraIP, mediaKey, func(packet *rtp.Packet) error {
		return b.publishVideo(packet)
	}, func(packet *rtp.Packet) error {
		if b.audio == nil {
			return nil
		}
		return b.audio.WriteRTP(monaiAudioRTP(packet))
	})
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Process camera AES/KCP datagrams carried over a selected ICE connection.
func (b *RTPMediaBridge) ServeICEConn(ctx context.Context, conn net.Conn, mediaKey []byte) error {
	if b == nil || b.receiver == nil || b.publisher == nil {
		return errors.New("RTP media bridge is closed")
	}
	return b.receiver.ServeMediaConn(ctx, conn, mediaKey, func(packet *rtp.Packet) error {
		return b.publishVideo(packet)
	}, func(packet *rtp.Packet) error {
		if b.audio == nil {
			return nil
		}
		return b.audio.WriteRTP(monaiAudioRTP(packet))
	})
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Start native video before publishing the authenticated camera media.
func (b *RTPMediaBridge) ServeICEConnWithStartup(ctx context.Context, conn net.Conn, mediaKey []byte, config MediaStartConfig) error {
	if b == nil || b.receiver == nil || b.publisher == nil {
		return errors.New("RTP media bridge is closed")
	}
	return b.receiver.ServeMediaConnWithStartup(ctx, conn, mediaKey, config, b.publishVideo, func(packet *rtp.Packet) error {
		if b.audio == nil {
			return nil
		}
		return b.audio.WriteRTP(monaiAudioRTP(packet))
	})
}

// This camera's PT95 IMM video uses milliseconds: live 20fps samples advanced
// 49/50/51 ticks per frame. Standard H265 RTP requires a 90kHz clock. Scale the
// full timestamp so fragments stay together and uint32 wrap remains consistent.
func monaiVideoRTP(packet *rtp.Packet) *rtp.Packet {
	if packet == nil || packet.PayloadType != 95 {
		return packet
	}
	copyPacket := *packet
	copyPacket.Timestamp *= 90
	// PT95 is proprietary/reserved. MediaMTX recognizes H265 only on a
	// dynamic payload type (96..127), enabling VPS/SPS/PPS caching in SDP.
	copyPacket.PayloadType = 96
	return &copyPacket
}

func (b *RTPMediaBridge) publishVideo(packet *rtp.Packet) error {
	return b.publisher.WriteRTP(monaiVideoRTP(packet))
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Read UDP ingest counters for service health reporting.
func (b *RTPMediaBridge) Stats() UDPStats {
	if b == nil || b.receiver == nil {
		return UDPStats{}
	}
	return b.receiver.Stats()
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Close both sides of the camera-to-MediaMTX media bridge.
func (b *RTPMediaBridge) Close() error {
	if b == nil {
		return nil
	}
	var receiverErr, publisherErr, audioErr error
	if b.receiver != nil {
		receiverErr = b.receiver.Close()
	}
	if b.publisher != nil {
		publisherErr = b.publisher.Close()
	}
	if b.audio != nil {
		audioErr = b.audio.Close()
	}
	return errors.Join(receiverErr, publisherErr, audioErr)
}
