// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
)

const (
	// MediaControlConversation is the fresh-session media-start KCP channel.
	MediaControlConversation uint32 = 0
	mediaStartMagic          uint32 = 0x12345678
	mediaStartAuthCode       int32  = 0
	mediaStartMaxPassword           = 63
	mediaAudioInfoRequest    uint32 = 0x10006
	mediaAudioInfoCommand    uint16 = 2
)

// [AI-CONTRIBUTION]
// Agent / Persona: GPT-6
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Build the native suite-3 conversation-0 media-start datagrams.
// BuildMediaStartDatagrams creates AUTH, VERSION, and the three native media-start
// PUSHes. It only builds bytes; transmission, acknowledgement, and retry policy
// remain the caller's responsibility.
func BuildMediaStartDatagrams(cameraPassword string, localKey, mediaKey []byte, requestedClarity ...int) ([][]byte, error) {
	clarity := 4
	if len(requestedClarity) > 1 {
		return nil, errors.New("only one clarity is allowed")
	}
	if len(requestedClarity) == 1 && requestedClarity[0] != 0 {
		clarity = requestedClarity[0]
	}
	if clarity != 2 && clarity != 4 && clarity != 8 {
		return nil, errors.New("clarity must be 2 (SD), 4 (HD), or 8 (UHD)")
	}
	if cameraPassword == "" {
		return nil, errors.New("camera media password must not be empty")
	}
	if len(cameraPassword) > mediaStartMaxPassword {
		return nil, fmt.Errorf("camera media password exceeds %d bytes", mediaStartMaxPassword)
	}
	if len(localKey) != mediaKeyLength {
		return nil, errors.New("LAN local key must be 16 bytes")
	}
	if len(mediaKey) != mediaKeyLength {
		return nil, errors.New("media key must be 16 bytes")
	}
	wirePassword := deriveMediaStartPassword(cameraPassword, localKey)
	pdus := [][]byte{
		buildMediaStartAuthPDU(wirePassword),
		mediaStartVersionPDU(),
		mediaStartPDU(0),
		mediaStartPDU(1),
		mediaStartPDU(2),
		// QueryAudioInfo in the native SDK: command2, four-byte channel0.
		nativeControlPDU(mediaAudioInfoRequest, uint32(mediaAudioInfoCommand), []uint32{0}),
	}
	binary.LittleEndian.PutUint32(pdus[2][24:28], uint32(clarity))
	datagrams := make([][]byte, 0, len(pdus))
	for sequence, pdu := range pdus {
		iv := make([]byte, aes.BlockSize)
		if _, err := rand.Read(iv); err != nil {
			return nil, fmt.Errorf("generate media-start IV: %w", err)
		}
		sealed, err := sealMediaStartPDU(pdu, mediaKey, iv)
		if err != nil {
			return nil, err
		}
		segment := make([]byte, kcpHeaderLength+len(sealed))
		binary.LittleEndian.PutUint32(segment[0:4], MediaControlConversation)
		segment[4] = kcpPush
		segment[5] = 0
		binary.LittleEndian.PutUint16(segment[6:8], kcpAdvertiseWindow)
		binary.LittleEndian.PutUint32(segment[8:12], 0)
		binary.LittleEndian.PutUint32(segment[12:16], uint32(sequence))
		binary.LittleEndian.PutUint32(segment[16:20], 0)
		binary.LittleEndian.PutUint32(segment[20:24], uint32(len(sealed)))
		copy(segment[24:], sealed)
		datagrams = append(datagrams, appendHMACSHA1(segment, mediaKey))
	}
	return datagrams, nil
}

func deriveMediaStartPassword(cameraPassword string, localKey []byte) string {
	sum := md5.Sum(append(append([]byte(cameraPassword), []byte("||")...), localKey...))
	return hex.EncodeToString(sum[:])
}

func buildMediaStartAuthPDU(wirePassword string) []byte {
	pdu := make([]byte, 104)
	binary.LittleEndian.PutUint32(pdu[0:4], mediaStartMagic)
	binary.LittleEndian.PutUint32(pdu[4:8], uint32(mediaStartAuthCode))
	copy(pdu[8:40], []byte("admin"))
	copy(pdu[40:104], []byte(wirePassword))
	return pdu
}

func mediaStartVersionPDU() []byte {
	return []byte{0x78, 0x56, 0x34, 0x12, 0, 0, 0, 0, 0, 0, 0, 0, 0x0a, 0, 0, 0, 4, 0, 0, 0, 0, 0, 1, 0}
}

func mediaStartPDU(index int) []byte {
	pdus := [3][]byte{
		{0x78, 0x56, 0x34, 0x12, 4, 0, 1, 0, 0, 0, 0, 0, 9, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 4, 0, 0, 0},
		{0x78, 0x56, 0x34, 0x12, 3, 0, 1, 0, 0, 0, 0, 0, 6, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		{0x78, 0x56, 0x34, 0x12, 5, 0, 1, 0, 0, 0, 0, 0, 6, 0, 4, 0, 8, 0, 0, 0, 0, 0, 0, 0, 4, 0, 0, 0},
	}
	return append([]byte(nil), pdus[index]...)
}

func sealMediaStartPDU(pdu, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	padding := aes.BlockSize - (len(pdu) % aes.BlockSize)
	plaintext := make([]byte, len(pdu)+padding)
	copy(plaintext, pdu)
	for i := len(pdu); i < len(plaintext); i++ {
		plaintext[i] = byte(padding)
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(plaintext, plaintext)
	return append(append([]byte(nil), iv...), plaintext...), nil
}
