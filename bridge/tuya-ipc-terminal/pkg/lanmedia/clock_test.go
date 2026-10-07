// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #3
// Objective: Convert observed Monai millisecond HEVC timestamps to RTP 90kHz.
package lanmedia

import (
	"github.com/pion/rtp"
	"testing"
)

func TestMonaiHEVCClock(t *testing.T) {
	first := &rtp.Packet{Header: rtp.Header{PayloadType: 95, Timestamp: 1038471787}}
	second := &rtp.Packet{Header: rtp.Header{PayloadType: 95, Timestamp: 1038471837}}
	a, b := monaiVideoRTP(first), monaiVideoRTP(second)
	if a.PayloadType != 96 || first.PayloadType != 95 {
		t.Fatal("wire PT95 must become standard H265 PT96 without modifying input")
	}
	if b.Timestamp-a.Timestamp != 4500 {
		t.Fatalf("50ms frame delta is %d, want4500", b.Timestamp-a.Timestamp)
	}
	if first.Timestamp != 1038471787 {
		t.Fatal("mutated parser packet")
	}
	regular := &rtp.Packet{Header: rtp.Header{PayloadType: 96, Timestamp: 90000}}
	if monaiVideoRTP(regular).Timestamp != 90000 {
		t.Fatal("changed standard RTP clock")
	}
}
