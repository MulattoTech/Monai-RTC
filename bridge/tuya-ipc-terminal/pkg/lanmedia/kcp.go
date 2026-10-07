// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	kcpHeaderLength     = 24
	kcpPush             = 0x51
	kcpACK              = 0x52
	kcpWAsk             = 0x53
	kcpWIns             = 0x54
	kcpReceiveWindow    = 1024
	kcpAdvertiseWindow  = 512
	maxKCPMessageLength = 8 << 20
)

const (
	// VideoConversation is the Tuya KCP channel used for camera video.
	VideoConversation uint32 = 1
	// AudioConversation is the Tuya KCP channel used for camera audio.
	AudioConversation uint32 = 2
	// ControlConversation is a separate Tuya control channel; startup uses conv=0.
	ControlConversation uint32 = 0x010000f3
)

type kcpSegment struct {
	sequence uint32
	fragment uint8
	data     []byte
}

type kcpAck struct {
	sequence  uint32
	timestamp uint32
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Reassemble ordered and encrypted Tuya media KCP messages per channel.
type KCPReceiver struct {
	perSegmentTags bool
	conversation   uint32
	nextSequence   uint32
	window         uint32
	buffered       map[uint32]kcpSegment
	ready          []kcpSegment
	acks           []kcpAck
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Create a receive channel for one KCP conversation ID.
func NewKCPReceiver(conversation uint32) *KCPReceiver {
	return &KCPReceiver{conversation: conversation, window: kcpReceiveWindow, buffered: make(map[uint32]kcpSegment)}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Authenticate, decrypt, reassemble, and ACK one UDP KCP datagram.
func (r *KCPReceiver) FeedDatagram(datagram, mediaKey []byte) ([][]byte, []byte, error) {
	if r == nil {
		return nil, nil, errors.New("KCP receiver is nil")
	}
	body, perSegmentTags, err := authenticateKCPDatagram(datagram, mediaKey)
	if err != nil {
		return nil, nil, err
	}
	r.perSegmentTags = r.perSegmentTags || perSegmentTags
	for len(body) >= kcpHeaderLength {
		conversation := binary.LittleEndian.Uint32(body[0:4])
		if conversation != r.conversation {
			return nil, nil, fmt.Errorf("KCP conversation %d does not match receiver %d", conversation, r.conversation)
		}
		command, fragment := body[4], body[5]
		timestamp := binary.LittleEndian.Uint32(body[8:12])
		sequence := binary.LittleEndian.Uint32(body[12:16])
		length := binary.LittleEndian.Uint32(body[20:24])
		if uint64(length) > uint64(len(body)-kcpHeaderLength) {
			return nil, nil, errors.New("KCP segment length exceeds UDP datagram")
		}
		segmentPayload := body[kcpHeaderLength : kcpHeaderLength+int(length)]
		switch command {
		case kcpPush:
			// ACK old duplicates as well as new in-window data. The camera may
			// retransmit a delivered PUSH after losing our earlier ACK.
			if int32(sequence-r.nextSequence) < int32(r.window) {
				r.acks = append(r.acks, kcpAck{sequence: sequence, timestamp: timestamp})
			}
			if err := r.acceptPush(sequence, fragment, segmentPayload, mediaKey); err != nil {
				return nil, nil, err
			}
		case kcpACK, kcpWAsk, kcpWIns:
			// The camera's send-side control is irrelevant to this receive-only channel.
		default:
			return nil, nil, fmt.Errorf("unknown KCP command 0x%02x", command)
		}
		body = body[kcpHeaderLength+int(length):]
	}
	if len(body) != 0 {
		return nil, nil, errors.New("KCP datagram ends with a truncated segment header")
	}
	messages, err := r.drainMessages()
	if err != nil {
		return nil, nil, err
	}
	ackDatagram := r.buildACKDatagram(mediaKey)
	return messages, ackDatagram, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Insert an in-window segment and advance contiguous receive order.
func (r *KCPReceiver) acceptPush(sequence uint32, fragment uint8, encrypted, key []byte) error {
	distance := sequence - r.nextSequence
	if distance >= r.window {
		return nil
	}
	if _, exists := r.buffered[sequence]; exists {
		return nil
	}
	plaintext, err := decryptSegmentCBC(encrypted, key)
	if err != nil {
		return err
	}
	r.buffered[sequence] = kcpSegment{sequence: sequence, fragment: fragment, data: plaintext}
	for {
		segment, ok := r.buffered[r.nextSequence]
		if !ok {
			break
		}
		delete(r.buffered, r.nextSequence)
		r.ready = append(r.ready, segment)
		r.nextSequence++
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Drain complete KCP messages by fragment-countdown boundaries.
func (r *KCPReceiver) drainMessages() ([][]byte, error) {
	var messages [][]byte
	for len(r.ready) > 0 {
		end := -1
		total := 0
		for index, segment := range r.ready {
			total += len(segment.data)
			if total > maxKCPMessageLength {
				return nil, errors.New("reassembled KCP message exceeds configured limit")
			}
			if segment.fragment == 0 {
				end = index
				break
			}
		}
		if end < 0 {
			break
		}
		message := make([]byte, 0, total)
		for _, segment := range r.ready[:end+1] {
			message = append(message, segment.data...)
		}
		r.ready = r.ready[end+1:]
		messages = append(messages, message)
	}
	return messages, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Encode pending KCP ACK segments and authenticate their UDP datagram.
func (r *KCPReceiver) buildACKDatagram(key []byte) []byte {
	if len(r.acks) == 0 {
		return nil
	}
	body := make([]byte, 0, len(r.acks)*kcpHeaderLength)
	for _, ack := range r.acks {
		segment := make([]byte, kcpHeaderLength)
		binary.LittleEndian.PutUint32(segment[0:4], r.conversation)
		segment[4] = kcpACK
		binary.LittleEndian.PutUint16(segment[6:8], kcpAdvertiseWindow)
		binary.LittleEndian.PutUint32(segment[8:12], ack.timestamp)
		binary.LittleEndian.PutUint32(segment[12:16], ack.sequence)
		binary.LittleEndian.PutUint32(segment[16:20], r.nextSequence)
		if r.perSegmentTags {
			segment = appendHMACSHA1(segment, key)
		}
		body = append(body, segment...)
	}
	r.acks = r.acks[:0]
	if r.perSegmentTags {
		return body
	}
	return appendHMACSHA1(body, key)
}

// Accept the legacy aggregate tag and the target camera's separately tagged
// segments. Authenticate the entire packet before changing receive/ACK state.
func authenticateKCPDatagram(datagram, key []byte) ([]byte, bool, error) {
	if body, err := verifyAndStripDatagramHMAC(datagram, key); err == nil {
		return body, false, nil
	}
	var body []byte
	for len(datagram) > 0 {
		if len(datagram) < kcpHeaderLength+mediaHMACTag {
			return nil, false, errors.New("truncated authenticated KCP segment")
		}
		length := binary.LittleEndian.Uint32(datagram[20:24])
		if uint64(length) > uint64(len(datagram)-kcpHeaderLength-mediaHMACTag) {
			return nil, false, errors.New("authenticated KCP segment length exceeds datagram")
		}
		end := kcpHeaderLength + int(length) + mediaHMACTag
		segment, err := verifyAndStripDatagramHMAC(datagram[:end], key)
		if err != nil {
			return nil, false, err
		}
		body = append(body, segment...)
		datagram = datagram[end:]
	}
	if len(body) == 0 {
		return nil, false, errors.New("empty authenticated KCP datagram")
	}
	return body, true, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Append the per-datagram HMAC after encoding a KCP response.
func appendHMACSHA1(body, key []byte) []byte {
	mac := hmacSHA1(body, key)
	return append(append([]byte(nil), body...), mac...)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Compute the protocol HMAC-SHA1 for ACK datagrams.
func hmacSHA1(body, key []byte) []byte {
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(body)
	return mac.Sum(nil)
}
