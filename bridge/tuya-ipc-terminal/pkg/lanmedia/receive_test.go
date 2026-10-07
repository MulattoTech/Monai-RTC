package lanmedia

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net"
	"testing"
	"time"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Verify authenticated media datagrams reject tampered traffic.
func TestVerifyDatagramHMAC(t *testing.T) {
	key := []byte("0123456789abcdef")
	body := bytes.Repeat([]byte{0x5a}, 24)
	wire := appendDatagramHMAC(body, key)
	got, err := verifyAndStripDatagramHMAC(wire, key)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("verified body = %q, err = %v", got, err)
	}
	wire[len(wire)-1] ^= 0x80
	if _, err := verifyAndStripDatagramHMAC(wire, key); err == nil {
		t.Fatal("expected modified datagram to fail HMAC validation")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Extract the 16-byte media key carried by the Tuya SDP aes-key attribute.
func TestExtractSDPAESKey(t *testing.T) {
	want := []byte("0123456789abcdef")
	cases := map[string]string{
		"hex":    hex.EncodeToString(want),
		"base64": base64.StdEncoding.EncodeToString(want),
		"raw":    string(want),
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ExtractSDPAESKey("v=0\r\na=aes-key:" + value + "\r\n")
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("extracted media key = %x, err = %v", got, err)
			}
		})
	}
	if _, err := ExtractSDPAESKey("v=0\na=aes-key:short\n"); err == nil {
		t.Fatal("expected an invalid media key to be rejected")
	}
	if _, err := ExtractSDPAESKey("a=aes-key:" + cases["hex"] + "\na=aes-key:" + cases["hex"] + "\n"); err == nil {
		t.Fatal("expected duplicate media-key attributes to be rejected")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Verify inline-IV AES-CBC decryption and PKCS#7 validation.
func TestDecryptSegmentCBC(t *testing.T) {
	key := []byte("0123456789abcdef")
	iv := []byte("IVIVIVIVIVIVIVIV")
	want := []byte("annex-b access unit")
	sealed := sealSegmentCBCForTest(t, want, key, iv)
	got, err := decryptSegmentCBC(sealed, key)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("decrypted segment = %q, err = %v", got, err)
	}
	sealed[len(sealed)-1] ^= 0x01
	if _, err := decryptSegmentCBC(sealed, key); err == nil {
		t.Fatal("expected invalid PKCS#7 padding to be rejected")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Verify KCP receive ordering, fragment reassembly, and ACK generation.
func TestKCPReceiverReassemblesAndAcknowledges(t *testing.T) {
	key := []byte("0123456789abcdef")
	receiver := NewKCPReceiver(VideoConversation)
	first := []byte("first-")
	second := []byte("frame")
	body := append(encodeKCPSegment(VideoConversation, kcpPush, 0, 512, 10, 1, 0, sealSegmentCBCForTest(t, second, key, []byte("2222222222222222"))),
		encodeKCPSegment(VideoConversation, kcpPush, 1, 512, 9, 0, 0, sealSegmentCBCForTest(t, first, key, []byte("1111111111111111")))...)
	wire := appendDatagramHMAC(body, key)
	messages, acks, err := receiver.FeedDatagram(wire, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || !bytes.Equal(messages[0], append(first, second...)) {
		t.Fatalf("reassembled messages = %q", messages)
	}
	if len(acks) == 0 {
		t.Fatal("expected KCP ACK datagram to advance the camera send window")
	}
	if _, err := verifyAndStripDatagramHMAC(acks, key); err != nil {
		t.Fatalf("ACK datagram failed integrity check: %v", err)
	}
}

// The target capture concatenates independently tagged KCP segments in one UDP
// datagram. The test uses generated plaintext and keys, never private footage.
func TestKCPReceiverAcceptsIndividuallyTaggedSegments(t *testing.T) {
	key := []byte("0123456789abcdef")
	first := encodeKCPSegment(VideoConversation, kcpPush, 1, 512, 9, 0, 0, sealSegmentCBCForTest(t, []byte("first-"), key, []byte("1111111111111111")))
	second := encodeKCPSegment(VideoConversation, kcpPush, 0, 512, 10, 1, 0, sealSegmentCBCForTest(t, []byte("frame"), key, []byte("2222222222222222")))
	wire := append(appendDatagramHMAC(first, key), appendDatagramHMAC(second, key)...)
	receiver := NewKCPReceiver(VideoConversation)
	messages, acks, err := receiver.FeedDatagram(wire, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || string(messages[0]) != "first-frame" {
		t.Fatal("individually tagged segments were not reassembled")
	}
	if len(acks) != 88 {
		t.Fatalf("ACK length=%d; want two separately authenticated 44-byte ACKs", len(acks))
	}
	for i := 0; i < 2; i++ {
		body, err := verifyAndStripDatagramHMAC(acks[i*44:(i+1)*44], key)
		if err != nil || body[4] != kcpACK || binary.LittleEndian.Uint32(body[12:16]) != uint32(i) {
			t.Fatal("invalid per-segment ACK")
		}
	}
	wire[len(wire)-1] ^= 1
	receiver = NewKCPReceiver(VideoConversation)
	if _, _, err := receiver.FeedDatagram(wire, key); err == nil {
		t.Fatal("tampered second segment accepted")
	}
	if receiver.nextSequence != 0 {
		t.Fatal("partially authenticated datagram advanced receive state")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Reject authenticated KCP datagrams with truncated trailing segments.
func TestKCPReceiverRejectsTrailingMalformedBytes(t *testing.T) {
	key := []byte("0123456789abcdef")
	body := encodeKCPSegment(VideoConversation, kcpACK, 0, 512, 10, 0, 0, nil)
	body = append(body, 0xaa, 0xbb, 0xcc)
	if _, _, err := NewKCPReceiver(VideoConversation).FeedDatagram(appendDatagramHMAC(body, key), key); err == nil {
		t.Fatal("expected malformed trailing KCP bytes to be rejected")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Convert a Tuya IMM wrapped media message into an RTP packet.
func TestParseIMMToRTP(t *testing.T) {
	want := &rtp.Packet{Header: rtp.Header{Version: 2, Marker: true, PayloadType: 96, SequenceNumber: 17, Timestamp: 90000, SSRC: 42}, Payload: []byte{0x65, 0xaa}}
	message := buildIMMForTest(want)
	got, err := ParseIMMToRTP(message)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != want.Version || got.Marker != want.Marker || got.PayloadType != want.PayloadType || got.SequenceNumber != want.SequenceNumber || got.Timestamp != want.Timestamp || got.SSRC != want.SSRC || !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("parsed RTP packet = %+v, want %+v", got, want)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Reject accidental RTP-like headers at undocumented IMM offsets.
func TestParseIMMRejectsUnknownHeaderOffset(t *testing.T) {
	message := make([]byte, 60)
	message[40] = 16
	message[44] = 0x80
	message[45] = 0xe0
	if _, err := ParseIMMToRTP(message); err == nil {
		t.Fatal("expected RTP-like bytes at an unknown IMM offset to be rejected")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Verify UDP media receive, KCP ACK, and RTP callback delivery end to end.
func TestUDPReceiverDeliversAuthenticatedVideoAndAcknowledges(t *testing.T) {
	key := []byte("0123456789abcdef")
	receiver, err := ListenUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	camera, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	video := make(chan *rtp.Packet, 1)
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- receiver.Serve(ctx, net.ParseIP("127.0.0.1"), key, func(packet *rtp.Packet) error {
			video <- packet
			return nil
		})
	}()
	want := &rtp.Packet{Header: rtp.Header{Version: 2, Marker: true, PayloadType: 96, SequenceNumber: 23, Timestamp: 180000, SSRC: 7}, Payload: []byte{0x65, 0x88}}
	segment := encodeKCPSegment(VideoConversation, kcpPush, 0, 512, 100, 0, 0, sealSegmentCBCForTest(t, buildIMMForTest(want), key, []byte("1111111111111111")))
	if _, err := camera.WriteToUDP(appendDatagramHMAC(segment, key), receiver.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	if err := camera.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	ack := make([]byte, 2048)
	n, _, err := camera.ReadFromUDP(ack)
	if err != nil {
		t.Fatalf("read KCP ACK: %v", err)
	}
	if _, err := verifyAndStripDatagramHMAC(ack[:n], key); err != nil {
		t.Fatalf("received ACK did not authenticate: %v", err)
	}
	select {
	case got := <-video:
		if got.SequenceNumber != want.SequenceNumber || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("received video packet = %+v, want %+v", got, want)
		}
	case err := <-serveErr:
		t.Fatalf("UDP receive loop stopped before video delivery: %v", err)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for UDP video callback")
	}
	if stats := receiver.Stats(); stats.Datagrams != 1 || stats.Authenticated != 1 || stats.KCPMessages != 1 || stats.VideoRTPPacket != 1 || stats.H264IDRCount != 1 || stats.LastVideoPacketAt.IsZero() {
		t.Fatalf("unexpected receive counters: %+v", stats)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #5
// Objective: Forward authenticated Tuya audio KCP packets as RTP without decoding or resampling them.
func TestUDPReceiverForwardsAuthenticatedAudioRTP(t *testing.T) {
	key := []byte("0123456789abcdef")
	receiver, err := ListenUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	camera, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	media := make(chan *rtp.Packet, 1)
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- receiver.ServeMedia(ctx, net.ParseIP("127.0.0.1"), key, nil, func(packet *rtp.Packet) error {
			media <- packet
			return nil
		})
	}()
	want := &rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 0, SequenceNumber: 31, Timestamp: 8000, SSRC: 9}, Payload: []byte{0xff, 0x7f, 0x00}}
	segment := encodeKCPSegment(AudioConversation, kcpPush, 0, 512, 100, 0, 0, sealSegmentCBCForTest(t, buildIMMForTest(want), key, []byte("3333333333333333")))
	if _, err := camera.WriteToUDP(appendDatagramHMAC(segment, key), receiver.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	ack := make([]byte, 2048)
	if err := camera.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	n, _, err := camera.ReadFromUDP(ack)
	if err != nil {
		t.Fatalf("read KCP ACK: %v", err)
	}
	if _, err := verifyAndStripDatagramHMAC(ack[:n], key); err != nil {
		t.Fatalf("received ACK did not authenticate: %v", err)
	}
	select {
	case got := <-media:
		if got.PayloadType != want.PayloadType || got.SequenceNumber != want.SequenceNumber || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("received audio RTP packet = %+v, want %+v", got, want)
		}
	case err := <-serveErr:
		t.Fatalf("UDP receive loop stopped before audio delivery: %v", err)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for audio RTP callback")
	}
	if stats := receiver.Stats(); stats.AudioRTPPacket != 1 || stats.LastAudioPacketAt.IsZero() {
		t.Fatalf("unexpected audio counters: %+v", stats)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Verify closing the UDP receiver promptly stops its receive loop.
func TestUDPReceiverCloseStopsServe(t *testing.T) {
	receiver, err := ListenUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- receiver.Serve(context.Background(), nil, []byte("0123456789abcdef"), func(*rtp.Packet) error { return nil })
	}()
	if err := receiver.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-serveErr:
		if err == nil {
			t.Fatal("closed UDP socket returned no error from Serve")
		}
	case <-time.After(time.Second):
		t.Fatal("closing UDP socket did not stop Serve")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Generate deterministic ciphertext for protocol-focused tests.
func sealSegmentCBCForTest(t *testing.T, plaintext, key, iv []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	padLen := aes.BlockSize - len(plaintext)%aes.BlockSize
	input := append([]byte(nil), plaintext...)
	input = append(input, bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	ciphertext := make([]byte, len(input))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, input)
	return append(append([]byte(nil), iv...), ciphertext...)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Build deterministic KCP datagrams for receive-path tests.
func encodeKCPSegment(conv uint32, cmd, frg byte, wnd uint16, ts, sn, una uint32, payload []byte) []byte {
	segment := make([]byte, 24+len(payload))
	binary.LittleEndian.PutUint32(segment[0:4], conv)
	segment[4], segment[5] = cmd, frg
	binary.LittleEndian.PutUint16(segment[6:8], wnd)
	binary.LittleEndian.PutUint32(segment[8:12], ts)
	binary.LittleEndian.PutUint32(segment[12:16], sn)
	binary.LittleEndian.PutUint32(segment[16:20], una)
	binary.LittleEndian.PutUint32(segment[20:24], uint32(len(payload)))
	copy(segment[24:], payload)
	return segment
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Wrap a fixed RTP payload in the Tuya IMM media prefix.
func buildIMMForTest(packet *rtp.Packet) []byte {
	message := make([]byte, 40+len(packet.Payload))
	message[0] = 0x03
	binary.LittleEndian.PutUint32(message[24:28], uint32(12+len(packet.Payload)))
	message[28] = 0x80
	message[29] = byte(packet.PayloadType) | 0x80
	binary.BigEndian.PutUint16(message[30:32], packet.SequenceNumber)
	binary.BigEndian.PutUint32(message[32:36], packet.Timestamp)
	binary.BigEndian.PutUint32(message[36:40], packet.SSRC)
	copy(message[40:], packet.Payload)
	return message
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Create an authenticated media datagram for unit tests.
func appendDatagramHMAC(body, key []byte) []byte {
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(body)
	return append(append([]byte(nil), body...), mac.Sum(nil)...)
}
