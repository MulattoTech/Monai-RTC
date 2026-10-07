// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

// [AI-CONTRIBUTION]
// Agent / Persona: Antigravity
// Model: Gemini 3.8 Flash
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Unit and integration tests for Tuya LAN Protocol 32 client

package tuya

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Require the native LAN 302 JSON payload without an embedded version prefix.
func TestV35CommandPayloadHeader(t *testing.T) {
	versionHeader := append([]byte("3.5"), make([]byte, 12)...)
	plain := []byte(`{"header":{"type":"offer"}}`)
	tests := []struct {
		name    string
		command uint32
		want    []byte
	}{
		{name: "IPC_LAN_302 contains bare JSON", command: lanCmdIPC302, want: plain},
		{name: "control includes version header", command: lanCmdControlNew, want: append(append([]byte(nil), versionHeader...), plain...)},
		{name: "DP_QUERY_NEW has no version header", command: lanCmdDPQueryNew, want: plain},
		{name: "heartbeat has no version header", command: lanCmdHeartbeat, want: plain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := v35CommandPayload(tt.command, plain); !bytes.Equal(got, tt.want) {
				t.Fatalf("payload = %x, want %x", got, tt.want)
			}
		})
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Inspect the actual command-32 ciphertext independently of the normalizing frame reader.
func TestLan302WirePlaintextIsBareJSON(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	session := &Lan302Session{conn: client, sessionKey: key}
	want := []byte(`{"header":{"type":"offer"},"msg":{"sdp":"test"}}`)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = camera.SetReadDeadline(time.Now().Add(time.Second))
	written := make(chan error, 1)
	go func() { written <- session.writeCommand(ctx, lanCmdIPC302, want) }()
	header := make([]byte, lan35HeaderLen)
	if _, err := io.ReadFull(camera, header); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, int(binary.BigEndian.Uint32(header[14:18]))+4)
	if _, err := io.ReadFull(camera, body); err != nil {
		t.Fatal(err)
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := gcm.Open(nil, body[:lan35NonceLen], body[lan35NonceLen:len(body)-4], header[4:lan35HeaderLen])
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(header[10:14]) != lanCmdIPC302 || !bytes.Equal(plaintext, want) {
		t.Fatal("command-32 wire plaintext must be the unchanged JSON object")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Distinguish the live camera's explicit end-of-candidates marker from a missing field.
func TestLan302EndOfCandidates(t *testing.T) {
	event, err := DecodeLan302Event(json.RawMessage(`{"header":{"type":"candidate"},"msg":{"candidate":""}}`))
	if err != nil || event.Type != "candidate" || event.Candidate != "" {
		t.Fatalf("end-of-candidates marker rejected: %v", err)
	}
	for _, raw := range []string{
		`{"header":{"type":"candidate"},"msg":{}}`,
		`{"header":{"type":"candidate"},"msg":{"candidate":null}}`,
	} {
		if _, err := DecodeLan302Event(json.RawMessage(raw)); err == nil {
			t.Fatal("candidate field must be present and a string")
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Specify the Tuya 3.5 authenticated LAN session handshake.
func TestV35FrameRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef")
	want := lanFrame{Sequence: 7, Command: 10, Payload: []byte(`{"uid":"test"}`)}
	encoded, err := encodeV35Frame(want, key, bytes.Repeat([]byte{0x42}, 12))
	if err != nil {
		t.Fatal(err)
	}
	got, err := readV35Frame(bytes.NewReader(encoded), key)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sequence != want.Sequence || got.Command != want.Command || !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("decoded frame = %+v, want command %d sequence %d and matching payload", got, want.Command, want.Sequence)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Ensure 3.5 frames fail closed when ciphertext authentication is invalid.
func TestV35FrameRejectsTampering(t *testing.T) {
	key := []byte("0123456789abcdef")
	encoded, err := encodeV35Frame(lanFrame{Sequence: 1, Command: 32, Payload: []byte("payload")}, key, bytes.Repeat([]byte{0x42}, 12))
	if err != nil {
		t.Fatal(err)
	}
	encoded[lan35HeaderLen+lan35NonceLen] ^= 0x01
	if _, err := readV35Frame(bytes.NewReader(encoded), key); err == nil {
		t.Fatal("expected modified ciphertext to fail authentication")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Verify nonce authentication, finish message, and session-key derivation.
func TestNegotiateV35Session(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	localKey := []byte("0123456789abcdef")
	remoteNonce := []byte("fedcba9876543210")
	clientNonce := bytes.Repeat([]byte{0x27}, 16)
	wantSession := testExpectedV35Session(localKey, clientNonce, remoteNonce)
	if got := fmt.Sprintf("%x", wantSession); got != "3c7540cbb9af08d284f36ff66c9fce57" {
		t.Fatalf("AES-GCM ciphertext session-key vector = %s", got)
	}
	serverErr := make(chan error, 1)
	go func() {
		start, err := readV35Frame(camera, localKey)
		if err != nil {
			serverErr <- err
			return
		}
		if start.Command != 3 || len(start.Payload) != 16 {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		mac := hmac.New(sha256.New, localKey)
		_, _ = mac.Write(start.Payload)
		response := append([]byte{0, 0, 0, 0}, remoteNonce...)
		response = append(response, mac.Sum(nil)...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 56729, Command: 4, Payload: response}, localKey); err != nil {
			serverErr <- err
			return
		}
		finish, err := readV35Frame(camera, localKey)
		if err != nil {
			serverErr <- err
			return
		}
		mac = hmac.New(sha256.New, localKey)
		_, _ = mac.Write(remoteNonce)
		if finish.Command != 5 || finish.Sequence != 2 || !hmac.Equal(finish.Payload, mac.Sum(nil)) {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		serverErr <- nil
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := negotiateV35Session(ctx, client, localKey, bytes.NewReader(clientNonce))
	if err != nil {
		t.Fatal(err)
	}
	if !hmac.Equal(got, wantSession) {
		t.Fatal("derived session key does not match expected GCM derivation")
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Reject a response with an invalid client-nonce HMAC.
func TestNegotiateV35SessionRejectsInvalidHMAC(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	localKey := []byte("0123456789abcdef")
	go func() {
		start, err := readV35Frame(camera, localKey)
		if err != nil {
			return
		}
		payload := append([]byte{0, 0, 0, 0}, bytes.Repeat([]byte{0x99}, 16)...)
		payload = append(payload, bytes.Repeat([]byte{0x00}, 32)...)
		_ = writeV35Frame(camera, lanFrame{Sequence: start.Sequence, Command: 4, Payload: payload}, localKey)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := negotiateV35Session(ctx, client, localKey, bytes.NewReader(bytes.Repeat([]byte{0x11}, 16))); err == nil {
		t.Fatal("expected invalid response HMAC to fail")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Preserve a camera answer carried inline in the initial Type 32 response.
func TestLan302OfferAcceptsAnswerInlineWithTransportAck(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	localKey := []byte("0123456789abcdef")
	clientNonce := bytes.Repeat([]byte{0x37}, 16)
	remoteNonce := []byte("fedcba9876543210")
	offerConfig := Lan302OfferConfig{
		AccountUID: "account", DeviceID: "device", SessionID: "session", TraceID: "trace",
		P2PSkill: 3, SDP: "v=0\r\n", Token: json.RawMessage(`[]`),
	}
	offer, err := BuildLan302Offer(offerConfig)
	if err != nil {
		t.Fatal(err)
	}
	serverErr := make(chan error, 1)
	go func() {
		start, err := readV35Frame(camera, localKey)
		if err != nil || start.Command != 3 {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		mac := hmac.New(sha256.New, localKey)
		_, _ = mac.Write(start.Payload)
		response := append([]byte{0, 0, 0, 0}, remoteNonce...)
		response = append(response, mac.Sum(nil)...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 1, Command: 4, Payload: response}, localKey); err != nil {
			serverErr <- err
			return
		}
		if finish, err := readV35Frame(camera, localKey); err != nil || finish.Command != 5 {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		sessionKey := testExpectedV35Session(localKey, clientNonce, remoteNonce)
		if prime, err := readV35Frame(camera, sessionKey); err != nil || prime.Command != lanCmdDPQuery {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		primeReply := append(v35VersionHeader(), 0, 0, 0, 0)
		primeReply = append(primeReply, []byte(`{"dps":{}}`)...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 3, Command: lanCmdDPQuery, Payload: primeReply}, sessionKey); err != nil {
			serverErr <- err
			return
		}
		request, err := readV35Frame(camera, sessionKey)
		if err != nil || request.Command != lanCmdIPC302 || !bytes.Equal(request.Payload, offer) {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		inlineAnswer := []byte(`{"header":{"type":"answer"},"msg":{"sdp":"v=0\r\n"}}`)
		ackPayload := append(v35VersionHeader(), 0, 0, 0, 0)
		ackPayload = append(ackPayload, inlineAnswer...)
		serverErr <- writeV35Frame(camera, lanFrame{Sequence: 4, Command: lanCmdIPC302, Payload: ackPayload}, sessionKey)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	sessionKey, err := negotiateV35Session(ctx, client, localKey, bytes.NewReader(clientNonce))
	if err != nil {
		t.Fatal(err)
	}
	session := &Lan302Session{conn: client, sessionKey: sessionKey, sequence: 3}
	answer, err := session.OfferAndAwaitAnswer(ctx, offerConfig)
	if err != nil || !bytes.Contains(answer, []byte(`"type":"answer"`)) {
		t.Fatalf("inline IPC_LAN_302 answer = %q, err = %v", answer, err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Verify the authenticated session is followed directly by IPC_LAN_302.
func TestLan302SessionAndOfferSequence(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	localKey := []byte("0123456789abcdef")
	clientNonce := bytes.Repeat([]byte{0x27}, 16)
	remoteNonce := []byte("fedcba9876543210")
	offerConfig := Lan302OfferConfig{
		AccountUID: "account", DeviceID: "device", SessionID: "session", TraceID: "trace",
		P2PSkill: 1635, SDP: "v=0\r\n", Token: json.RawMessage(`[]`),
	}
	offer, err := BuildLan302Offer(offerConfig)
	if err != nil {
		t.Fatal(err)
	}
	serverErr := make(chan error, 1)
	go func() {
		start, err := readV35Frame(camera, localKey)
		if err != nil || start.Command != 3 || start.Sequence != 1 {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		mac := hmac.New(sha256.New, localKey)
		_, _ = mac.Write(start.Payload)
		response := append([]byte{0, 0, 0, 0}, remoteNonce...)
		response = append(response, mac.Sum(nil)...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 1, Command: 4, Payload: response}, localKey); err != nil {
			serverErr <- err
			return
		}
		finish, err := readV35Frame(camera, localKey)
		if err != nil || finish.Command != 5 || finish.Sequence != 2 {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		sessionKey := testExpectedV35Session(localKey, clientNonce, remoteNonce)
		prime, err := readV35Frame(camera, sessionKey)
		if err != nil || prime.Command != lanCmdDPQuery || prime.Sequence != 3 || !bytes.Equal(prime.Payload, []byte(`{"data":{"dps":{}}}`)) {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		primeReply := append(v35VersionHeader(), 0, 0, 0, 0)
		primeReply = append(primeReply, []byte(`{"dps":{}}`)...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 3, Command: lanCmdDPQuery, Payload: primeReply}, sessionKey); err != nil {
			serverErr <- err
			return
		}
		request, err := readV35Frame(camera, sessionKey)
		if err != nil || request.Command != 32 || request.Sequence != 4 || !bytes.Equal(request.Payload, offer) {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		if err := writeV35Frame(camera, lanFrame{Sequence: 4, Command: 32, Payload: append(v35VersionHeader(), 0, 0, 0, 0)}, sessionKey); err != nil {
			serverErr <- err
			return
		}
		answerMessage := []byte(`{"header":{"type":"answer"},"msg":{"sdp":"v=0\r\n"}}`)
		answerPayload := append(v35VersionHeader(), 0, 0, 0, 0)
		answerPayload = append(answerPayload, answerMessage...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 5, Command: 32, Payload: answerPayload}, sessionKey); err != nil {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	sessionKey, err := negotiateV35Session(ctx, client, localKey, bytes.NewReader(clientNonce))
	if err != nil {
		t.Fatal(err)
	}
	session := &Lan302Session{conn: client, sessionKey: sessionKey, sequence: 3}
	answer, err := session.OfferAndAwaitAnswer(ctx, offerConfig)
	if err != nil || !bytes.Contains(answer, []byte(`"answer"`)) {
		t.Fatalf("IPC_LAN_302 answer = %q, err = %v", answer, err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Preserve a camera answer carried inline in the initial Type 32 response.

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Accept authenticated LAN command acknowledgements with the device's independent response sequence.
func TestLan302AcceptsIndependentResponseSequence(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	serverErr := make(chan error, 1)
	go func() {
		request, err := readV35Frame(camera, key)
		if err != nil {
			serverErr <- err
			return
		}
		serverErr <- writeV35Frame(camera, lanFrame{Sequence: request.Sequence + 1, Command: lanCmdIPC302, Payload: []byte{0, 0, 0, 0}}, key)
	}()
	session := &Lan302Session{conn: client, sessionKey: key, sequence: 4}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := session.SendIPC302(ctx, []byte(`{}`)); err != nil {
		t.Fatalf("independent device response sequence was rejected: %v", err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #4
// Objective: Bound a LAN request when its caller has no context deadline.
func TestLan302CommandExchangeTimesOutWithoutResponse(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	serverRead := make(chan error, 1)
	go func() {
		_, err := readV35Frame(camera, key)
		serverRead <- err
	}()
	session := &Lan302Session{conn: client, sessionKey: key, sequence: 3, requestTimeout: 20 * time.Millisecond}
	if _, err := session.SendIPC302(context.Background(), []byte(`{"offer":true}`)); err == nil {
		t.Fatal("expected IPC_LAN_302 exchange to time out without a camera response")
	}
	if err := <-serverRead; err != nil {
		t.Fatalf("camera did not receive the Type32 request before timeout: %v", err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Send an authenticated Tuya heartbeat without taking ownership of the read loop.
func TestLan302SendHeartbeatFrame(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	session := &Lan302Session{conn: client, sessionKey: key, sequence: 7}
	serverErr := make(chan error, 1)
	go func() {
		frame, err := readV35Frame(camera, key)
		if err != nil {
			serverErr <- err
			return
		}
		if frame.Command != 9 || frame.Sequence != 7 || string(frame.Payload) != `{"gwId":"device","devId":"device"}` {
			serverErr <- fmt.Errorf("unexpected heartbeat frame: command=%d sequence=%d payload=%s", frame.Command, frame.Sequence, frame.Payload)
			return
		}
		serverErr <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := session.SendHeartbeat(ctx, "device"); err != nil {
		t.Fatal(err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Ignore authenticated heartbeat responses while retaining command-32 events.
func TestLan302ReadSkipsHeartbeatResponse(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	session := &Lan302Session{conn: client, sessionKey: key}
	serverErr := make(chan error, 1)
	go func() {
		if err := writeV35Frame(camera, lanFrame{Sequence: 800, Command: 9, Payload: []byte{0, 0, 0, 0}}, key); err != nil {
			serverErr <- err
			return
		}
		serverErr <- writeV35Frame(camera, lanFrame{Sequence: 801, Command: lanCmdIPC302, Payload: []byte{0, 0, 0, 0, '{', '}'}}, key)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := session.ReadIPC302(ctx)
	if err != nil || string(got) != `{}` {
		t.Fatalf("IPC_LAN_302 message = %q, err = %v", got, err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Keep the negotiated key valid until an in-flight signaling read finishes during shutdown.
func TestLan302CloseWaitsForInFlightAuthenticatedReadBeforeClearingKey(t *testing.T) {
	key := []byte("0123456789abcdef")
	answer := []byte(`{"header":{"type":"answer"},"msg":{"sdp":"v=0\r\n"}}`)
	payload := append(v35VersionHeader(), 0, 0, 0, 0)
	payload = append(payload, answer...)
	packet, err := encodeV35Frame(lanFrame{Sequence: 9, Command: lanCmdIPC302, Payload: payload}, key, bytes.Repeat([]byte{0x33}, lan35NonceLen))
	if err != nil {
		t.Fatal(err)
	}
	conn := newCloseGatedConn(packet)
	session := &Lan302Session{conn: conn, sessionKey: append([]byte(nil), key...)}
	readDone := make(chan error, 1)
	go func() {
		message, err := session.ReadIPC302(context.Background())
		if err == nil && !bytes.Equal(message, answer) {
			err = fmt.Errorf("answer = %q, want %q", message, answer)
		}
		readDone <- err
	}()
	<-conn.readStarted

	closeDone := make(chan error, 1)
	go func() { closeDone <- session.Close() }()
	if err := <-readDone; err != nil {
		t.Fatalf("authenticated read failed while session was closing: %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("close session: %v", err)
	}
	if session.sessionKey != nil {
		t.Fatal("session key was retained after close")
	}
}

type closeGatedConn struct {
	reader      *bytes.Reader
	closed      chan struct{}
	readStarted chan struct{}
	startOnce   sync.Once
	closeOnce   sync.Once
}

func newCloseGatedConn(packet []byte) *closeGatedConn {
	return &closeGatedConn{
		reader: bytes.NewReader(packet), closed: make(chan struct{}),
		readStarted: make(chan struct{}),
	}
}

func (c *closeGatedConn) Read(p []byte) (int, error) {
	c.startOnce.Do(func() { close(c.readStarted) })
	<-c.closed
	return c.reader.Read(p)
}

func (c *closeGatedConn) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (c *closeGatedConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}
func (c *closeGatedConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *closeGatedConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *closeGatedConn) SetDeadline(time.Time) error      { return nil }
func (c *closeGatedConn) SetReadDeadline(time.Time) error  { return nil }
func (c *closeGatedConn) SetWriteDeadline(time.Time) error { return nil }

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Preserve trickle candidates received before the command 32 answer.
func TestLan302OfferPreservesCandidatesBeforeAnswer(t *testing.T) {
	client, camera := net.Pipe()
	defer client.Close()
	defer camera.Close()
	key := []byte("0123456789abcdef")
	serverErr := make(chan error, 1)
	go func() {
		prime, err := readV35Frame(camera, key)
		if err != nil {
			serverErr <- err
			return
		}
		if prime.Command != lanCmdDPQuery || prime.Sequence != 4 || !bytes.Equal(prime.Payload, []byte(`{"data":{"dps":{}}}`)) {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		primeReply := append(v35VersionHeader(), 0, 0, 0, 0)
		primeReply = append(primeReply, []byte(`{"dps":{}}`)...)
		if err := writeV35Frame(camera, lanFrame{Sequence: 8, Command: lanCmdDPQuery, Payload: primeReply}, key); err != nil {
			serverErr <- err
			return
		}
		request, err := readV35Frame(camera, key)
		if err != nil || request.Command != lanCmdIPC302 || request.Sequence != 5 {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		if err := writeV35Frame(camera, lanFrame{Sequence: request.Sequence, Command: lanCmdIPC302, Payload: []byte{0, 0, 0, 0}}, key); err != nil {
			serverErr <- err
			return
		}
		candidate := []byte(`{"header":{"type":"candidate"},"msg":{"candidate":"candidate:1"}}`)
		if err := writeV35Frame(camera, lanFrame{Sequence: 5, Command: lanCmdIPC302, Payload: append([]byte{0, 0, 0, 0}, candidate...)}, key); err != nil {
			serverErr <- err
			return
		}
		answer := []byte(`{"header":{"type":"answer"},"msg":{"sdp":"v=0"}}`)
		serverErr <- writeV35Frame(camera, lanFrame{Sequence: 6, Command: lanCmdIPC302, Payload: append([]byte{0, 0, 0, 0}, answer...)}, key)
	}()
	session := &Lan302Session{conn: client, sessionKey: key, sequence: 4}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	answer, err := session.OfferAndAwaitAnswer(ctx, Lan302OfferConfig{AccountUID: "account", DeviceID: "device", P2PSkill: 1, SDP: "v=0"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(answer, []byte(`"answer"`)) {
		t.Fatalf("answer = %s", answer)
	}
	candidates := session.DrainPendingCandidates()
	if len(candidates) != 1 || !bytes.Contains(candidates[0], []byte("candidate:1")) {
		t.Fatalf("pending candidates = %q", candidates)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Verify LAN offer fields stay distinct from the cloud MQTT envelope.
func TestBuildLan302Offer(t *testing.T) {
	encoded, err := BuildLan302Offer(Lan302OfferConfig{
		AccountUID: "account", DeviceID: "device", SessionID: "session", TraceID: "trace",
		P2PSkill: 1635, SDP: "v=0\r\n", Token: json.RawMessage(`[{"urls":"stun:127.0.0.1:3478"}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Header map[string]any `json:"header"`
		Msg    map[string]any `json:"msg"`
	}
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Header["path"] != "lan" || envelope.Header["type"] != "offer" || envelope.Header["from"] != "account" || envelope.Header["to"] != "device" {
		t.Fatalf("unexpected LAN offer header: %+v", envelope.Header)
	}
	if envelope.Header["moto_id"] != "" || envelope.Header["sub_dev_id"] != "" || envelope.Msg["sdp"] != "v=0\r\n" || envelope.Msg["preconnect"] != true {
		t.Fatalf("unexpected LAN offer message: %+v", envelope.Msg)
	}
	if token, ok := envelope.Msg["token"].([]any); !ok || len(token) != 1 || token[0].(map[string]any)["urls"] != "stun:127.0.0.1:3478" {
		t.Fatalf("expected LAN ICE servers under captured token field, got %#v", envelope.Msg["token"])
	}
	if _, ok := envelope.Msg["udp_token"]; ok {
		t.Fatalf("cloud-style udp_token field must not appear in the captured LAN offer: %+v", envelope.Msg)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Encode PTZ DP writes using the Tuya 3.5 CONTROL_NEW envelope.
func TestBuildLanDPControl(t *testing.T) {
	got, err := BuildLanDPControl("119", "0")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Protocol int                          `json:"protocol"`
		Type     string                       `json:"t"`
		Data     map[string]map[string]string `json:"data"`
	}
	if err := json.Unmarshal(got, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Protocol != 5 || payload.Type != "int" || payload.Data["dps"]["119"] != "0" {
		t.Fatalf("control payload = %+v", payload)
	}
	if _, err := BuildLanDPControl("", "0"); err == nil {
		t.Fatal("expected empty DP identifier to fail")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Verify the captured Tuya 3.5 GCM output slice for session-key derivation.
func testExpectedV35Session(key, clientNonce, remoteNonce []byte) []byte {
	xored := make([]byte, 16)
	for i := range xored {
		xored[i] = clientNonce[i] ^ remoteNonce[i]
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	sealed := gcm.Seal(nil, clientNonce[:12], xored, nil)
	return sealed[:16]
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Allow a live verification of the 3/4/5 exchange without account metadata.
func TestLan302SessionFromEnvironment(t *testing.T) {
	host, key := os.Getenv("MONAI_CAMERA_HOST"), os.Getenv("MONAI_CAMERA_LOCAL_KEY")
	if host == "" || key == "" {
		t.Skip("live camera environment is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	session, err := DialLan302(ctx, net.JoinHostPort(host, "6668"), []byte(key))
	if err != nil {
		t.Fatalf("live Tuya 3.5 session negotiation failed: %v", err)
	}
	defer session.Close()
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Exercise the IPC_LAN_302 JSON shape documented by the Monai issue.
func TestLan302IssueType32PayloadFromEnvironment(t *testing.T) {
	host, key := os.Getenv("MONAI_CAMERA_HOST"), os.Getenv("MONAI_CAMERA_LOCAL_KEY")
	if host == "" || key == "" {
		t.Skip("live camera environment is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	session, err := DialLan302(ctx, net.JoinHostPort(host, "6668"), []byte(key))
	if err != nil {
		t.Fatalf("live Tuya 3.5 session negotiation failed: %v", err)
	}
	defer session.Close()
	ack, err := session.SendIPC302(ctx, []byte(`{"mode":"webrtc","stream_type":0,"auth":"","datachannel_enable":false}`))
	if err != nil {
		t.Fatalf("camera did not acknowledge the documented IPC_LAN_302 payload: %v", err)
	}
	t.Logf("camera acknowledged IPC_LAN_302 with payload %s", ack)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Check whether this camera requires the capture-reported DP_QUERY primer.
func TestLan302DPQuery10FromEnvironment(t *testing.T) {
	host, key := os.Getenv("MONAI_CAMERA_HOST"), os.Getenv("MONAI_CAMERA_LOCAL_KEY")
	if host == "" || key == "" {
		t.Skip("live camera environment is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	session, err := DialLan302(ctx, net.JoinHostPort(host, "6668"), []byte(key))
	if err != nil {
		t.Fatalf("live Tuya 3.5 session negotiation failed: %v", err)
	}
	defer session.Close()
	reply, err := session.exchange(ctx, lanCmdDPQuery, []byte(`{"data":{"dps":{}}}`))
	if err != nil {
		t.Fatalf("camera did not respond to the capture-reported DP_QUERY primer: %v", err)
	}
	if reply.Command != lanCmdDPQuery {
		t.Fatalf("DP_QUERY response command = %d, want %d", reply.Command, lanCmdDPQuery)
	}
	payload, err := stripLanReturnCode(reply.Payload)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("camera returned a DP_QUERY primer response with %d payload bytes", len(payload))
}
