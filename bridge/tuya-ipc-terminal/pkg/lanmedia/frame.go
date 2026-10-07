package lanmedia

import (
	"encoding/binary"
	"errors"

	"github.com/pion/rtp"
)

const (
	immWrapperBase       = 28
	immWrapperWithMeta   = 36
	immFlagsOffset       = 16
	immFlagsWithMetadata = 8
	fixedRTPHeaderLength = 12
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Locate and convert Tuya's fixed-header IMM media frame into RTP.
func ParseIMMToRTP(message []byte) (*rtp.Packet, error) {
	offset, ok := locateIMMHeader(message)
	if !ok {
		return nil, errors.New("reassembled KCP message is not a valid IMM media frame")
	}
	header := message[offset : offset+fixedRTPHeaderLength]
	payload := append([]byte(nil), message[offset+fixedRTPHeaderLength:]...)
	packet := &rtp.Packet{
		Header: rtp.Header{
			Version:        2,
			Marker:         header[1]&0x80 != 0,
			PayloadType:    header[1] & 0x7f,
			SequenceNumber: binary.BigEndian.Uint16(header[2:4]),
			Timestamp:      binary.BigEndian.Uint32(header[4:8]),
			SSRC:           binary.BigEndian.Uint32(header[8:12]),
		},
		Payload: payload,
	}
	if len(payload) == 0 {
		return nil, errors.New("IMM media frame has an empty RTP payload")
	}
	return packet, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Find the fixed 12-byte media header using IMM wrapper length anchors.
func locateIMMHeader(message []byte) (int, bool) {
	if len(message) < immWrapperBase {
		return 0, false
	}
	flags := binary.LittleEndian.Uint32(message[immFlagsOffset : immFlagsOffset+4])
	offset := immWrapperBase
	if flags == immFlagsWithMetadata {
		offset = immWrapperWithMeta
	}
	return offset, isIMMOffset(message, offset)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Validate IMM header marker and wrapper's self-described RTP length.
func isIMMOffset(message []byte, offset int) bool {
	if offset < 4 || offset+fixedRTPHeaderLength > len(message) {
		return false
	}
	if message[offset]&0xc0 != 0x80 {
		return false
	}
	return binary.LittleEndian.Uint32(message[offset-4:offset]) == uint32(len(message)-offset)
}
