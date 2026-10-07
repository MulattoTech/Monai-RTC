package lanmedia

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"errors"
	"fmt"
)

const (
	mediaKeyLength = 16
	mediaIVLength  = aes.BlockSize
	mediaHMACTag   = sha1.Size
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Verify and remove the per-datagram media HMAC-SHA1 tag.
func verifyAndStripDatagramHMAC(datagram, key []byte) ([]byte, error) {
	if len(key) != mediaKeyLength {
		return nil, errors.New("media key must be 16 bytes")
	}
	if len(datagram) < kcpHeaderLength+mediaHMACTag {
		return nil, fmt.Errorf("media datagram is %d bytes; shorter than header and HMAC", len(datagram))
	}
	body, tag := datagram[:len(datagram)-mediaHMACTag], datagram[len(datagram)-mediaHMACTag:]
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(body)
	if !hmac.Equal(tag, mac.Sum(nil)) {
		return nil, errors.New("media datagram HMAC-SHA1 validation failed")
	}
	return body, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Decrypt one inline-IV AES-128-CBC segment and validate its padding.
func decryptSegmentCBC(segment, key []byte) ([]byte, error) {
	if len(key) != mediaKeyLength {
		return nil, errors.New("media key must be 16 bytes")
	}
	if len(segment) < mediaIVLength+aes.BlockSize {
		return nil, errors.New("encrypted KCP segment is shorter than IV and one AES block")
	}
	ciphertext := segment[mediaIVLength:]
	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, errors.New("AES-CBC segment ciphertext is not block aligned")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plaintext := append([]byte(nil), ciphertext...)
	cipher.NewCBCDecrypter(block, segment[:mediaIVLength]).CryptBlocks(plaintext, plaintext)
	pad := int(plaintext[len(plaintext)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(plaintext) {
		return nil, errors.New("invalid AES-CBC PKCS#7 padding")
	}
	for _, value := range plaintext[len(plaintext)-pad:] {
		if int(value) != pad {
			return nil, errors.New("invalid AES-CBC PKCS#7 padding")
		}
	}
	return plaintext[:len(plaintext)-pad], nil
}
