// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/pion/rtp"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Check startup retries, authenticated ACK handling and cancellation.
func TestMediaStartTracksAuthenticatedCumulativeAndSelectiveACKs(t *testing.T) {
	key := []byte("0123456789abcdef")
	packets, err := BuildMediaStartDatagrams("synthetic", key, key)
	if err != nil {
		t.Fatal(err)
	}
	s := newMediaStartSender(packets, key)
	ack := func(conv, sn, una uint32) []byte {
		return appendDatagramHMAC(encodeKCPSegment(conv, kcpACK, 0, 512, 0, sn, una, nil), key)
	}
	bad := ack(0, 4, 5)
	bad[len(bad)-1] ^= 1
	s.observe(bad)
	s.observe(ack(1, 4, 5))
	s.observe(appendDatagramHMAC(append(encodeKCPSegment(0, kcpACK, 0, 512, 0, 4, 5, nil), 1), key))
	if len(s.pending()) != len(packets) {
		t.Fatal("invalid ACK changed sender state")
	}
	s.observe(ack(0, 3, 2))
	remaining := s.pending()
	if len(remaining) != 3 || !bytes.Equal(remaining[0], packets[2]) || !bytes.Equal(remaining[1], packets[4]) || !bytes.Equal(remaining[2], packets[5]) {
		t.Fatal("cumulative UNA and selective ACK must leave sequences 2, 4 and 5 pending")
	}
	s.observe(ack(0, 0, 1))
	if len(s.pending()) != 3 {
		t.Fatal("stale ACK restored or removed pending frames")
	}
	s.observe(ack(0, uint32(len(packets)-1), uint32(len(packets))))
	if len(s.pending()) != 0 {
		t.Fatal("final cumulative ACK did not finish startup")
	}
	select {
	case <-s.done:
	default:
		t.Fatal("sender completion not signaled")
	}
}

func TestMediaStartRetransmitsAndStopsAfterACK(t *testing.T) {
	key := []byte("0123456789abcdef")
	packets, _ := BuildMediaStartDatagrams("synthetic", key, key)
	s := newMediaStartSender(packets, key)
	conn := &recordingStartupConn{writes: make(chan []byte, 20)}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.run(ctx, conn, 10*time.Millisecond, 500*time.Millisecond) }()
	for i := 0; i < 2*len(packets); i++ {
		select {
		case wire := <-conn.writes:
			if !bytes.Equal(wire, packets[i%len(packets)]) {
				t.Fatal("retry changed datagram or sequence")
			}
		case <-ctx.Done():
			t.Fatal("startup packets were not retried")
		}
	}
	s.observe(appendDatagramHMAC(encodeKCPSegment(0, kcpACK, 0, 512, 0, uint32(len(packets)-1), uint32(len(packets)), nil), key))
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("sender failed to stop after ACK")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #2
// Objective: Authenticate all individual KCP ACK tags before advancing startup.
func TestMediaStartAcceptsPerSegmentACKsAtomically(t *testing.T) {
	key := []byte("0123456789abcdef")
	packets, err := BuildMediaStartDatagrams("synthetic", key, key)
	if err != nil {
		t.Fatal(err)
	}
	sender := newMediaStartSender(packets, key)
	var datagram []byte
	for sequence := uint32(0); sequence < uint32(len(packets)); sequence++ {
		segment := encodeKCPSegment(0, kcpACK, 0, 512, 0, sequence, 0, nil)
		datagram = append(datagram, appendDatagramHMAC(segment, key)...)
	}
	corrupt := append([]byte(nil), datagram...)
	corrupt[len(corrupt)-1] ^= 1
	sender.observe(corrupt)
	if len(sender.pending()) != len(packets) {
		t.Fatal("invalid final tag partially acknowledged startup")
	}
	sender.observe(datagram)
	select {
	case <-sender.done:
	default:
		t.Fatal("valid independently authenticated ACKs did not complete startup")
	}
}

func TestMediaStartTimesOutWithoutACK(t *testing.T) {
	key := []byte("0123456789abcdef")
	packets, _ := BuildMediaStartDatagrams("synthetic", key, key)
	s := newMediaStartSender(packets, key)
	conn := &recordingStartupConn{writes: make(chan []byte, 100)}
	if err := s.run(context.Background(), conn, 5*time.Millisecond, 20*time.Millisecond); err == nil {
		t.Fatal("missing startup ACK must time out")
	}
}

