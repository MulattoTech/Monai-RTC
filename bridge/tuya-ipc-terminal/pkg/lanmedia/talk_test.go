// [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
// Objective: Pin the APK-derived camera speaker framing independently of UI.
package lanmedia

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestNativeSpeakerControlFraming(t *testing.T) {
	for _, operation := range []uint32{0, 1} {
		testNativeSpeakerControl(t, operation)
	}
}

func testNativeSpeakerControl(t *testing.T, operation uint32) {
	t.Helper()
	key := []byte("0123456789abcdef")
	wire, err := buildNativeControl(6, 0x10007, 8, []uint32{0, operation}, key)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := verifyAndStripDatagramHMAC(wire, key)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(packet[:4]) != 0 || binary.LittleEndian.Uint32(packet[12:16]) != 6 {
		t.Fatal("wrong conversation/sequence")
	}
	plain, err := decryptSegmentCBC(packet[24:], key)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{0x12345678, 0x10007, 0, 8, 8, 0, operation} {
		if binary.LittleEndian.Uint32(plain[i*4:]) != want {
			t.Fatalf("field %d", i)
		}
	}
}

func TestTalkPacketIsProprietaryPCMNotRTP(t *testing.T) {
	pcm := []byte{1, 2, 3, 4}
	p := buildTalkPCM(7, [4]uint32{129, 3, 1, 0}, 1234, pcm)
	for i, want := range []uint32{0x12345678, 7, 129, 3, 1, 0, 1234, 4} {
		if binary.LittleEndian.Uint32(p[i*4:]) != want {
			t.Fatalf("field %d", i)
		}
	}
	if !bytes.Equal(p[32:], pcm) {
		t.Fatal("PCM changed")
	}
}
