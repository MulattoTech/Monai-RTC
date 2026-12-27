// [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
// Objective: Publish the target camera's verified PCM16 audio as standard L16 RTP.
package lanmedia

import (
	"encoding/binary"

	"github.com/pion/rtp"
)

type nativeReply struct {
	requestID uint32
	command   uint16
	status    uint16
	payload   []byte
}

func parseNativeReply(p []byte) (nativeReply, bool) {
	const header = 20
	if len(p) < header || binary.LittleEndian.Uint32(p[:4]) != mediaStartMagic ||
		binary.LittleEndian.Uint32(p[8:12]) != 1 ||
		uint64(binary.LittleEndian.Uint32(p[16:20])) != uint64(len(p)-header) {
		return nativeReply{}, false
	}
	return nativeReply{
		requestID: binary.LittleEndian.Uint32(p[4:8]),
		command:   binary.LittleEndian.Uint16(p[12:14]),
		status:    binary.LittleEndian.Uint16(p[14:16]),
		payload:   p[header:],
	}, true
}

// QueryAudioInfo returned [channel0, enabled1, codec0x81, rateIndex3,
// bitIndex1, channelIndex0]. The SDK rate table maps3 to16000Hz.
// Live frames:512bytes/16ms, PCM signed16 little-endian, mono.
// Restrict this adapter to that measured profile; other cameras need their
// own capability negotiation, never a universal assumption about PT99.
func isMonaiPCM16Description(p []byte) bool {
	reply, ok := parseNativeReply(p)
	if !ok || reply.requestID != mediaAudioInfoRequest || reply.command != mediaAudioInfoCommand ||
		reply.status != 0 || len(reply.payload) != 24 {
		return false
	}
	for i, want := range []uint32{0, 1, 129, 3, 1, 0} {
		if binary.LittleEndian.Uint32(reply.payload[i*4:]) != want {
			return false
		}
	}
	return true
}

func monaiAudioRTP(p *rtp.Packet) *rtp.Packet {
	if p == nil || p.PayloadType != 99 {
		return p
	}
	result := *p
	result.PayloadType = 97
	result.Timestamp *= 16
	result.Payload = append([]byte(nil), p.Payload...)
	// RFC3551 L16 is network byte order; Monai PCM is little-endian.
	for i := 0; i+1 < len(result.Payload); i += 2 {
		result.Payload[i], result.Payload[i+1] = result.Payload[i+1], result.Payload[i]
	}
	return &result
}

func (r *UDPReceiver) observeAudioPacket(p *rtp.Packet) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.haveAudioSequence {
		delta := int16(p.SequenceNumber - r.lastAudioSequence)
		if delta <= 0 {
			r.stats.AudioDuplicatePackets++
			return
		}
		if delta > 1 {
			r.stats.AudioSequenceGaps += uint64(delta - 1)
		}
	}
	r.haveAudioSequence = true
	r.lastAudioSequence = p.SequenceNumber
}