func TestMediaStartAcceptsPiggybackedCumulativeUNA(t *testing.T) {
	key := []byte("0123456789abcdef")
	for _, command := range []byte{kcpPush, kcpWAsk, kcpWIns} {
		packets, _ := BuildMediaStartDatagrams("synthetic", key, key)
		s := newMediaStartSender(packets, key)
		s.observe(appendDatagramHMAC(encodeKCPSegment(0, command, 0, 512, 0, 0, uint32(len(packets)), nil), key))
		if len(s.pending()) != 0 {
			t.Fatalf("command %x cumulative UNA was ignored", command)
		}
	}
}

func TestMediaStartupOverPionICECancelsIdleReader(t *testing.T) {
	client, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	camera, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	if err := client.SetRemoteSDP(camera.LocalSDP()); err != nil {
		t.Fatal(err)
	}
	if err := camera.SetRemoteSDP(client.LocalSDP()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stopCamera := context.AfterFunc(ctx, func() { _ = camera.Close(); _ = client.Close() })
	defer stopCamera()
	peerCh := make(chan net.Conn, 1)
	errCh := make(chan error, 1)
	go func() {
		conn, err := camera.agent.Dial(ctx, camera.remoteUfrag, camera.remotePwd)
		if err != nil {
			errCh <- err
			return
		}
		peerCh <- conn
	}()
	conn, err := client.Dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var peer net.Conn
	select {
	case peer = <-peerCh:
	case err := <-errCh:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("ICE timeout")
	}
	defer peer.Close()
	key := client.MediaKey()
	receiver := &UDPReceiver{}
	serveCtx, stopServe := context.WithCancel(ctx)
	defer stopServe()
	done := make(chan error, 1)
	go func() {
		done <- receiver.ServeMediaConnWithStartup(serveCtx, conn, key, MediaStartConfig{CameraPassword: "synthetic", LocalKey: []byte("0123456789abcdef")}, func(*rtp.Packet) error { return nil }, nil)
	}()
	buffer := make([]byte, 2048)
	for i := 0; i < 6; i++ {
		n, err := peer.Read(buffer)
		if err != nil {
			t.Fatal(err)
		}
		body, err := verifyAndStripDatagramHMAC(buffer[:n], key)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) != 24+int(binary.LittleEndian.Uint32(body[20:24])) || binary.LittleEndian.Uint32(body[12:16]) != uint32(i) {
			t.Fatal("ICE did not preserve startup datagrams")
		}
	}
	if _, err := peer.Write(appendDatagramHMAC(encodeKCPSegment(0, kcpACK, 0, 512, 0, 5, 6, nil), key)); err != nil {
		t.Fatal(err)
	}
	stopServe()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("idle Pion media reader survived cancellation")
	}
}

type recordingStartupConn struct {
	net.Conn
	writes chan []byte
}

func (c *recordingStartupConn) Write(p []byte) (int, error) {
	c.writes <- append([]byte(nil), p...)
	return len(p), nil
}

func TestKCPReceiverReACKsAlreadyDeliveredPush(t *testing.T) {
	key := []byte("0123456789abcdef")
	r := NewKCPReceiver(MediaControlConversation)
	wire := appendDatagramHMAC(encodeKCPSegment(0, kcpPush, 0, 512, 123, 0, 0, sealSegmentCBCForTest(t, []byte("control"), key, key)), key)
	if _, _, err := r.FeedDatagram(wire, key); err != nil {
		t.Fatal(err)
	}
	msgs, ack, err := r.FeedDatagram(wire, key)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("duplicate must not deliver again: %v", err)
	}
	if len(ack) < 24 || binary.LittleEndian.Uint32(ack[16:20]) != 1 {
		t.Fatal("lost ACK must be regenerated with UNA=1")
	}
}

func TestUDPReceiverAcknowledgesMediaStartConversation(t *testing.T) {
	key := []byte("0123456789abcdef")
	r := &UDPReceiver{}
	wire := appendDatagramHMAC(encodeKCPSegment(0, kcpPush, 0, 512, 0, 0, 0, sealSegmentCBCForTest(t, []byte("control"), key, key)), key)
	var ack []byte
	err := r.processDatagram(wire, key, newKCPReceivers(), func(p []byte) error { ack = append([]byte(nil), p...); return nil }, nil, nil)
	if err != nil || len(ack) == 0 {
		t.Fatalf("conversation 0 was not acknowledged: %v", err)
	}
	if r.Stats().Authenticated != 1 {
		t.Fatal("missing control authentication counter")
	}
}

