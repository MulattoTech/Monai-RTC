package lanmedia

import (
	"reflect"
	"testing"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #2
// Objective: Keep verified HEVC traffic out of H.264 error counters.
func TestMonaiHEVCDoesNotCountAsMalformedH264(t *testing.T) {
	r := &UDPReceiver{}
	r.observeVideoPacket(&rtp.Packet{Header: rtp.Header{PayloadType: 95, SequenceNumber: 10}, Payload: []byte{0x40, 0x01, 0x01}})
	r.observeVideoPacket(&rtp.Packet{Header: rtp.Header{PayloadType: 95, SequenceNumber: 12}, Payload: []byte{0x02, 0x01, 0x01}})
	stats := r.Stats()
	if stats.H264NALParseErrors != 0 || stats.H264SPSCount != 0 || stats.H264NonIDRSliceCount != 0 {
		t.Fatal("HEVC was interpreted as H.264")
	}
	if stats.VideoSequenceGaps != 1 {
		t.Fatal("HEVC sequence loss was not tracked")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Parse H.264 single NAL and aggregation packets, including valid SPS/PPS headers.
func TestParseH264NALUnits(t *testing.T) {
	sps := []byte{0x67, 0x42, 0x00, 0x1e, 0x80}
	pps := []byte{0x68, 0xc0}
	stap := []byte{0x78, 0, byte(len(sps))}
	stap = append(stap, sps...)
	stap = append(stap, 0, byte(len(pps)))
	stap = append(stap, pps...)

	tests := []struct {
		name string
		data []byte
		want []uint8
	}{
		{name: "single SPS", data: sps, want: []uint8{7}},
		{name: "single PPS", data: pps, want: []uint8{8}},
		{name: "IDR slice", data: []byte{0x65, 0xaa}, want: []uint8{5}},
		{name: "STAP-A SPS and PPS", data: stap, want: []uint8{7, 8}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			units, err := parseH264NALUnits(tt.data)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]uint8, len(units))
			for i, unit := range units {
				got[i] = unit.Type
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("NAL types = %v, want %v", got, tt.want)
			}
		})
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Reject malformed H.264 sequence parameter sets and aggregation lengths.
func TestParseH264NALUnitsRejectsMalformedParameterSets(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "truncated SPS", data: []byte{0x67, 0x42, 0x00}},
		{name: "truncated PPS", data: []byte{0x68, 0x80}},
		{name: "truncated STAP-A member", data: []byte{0x78, 0, 4, 0x67}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseH264NALUnits(tt.data); err == nil {
				t.Fatal("expected malformed H.264 payload to be rejected")
			}
		})
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Recognize fragmented SPS/PPS NAL types without treating fragments as complete headers.
func TestParseH264FUAFragments(t *testing.T) {
	units, err := parseH264NALUnits([]byte{0x7c, 0x87, 0x00})
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 1 || units[0].Type != 7 || !units[0].Fragmented {
		t.Fatalf("FU-A parse result = %+v", units)
	}
	for _, malformed := range [][]byte{
		{0x7c, 0xc7, 0x00}, // start and end bits set together
		{0x7c, 0xa7, 0x00}, // reserved bit set
		{0x7c, 0x87},       // no fragment payload
	} {
		if _, err := parseH264NALUnits(malformed); err == nil {
			t.Fatalf("expected malformed FU-A %x to be rejected", malformed)
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Count parsed H.264 sequence headers and expose RTP sequence gaps.
func TestUDPReceiverTracksH264HeadersAndSequenceGaps(t *testing.T) {
	receiver := &UDPReceiver{}
	for _, packet := range []*rtp.Packet{
		{Header: rtp.Header{SequenceNumber: 10}, Payload: []byte{0x67, 0x42, 0, 0x1e, 0x80}},
		{Header: rtp.Header{SequenceNumber: 12}, Payload: []byte{0x68, 0xc0}},
		{Header: rtp.Header{SequenceNumber: 13}, Payload: []byte{0x65, 0xaa}},
	} {
		receiver.observeVideoPacket(packet)
	}
	stats := receiver.Stats()
	if stats.H264SPSCount != 1 || stats.H264PPSCount != 1 || stats.H264IDRCount != 1 {
		t.Fatalf("H.264 NAL counters = SPS %d, PPS %d, IDR %d", stats.H264SPSCount, stats.H264PPSCount, stats.H264IDRCount)
	}
	if stats.VideoSequenceGaps != 1 || stats.VideoDuplicatePackets != 0 {
		t.Fatalf("RTP sequence counters = gaps %d, duplicates %d", stats.VideoSequenceGaps, stats.VideoDuplicatePackets)
	}
}
