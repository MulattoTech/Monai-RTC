package lanmedia

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Verify RTP packets are serialized and sent to the MediaMTX ingest socket.
func TestRTPPublisherSendsPacketToMediaMTXIngest(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := listener.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	publisher, err := NewRTPPublisher(listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	want := &rtp.Packet{Header: rtp.Header{Version: 2, Marker: true, PayloadType: 96, SequenceNumber: 9, Timestamp: 9000, SSRC: 42}, Payload: []byte{0x65, 0x88}}
	if err := publisher.WriteRTP(want); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 1500)
	n, _, err := listener.ReadFromUDP(buffer)
	if err != nil {
		t.Fatalf("read published RTP packet: %v", err)
	}
	var got rtp.Packet
	if err := got.Unmarshal(buffer[:n]); err != nil {
		t.Fatalf("decode published RTP packet: %v", err)
	}
	if got.SequenceNumber != want.SequenceNumber || got.Timestamp != want.Timestamp || got.SSRC != want.SSRC || got.PayloadType != want.PayloadType || string(got.Payload) != string(want.Payload) {
		t.Fatalf("published RTP packet = %+v, want %+v", got, want)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Verify ICE-carried AES/KCP media is acknowledged and published to MediaMTX RTP ingest.
func TestRTPMediaBridgeForwardsICEPeerVideoToMediaMTX(t *testing.T) {
	key := []byte("0123456789abcdef")
	mediamtx, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer mediamtx.Close()
	bridge, err := NewRTPMediaPublisher(mediamtx.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	client, receiver := net.Pipe()
	defer client.Close()
	defer receiver.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- bridge.ServeICEConn(ctx, receiver, key) }()
	ackResult := make(chan []byte, 1)
	ackErr := make(chan error, 1)
	go func() {
		ack := make([]byte, 1500)
		n, err := client.Read(ack)
		if err != nil {
			ackErr <- err
			return
		}
		ackResult <- append([]byte(nil), ack[:n]...)
	}()
	want := &rtp.Packet{Header: rtp.Header{Version: 2, Marker: true, PayloadType: 96, SequenceNumber: 41, Timestamp: 360000, SSRC: 28}, Payload: []byte{0x65, 0x88}}
	segment := encodeKCPSegment(VideoConversation, kcpPush, 0, 512, 100, 0, 0, sealSegmentCBCForTest(t, buildIMMForTest(want), key, []byte("1111111111111111")))
	wire := appendDatagramHMAC(segment, key)
	writeErr := make(chan error, 1)
	go func() {
		_, err := client.Write(wire)
		writeErr <- err
	}()
	if err := mediamtx.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 1500)
	n, _, err := mediamtx.ReadFromUDP(buffer)
	if err != nil {
		select {
		case serveErr := <-serveErr:
			t.Fatalf("read RTP published from ICE media path: %v (receiver: %v)", err, serveErr)
		default:
			t.Fatalf("read RTP published from ICE media path: %v (stats: %+v)", err, bridge.Stats())
		}
	}
	var got rtp.Packet
	if err := got.Unmarshal(buffer[:n]); err != nil {
		t.Fatal(err)
	}
	if got.SequenceNumber != want.SequenceNumber || !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("published ICE media packet = %+v, want %+v", got, want)
	}
	if err := <-writeErr; err != nil {
		t.Fatal(err)
	}
	var ack []byte
	select {
	case ack = <-ackResult:
	case err := <-ackErr:
		t.Fatalf("read KCP ACK over ICE connection: %v", err)
	case <-time.After(time.Second):
		t.Fatal("timed out reading KCP ACK over ICE connection")
	}
	if _, err := verifyAndStripDatagramHMAC(ack, key); err != nil {
		t.Fatalf("ICE KCP ACK did not authenticate: %v", err)
	}
	select {
	case err := <-serveErr:
		t.Fatalf("ICE media receive loop stopped unexpectedly: %v", err)
	default:
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #3
// Objective: Verify authenticated camera UDP media reaches the MediaMTX RTP socket.
func TestRTPMediaBridgeForwardsCameraVideoToMediaMTX(t *testing.T) {
	key := []byte("0123456789abcdef")
	mediamtx, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer mediamtx.Close()
	camera, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	bridge, err := NewRTPMediaBridge("127.0.0.1:0", mediamtx.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- bridge.Serve(ctx, net.ParseIP("127.0.0.1"), key) }()
	want := &rtp.Packet{Header: rtp.Header{Version: 2, Marker: true, PayloadType: 96, SequenceNumber: 31, Timestamp: 270000, SSRC: 19}, Payload: []byte{0x65, 0x88}}
	segment := encodeKCPSegment(VideoConversation, kcpPush, 0, 512, 100, 0, 0, sealSegmentCBCForTest(t, buildIMMForTest(want), key, []byte("1111111111111111")))
	if _, err := camera.WriteToUDP(appendDatagramHMAC(segment, key), bridge.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	if err := mediamtx.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 1500)
	n, _, err := mediamtx.ReadFromUDP(buffer)
	if err != nil {
		t.Fatalf("read RTP from bridge: %v", err)
	}
	var got rtp.Packet
	if err := got.Unmarshal(buffer[:n]); err != nil {
		t.Fatalf("decode forwarded RTP packet: %v", err)
	}
	if got.SequenceNumber != want.SequenceNumber || string(got.Payload) != string(want.Payload) {
		t.Fatalf("MediaMTX packet = %+v, want %+v", got, want)
	}
	if err := camera.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	ack := make([]byte, 1500)
	ackSize, _, err := camera.ReadFromUDP(ack)
	if err != nil {
		t.Fatalf("read camera KCP ACK: %v", err)
	}
	if _, err := verifyAndStripDatagramHMAC(ack[:ackSize], key); err != nil {
		t.Fatalf("camera ACK did not authenticate: %v", err)
	}
	select {
	case err := <-serveErr:
		t.Fatalf("media bridge stopped unexpectedly: %v", err)
	default:
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #5
// Objective: Route authenticated audio RTP to the shared MediaMTX RTP source port.
func TestRTPMediaBridgeForwardsCameraAudioToSharedMediaMTXIngest(t *testing.T) {
	key := []byte("0123456789abcdef")
	sharedIngest, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer sharedIngest.Close()
	camera, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	bridge, err := NewRTPMediaBridge("127.0.0.1:0", sharedIngest.LocalAddr().String(), sharedIngest.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- bridge.Serve(ctx, net.ParseIP("127.0.0.1"), key) }()
	want := &rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 0, SequenceNumber: 61, Timestamp: 16000, SSRC: 20}, Payload: []byte{0xff, 0x7f, 0x00}}
	segment := encodeKCPSegment(AudioConversation, kcpPush, 0, 512, 100, 0, 0, sealSegmentCBCForTest(t, buildIMMForTest(want), key, []byte("4444444444444444")))
	if _, err := camera.WriteToUDP(appendDatagramHMAC(segment, key), bridge.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	if err := sharedIngest.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 1500)
	n, _, err := sharedIngest.ReadFromUDP(buffer)
	if err != nil {
		t.Fatalf("read forwarded audio RTP packet from shared source: %v", err)
	}
	var got rtp.Packet
	if err := got.Unmarshal(buffer[:n]); err != nil {
		t.Fatal(err)
	}
	if got.PayloadType != want.PayloadType || got.SequenceNumber != want.SequenceNumber || !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("shared audio ingest packet = %+v, want %+v", got, want)
	}
	if err := camera.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	ack := make([]byte, 1500)
	ackSize, _, err := camera.ReadFromUDP(ack)
	if err != nil {
		t.Fatalf("read camera audio KCP ACK: %v", err)
	}
	if _, err := verifyAndStripDatagramHMAC(ack[:ackSize], key); err != nil {
		t.Fatalf("camera audio ACK did not authenticate: %v", err)
	}
	select {
	case err := <-serveErr:
		t.Fatalf("audio media bridge stopped unexpectedly: %v", err)
	default:
	}
}
