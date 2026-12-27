// [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
// Objective: Encode native speaker commands and proprietary PCM packets.
package lanmedia

import (
	"crypto/rand"
	"encoding/binary"
	"time"
)

func sealNativeDatagram(conversation, sequence uint32, pdu, key []byte) ([]byte, error) {
	iv := make([]byte, 16)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	sealed, err := sealMediaStartPDU(pdu, key, iv)
	if err != nil {
		return nil, err
	}
	packet := make([]byte, kcpHeaderLength+len(sealed))
	binary.LittleEndian.PutUint32(packet, conversation)
	packet[4] = kcpPush
	binary.LittleEndian.PutUint16(packet[6:], kcpAdvertiseWindow)
	binary.LittleEndian.PutUint32(packet[8:], uint32(time.Now().UnixMilli()))
	binary.LittleEndian.PutUint32(packet[12:], sequence)
	binary.LittleEndian.PutUint32(packet[20:], uint32(len(sealed)))
	copy(packet[24:], sealed)
	return appendHMACSHA1(packet, key), nil
}

func nativeControlPDU(requestID, command uint32, body []uint32) []byte {
	p := make([]byte, 20+4*len(body))
	fields := append([]uint32{mediaStartMagic, requestID, 0, command, uint32(len(body) * 4)}, body...)
	for i, v := range fields {
		binary.LittleEndian.PutUint32(p[i*4:], v)
	}
	return p
}

func buildNativeControl(sequence, requestID, command uint32, body []uint32, key []byte) ([]byte, error) {
	return sealNativeDatagram(MediaControlConversation, sequence, nativeControlPDU(requestID, command, body), key)
}

func buildTalkPCM(requestID uint32, format [4]uint32, timestamp uint32, pcm []byte) []byte {
	p := make([]byte, 32+len(pcm))
	for i, v := range []uint32{mediaStartMagic, requestID, format[0], format[1], format[2], format[3], timestamp, uint32(len(pcm))} {
		binary.LittleEndian.PutUint32(p[i*4:], v)
	}
	copy(p[32:], pcm)
	return p
}
