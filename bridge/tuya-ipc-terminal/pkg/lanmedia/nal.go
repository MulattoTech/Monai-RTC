package lanmedia

import (
	"errors"
	"fmt"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Parse H.264 RTP payloads and validate sequence parameter sets.
type H264NALUnit struct {
	Type       uint8
	SPSID      uint32
	PPSID      uint32
	Fragmented bool
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Extract H.264 NAL units from single-NAL, STAP-A, and FU-A RTP payloads.
func parseH264NALUnits(payload []byte) ([]H264NALUnit, error) {
	if len(payload) == 0 {
		return nil, errors.New("empty H.264 RTP payload")
	}
	nalType := payload[0] & 0x1f
	switch {
	case nalType >= 1 && nalType <= 23:
		unit, err := parseH264SingleNAL(payload)
		if err != nil {
			return nil, err
		}
		return []H264NALUnit{unit}, nil
	case nalType == 24: // STAP-A
		if payload[0]&0x80 != 0 {
			return nil, errors.New("H.264 STAP-A has forbidden_zero_bit set")
		}
		units := make([]H264NALUnit, 0, 2)
		for offset := 1; offset < len(payload); {
			if len(payload)-offset < 2 {
				return nil, errors.New("truncated H.264 STAP-A NAL length")
			}
			size := int(payload[offset])<<8 | int(payload[offset+1])
			offset += 2
			if size == 0 || size > len(payload)-offset {
				return nil, errors.New("invalid H.264 STAP-A NAL length")
			}
			unit, err := parseH264SingleNAL(payload[offset : offset+size])
			if err != nil {
				return nil, fmt.Errorf("parse H.264 STAP-A member: %w", err)
			}
			units = append(units, unit)
			offset += size
		}
		if len(units) == 0 {
			return nil, errors.New("H.264 STAP-A contains no NAL units")
		}
		return units, nil
	case nalType == 28: // FU-A; the payload is incomplete until fragments are reassembled.
		if len(payload) < 3 || payload[0]&0x80 != 0 || payload[1]&0x20 != 0 || payload[1]&0xc0 == 0xc0 {
			return nil, errors.New("invalid H.264 FU-A header")
		}
		fragmentType := payload[1] & 0x1f
		if fragmentType == 0 || fragmentType >= 24 {
			return nil, errors.New("invalid H.264 FU-A NAL type")
		}
		return []H264NALUnit{{Type: fragmentType, Fragmented: true}}, nil
	default:
		return nil, fmt.Errorf("unsupported H.264 RTP packetization type %d", nalType)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Validate individual H.264 NAL headers and parse SPS/PPS identifiers.
func parseH264SingleNAL(payload []byte) (H264NALUnit, error) {
	if len(payload) < 1 || payload[0]&0x80 != 0 {
		return H264NALUnit{}, errors.New("invalid H.264 NAL header")
	}
	unit := H264NALUnit{Type: payload[0] & 0x1f}
	if unit.Type == 0 || unit.Type >= 24 {
		return H264NALUnit{}, fmt.Errorf("invalid H.264 single-NAL type %d", unit.Type)
	}
	switch unit.Type {
	case 7:
		spsID, err := parseH264SPSID(payload)
		if err != nil {
			return H264NALUnit{}, err
		}
		unit.SPSID = spsID
	case 8:
		ppsID, spsID, err := parseH264PPSIDs(payload)
		if err != nil {
			return H264NALUnit{}, err
		}
		unit.PPSID, unit.SPSID = ppsID, spsID
	}
	return unit, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Parse a minimally valid H.264 SPS profile and sequence parameter set identifier.
func parseH264SPSID(nal []byte) (uint32, error) {
	rbsp, err := h264RBSP(nal[1:])
	if err != nil {
		return 0, fmt.Errorf("invalid H.264 SPS: %w", err)
	}
	if len(rbsp) < 4 || rbsp[1]&0x03 != 0 {
		return 0, errors.New("invalid H.264 SPS profile/constraint/level fields")
	}
	reader := h264BitReader{data: rbsp[3:]}
	spsID, err := reader.readUE()
	if err != nil || spsID > 31 {
		return 0, errors.New("invalid H.264 SPS identifier")
	}
	return spsID, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Parse H.264 PPS and referenced SPS identifiers from RBSP bit fields.
func parseH264PPSIDs(nal []byte) (uint32, uint32, error) {
	rbsp, err := h264RBSP(nal[1:])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid H.264 PPS: %w", err)
	}
	reader := h264BitReader{data: rbsp}
	ppsID, err := reader.readUE()
	if err != nil || ppsID > 255 {
		return 0, 0, errors.New("invalid H.264 PPS identifier")
	}
	spsID, err := reader.readUE()
	if err != nil || spsID > 31 {
		return 0, 0, errors.New("invalid H.264 PPS SPS reference")
	}
	return ppsID, spsID, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Remove H.264 emulation-prevention bytes before reading RBSP syntax.
func h264RBSP(ebsp []byte) ([]byte, error) {
	rbsp := make([]byte, 0, len(ebsp))
	zeroCount := 0
	for i := 0; i < len(ebsp); i++ {
		value := ebsp[i]
		if zeroCount >= 2 && value == 0x03 {
			if i+1 >= len(ebsp) || ebsp[i+1] > 0x03 {
				return nil, errors.New("invalid emulation-prevention byte")
			}
			zeroCount = 0
			continue
		}
		rbsp = append(rbsp, value)
		if value == 0 {
			zeroCount++
		} else {
			zeroCount = 0
		}
	}
	return rbsp, nil
}

type h264BitReader struct {
	data []byte
	bit  int
}

func (r *h264BitReader) readBit() (uint32, error) {
	if r.bit >= len(r.data)*8 {
		return 0, errors.New("truncated H.264 RBSP")
	}
	value := uint32((r.data[r.bit/8] >> (7 - uint(r.bit%8))) & 1)
	r.bit++
	return value, nil
}

func (r *h264BitReader) readUE() (uint32, error) {
	leadingZeroes := uint32(0)
	for {
		bit, err := r.readBit()
		if err != nil {
			return 0, err
		}
		if bit == 1 {
			break
		}
		leadingZeroes++
		if leadingZeroes > 31 {
			return 0, errors.New("H.264 Exp-Golomb value overflows uint32")
		}
	}
	value := uint32(0)
	for i := uint32(0); i < leadingZeroes; i++ {
		bit, err := r.readBit()
		if err != nil {
			return 0, err
		}
		value = (value << 1) | bit
	}
	return (uint32(1)<<leadingZeroes - 1) + value, nil
}
