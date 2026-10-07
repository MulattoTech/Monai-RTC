// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Verify encrypted native AUTH and media-start packet contents.
func TestBuildMediaStartDatagramsUsesAuthVersionAndNativePDUOrder(t *testing.T) {
	localKey := []byte("0123456789abcdef")
	mediaKey := []byte("fedcba9876543210")
	dgs, err := BuildMediaStartDatagrams("camera-password", localKey, mediaKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(dgs) != 6 {
		t.Fatalf("datagrams=%d, want 6", len(dgs))
	}
	expected := [][]byte{mediaStartAuthPDUForTest("camera-password", localKey), mediaStartVersionPDUForTest(), mediaStartPDUForTest(0), mediaStartPDUForTest(1), mediaStartPDUForTest(2)}
	expected = append(expected, []byte{0x78, 0x56, 0x34, 0x12, 6, 0, 1, 0, 0, 0, 0, 0, 2, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0})
	for i, dg := range dgs {
		body, err := verifyAndStripDatagramHMAC(dg, mediaKey)
		if err != nil {
			t.Fatalf("datagram %d HMAC: %v", i, err)
		}
		if binary.LittleEndian.Uint32(body[0:4]) != MediaControlConversation || body[4] != kcpPush || body[5] != 0 {
			t.Fatalf("datagram %d KCP header mismatch", i)
		}
		if binary.LittleEndian.Uint32(body[12:16]) != uint32(i) || binary.LittleEndian.Uint32(body[16:20]) != 0 || binary.LittleEndian.Uint16(body[6:8]) != kcpAdvertiseWindow {
			t.Fatalf("datagram %d sequence/una/window mismatch", i)
		}
		n := binary.LittleEndian.Uint32(body[20:24])
		got, err := decryptSegmentCBC(body[24:24+n], mediaKey)
		if err != nil {
			t.Fatalf("datagram %d decrypt: %v", i, err)
		}
		if !bytes.Equal(got, expected[i]) {
			t.Fatalf("datagram %d plaintext mismatch got=%x want=%x", i, got, expected[i])
		}
	}
}

func TestBuildMediaStartDatagramsRejectsInvalidInputs(t *testing.T) {
	good := []byte("0123456789abcdef")
	for name, password := range map[string]string{"empty": "", "too-long": string(bytes.Repeat([]byte{'p'}, 64))} {
		t.Run(name, func(t *testing.T) {
			if _, err := BuildMediaStartDatagrams(password, good, good); err == nil {
				t.Fatal("expected password validation error")
			}
		})
	}
	if _, err := BuildMediaStartDatagrams("pw", good[:15], good); err == nil {
		t.Fatal("expected local key length error")
	}
	if _, err := BuildMediaStartDatagrams("pw", good, good[:15]); err == nil {
		t.Fatal("expected media key length error")
	}
}

func mediaStartAuthPDUForTest(password string, localKey []byte) []byte {
	sum := md5.Sum([]byte(password + "||" + string(localKey)))
	wirePassword := hex.EncodeToString(sum[:])
	p := make([]byte, 104)
	binary.LittleEndian.PutUint32(p[0:4], 0x12345678)
	binary.LittleEndian.PutUint32(p[4:8], 0)
	copy(p[8:39], []byte("admin"))
	copy(p[40:103], []byte(wirePassword))
	return p
}

func TestMediaStartClarity(t *testing.T) {
	key := []byte("0123456789abcdef")
	for _, clarity := range []int{2, 4, 8} {
		packets, err := BuildMediaStartDatagrams("password", key, key, clarity)
		if err != nil {
			t.Fatal(err)
		}
		body, err := verifyAndStripDatagramHMAC(packets[2], key)
		if err != nil {
			t.Fatal(err)
		}
		pdu, err := decryptSegmentCBC(body[24:], key)
		if err != nil {
			t.Fatal(err)
		}
		if binary.LittleEndian.Uint32(pdu[12:16]) != 9 || binary.LittleEndian.Uint32(pdu[24:28]) != uint32(clarity) {
			t.Fatalf("clarity %d not encoded in command 9", clarity)
		}
	}
	if _, err := BuildMediaStartDatagrams("password", key, key, 7); err == nil {
		t.Fatal("invalid clarity accepted")
	}
}
func mediaStartVersionPDUForTest() []byte {
	return []byte{0x78, 0x56, 0x34, 0x12, 0, 0, 0, 0, 0, 0, 0, 0, 0x0a, 0, 0, 0, 4, 0, 0, 0, 0, 0, 1, 0}
}
func mediaStartPDUForTest(i int) []byte {
	pdus := [][]byte{
		{0x78, 0x56, 0x34, 0x12, 4, 0, 1, 0, 0, 0, 0, 0, 9, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 4, 0, 0, 0},
		{0x78, 0x56, 0x34, 0x12, 3, 0, 1, 0, 0, 0, 0, 0, 6, 0, 0, 0, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		{0x78, 0x56, 0x34, 0x12, 5, 0, 1, 0, 0, 0, 0, 0, 6, 0, 4, 0, 8, 0, 0, 0, 0, 0, 0, 0, 4, 0, 0, 0},
	}
	return pdus[i]
}