// Pion ICE does not implement read deadlines. Context cancellation must close
// the transport, even if a net.Conn silently ignores SetReadDeadline.
func TestServeMediaConnCancellationClosesDeadlineIgnoringConnection(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	ctx, cancel := context.WithCancel(context.Background())
	r := &UDPReceiver{}
	done := make(chan error, 1)
	entered := make(chan struct{})
	go func() {
		done <- r.ServeMediaConn(ctx, deadlineIgnoringConn{Conn: left, entered: entered}, []byte("0123456789abcdef"), func(*rtp.Packet) error { return nil }, nil)
	}()
	<-entered
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("context cancellation left media reader blocked")
	}
}

type deadlineIgnoringConn struct {
	net.Conn
	entered chan struct{}
}

func (c deadlineIgnoringConn) Read(p []byte) (int, error) {
	select {
	case c.entered <- struct{}{}:
	default:
	}
	return c.Conn.Read(p)
}
func (deadlineIgnoringConn) SetReadDeadline(time.Time) error { return nil }

func TestMediaStartupReceivesControlAndPublishesVideo(t *testing.T) {
	key := []byte("0123456789abcdef")
	camera, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	client, err := net.DialUDP("udp4", nil, camera.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &UDPReceiver{}
	video := make(chan *rtp.Packet, 1)
	done := make(chan error, 1)
	go func() {
		done <- r.ServeMediaConnWithStartup(ctx, client, key, MediaStartConfig{CameraPassword: "synthetic", LocalKey: key}, func(p *rtp.Packet) error { video <- p; return nil }, nil)
	}()
	buffer := make([]byte, 2048)
	var peer *net.UDPAddr
	_ = camera.SetDeadline(time.Now().Add(2 * time.Second))
	for i := 0; i < 6; i++ {
		n, addr, err := camera.ReadFromUDP(buffer)
		if err != nil {
			t.Fatal(err)
		}
		peer = addr
		// Independent integrity and AES decoding checks the actual transmitted bytes.
		body, tag := buffer[:n-20], buffer[n-20:n]
		mac := hmac.New(sha1.New, key)
		_, _ = mac.Write(body)
		if !hmac.Equal(tag, mac.Sum(nil)) {
			t.Fatal("startup HMAC is invalid")
		}
		if binary.LittleEndian.Uint32(body[:4]) != 0 || binary.LittleEndian.Uint32(body[12:16]) != uint32(i) {
			t.Fatal("incorrect startup ordering")
		}
		if i == 0 {
			block, _ := aes.NewCipher(key)
			plain := append([]byte(nil), body[40:]...)
			cipher.NewCBCDecrypter(block, body[24:40]).CryptBlocks(plain, plain)
			if !bytes.Equal(plain[8:13], []byte("admin")) || plain[len(plain)-1] != 8 {
				t.Fatal("AUTH encoding is invalid")
			}
		}
	}
	ack := appendDatagramHMAC(encodeKCPSegment(0, kcpACK, 0, 512, 0, 5, 6, nil), key)
	if _, err := camera.WriteToUDP(ack, peer); err != nil {
		t.Fatal(err)
	}
	response := appendDatagramHMAC(encodeKCPSegment(0, kcpPush, 0, 512, 0, 0, 6, sealSegmentCBCForTest(t, []byte("control response"), key, key)), key)
	if _, err := camera.WriteToUDP(response, peer); err != nil {
		t.Fatal(err)
	}
	n, _, err := camera.ReadFromUDP(buffer)
	if err != nil || n < 24 || buffer[4] != kcpACK || binary.LittleEndian.Uint32(buffer[16:20]) != 1 {
		t.Fatalf("camera control was not acknowledged: %v", err)
	}
	want := &rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 96, SequenceNumber: 5, Timestamp: 9000}, Payload: []byte{0x65, 0x88}}
	media := appendDatagramHMAC(encodeKCPSegment(1, kcpPush, 0, 512, 0, 0, 0, sealSegmentCBCForTest(t, buildIMMForTest(want), key, key)), key)
	if _, err := camera.WriteToUDP(media, peer); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-video:
		if got.SequenceNumber != want.SequenceNumber {
			t.Fatal("video changed")
		}
	case <-time.After(time.Second):
		t.Fatal("no video after startup")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("startup media receiver did not stop")
	}
}
