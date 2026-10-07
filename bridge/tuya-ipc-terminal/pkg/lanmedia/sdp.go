package lanmedia

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Extract the single 16-byte media key advertised in Tuya SDP.
func ExtractSDPAESKey(sdp string) ([]byte, error) {
	const attribute = "a=aes-key:"
	var encoded string
	count := 0
	for _, line := range strings.Split(strings.ReplaceAll(sdp, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, attribute) {
			count++
			encoded = strings.TrimSpace(strings.TrimPrefix(line, attribute))
		}
	}
	if count != 1 {
		return nil, errors.New("SDP must contain exactly one aes-key attribute")
	}
	if encoded == "" {
		return nil, errors.New("SDP aes-key attribute is empty")
	}

	// Tuya SDK builds have represented this attribute as hex, base64, or the
	// literal 16-byte key. Accept only encodings that resolve to AES-128.
	if len(encoded) == 32 {
		if key, err := hex.DecodeString(encoded); err == nil && len(key) == 16 {
			return key, nil
		}
	}
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if key, err := encoding.DecodeString(encoded); err == nil && len(key) == 16 {
			return key, nil
		}
	}
	if len(encoded) == 16 {
		return []byte(encoded), nil
	}
	return nil, errors.New("SDP aes-key attribute must encode exactly 16 bytes")
}
