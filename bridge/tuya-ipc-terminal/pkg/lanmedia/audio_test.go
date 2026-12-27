// [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
// Objective: Pin the measured Monai PCM format and standard RTP conversion.
package lanmedia

import (
	"bytes"
	"encoding/binary"
	"github.com/pion/rtp"
	"testing"
)

func TestMonaiAudioNetworkOrderAndClock(t *testing.T) {
	source := &rtp.Packet{Header: rtp.Header{PayloadType: 99, Timestamp: 1000, SequenceNumber: 42}, Payload: []byte{0x34, 0x12, 0xfe, 0xff}}
	p := monaiAudioRTP(source)
	if p.PayloadType != 97 || p.Timestamp != 16000 || p.SequenceNumber != 42 || !bytes.Equal(p.Payload, []byte{0x12, 0x34, 0xff, 0xfe}) {
		t.Fatalf("audio conversion: %+v", p)
	}
	if source.Timestamp != 1000 || source.Payload[0] != 0x34 {
		t.Fatal("source mutated")
	}
}

func TestAudioSequenceDiagnostics(t *testing.T) {
	r := &UDPReceiver{}
	for _, seq := range []uint16{65534, 65535, 0, 2, 2} {
		r.observeAudioPacket(&rtp.Packet{Header: rtp.Header{SequenceNumber: seq}})
	}
	stats := r.Stats()
	if stats.AudioSequenceGaps != 1 || stats.AudioDuplicatePackets != 1 {
		t.Fatalf("audio counters: %+v", stats)
	}
}

func TestMonaiAudioDescriptionRequiresExactVerifiedProfile(t *testing.T) {
	p := make([]byte, 44)
	for i, v := range []uint32{0x12345678, 0x10006, 1, 2, 24, 0, 1, 129, 3, 1, 0} {
		binary.LittleEndian.PutUint32(p[i*4:], v)
	}
	if !isMonaiPCM16Description(p) {
		t.Fatal("verified camera response rejected")
	}
	for offset, corrupt := range map[int]byte{4: 7, 8: 0, 12: 8, 14: 1, 16: 25} {
		wrong := append([]byte(nil), p...)
		wrong[offset] = corrupt
		if isMonaiPCM16Description(wrong) {
			t.Fatalf("invalid reply accepted after changing byte %d", offset)
		}
	}
	p[32] = 8
	if isMonaiPCM16Description(p) {
		t.Fatal("unknown sample rate accepted")
	}
	if isMonaiPCM16Description(p[:20]) {
		t.Fatal("short response accepted")
	}
}
