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
	"encoding/hex"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Ensure the native SDK can associate the offered application media with its BUNDLE group.
func TestEndpointBundlesApplicationMedia(t *testing.T) {
	endpoint, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	var group, mid string
	for _, line := range strings.Split(endpoint.LocalSDP(), "\r\n") {
		if strings.HasPrefix(line, "a=group:") {
			group = strings.TrimPrefix(line, "a=group:")
		}
		if strings.HasPrefix(line, "a=mid:") {
			mid = strings.TrimPrefix(line, "a=mid:")
		}
	}
	if !strings.HasPrefix(group, "BUNDLE ") {
		t.Fatal("LAN offer must declare a BUNDLE group for native media negotiation")
	}
	if mid == "" || !strings.Contains(" "+group+" ", " "+mid+" ") {
		t.Fatal("application media ID must be included in the BUNDLE group")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Match the native SDP AES-key representation independently of the permissive decoder.
func TestEndpointAdvertisesHexEncodedAES128Key(t *testing.T) {
	endpoint, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	var encoded string
	for _, line := range strings.Split(endpoint.LocalSDP(), "\r\n") {
		if strings.HasPrefix(line, "a=aes-key:") {
			encoded = strings.TrimPrefix(line, "a=aes-key:")
		}
	}
	if len(encoded) != 32 {
		t.Fatalf("SDP AES key has %d characters, want 32 hexadecimal characters", len(encoded))
	}
	decoded, err := hex.DecodeString(encoded)
	if err != nil || !bytes.Equal(decoded, endpoint.MediaKey()) {
		t.Fatal("SDP AES key must hex-decode to the media receiver's 16-byte key")
	}
}

type recordingUDPReadBuffer struct {
	size int
	err  error
}

func (r *recordingUDPReadBuffer) SetReadBuffer(size int) error {
	r.size = size
	return r.err
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #2
// Objective: Give the ICE media socket enough receive capacity for bursty video datagrams.
func TestConfigureICEReceiveBufferRequestsBurstCapacity(t *testing.T) {
	conn := &recordingUDPReadBuffer{}
	if err := configureICEReceiveBuffer(conn); err != nil {
		t.Fatal(err)
	}
	if conn.size != mediaUDPReadBufferBytes {
		t.Fatalf("UDP receive buffer request = %d bytes, want %d", conn.size, mediaUDPReadBufferBytes)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #2
// Objective: Fail socket setup if the ICE receive buffer cannot be configured.
func TestConfigureICEReceiveBufferReturnsSocketError(t *testing.T) {
	want := errors.New("socket option failed")
	if err := configureICEReceiveBuffer(&recordingUDPReadBuffer{err: want}); !errors.Is(err, want) {
		t.Fatalf("configureICEReceiveBuffer error = %v, want %v", err, want)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Verify route-local ICE candidates and the Tuya IMM offer SDP.
func TestEndpointBuildsLANIMMSDP(t *testing.T) {
	endpoint, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	sdp := endpoint.LocalSDP()
	for _, fragment := range []string{
		"m=application 9 imm 6001\r\n",
		"a=rtpmap:6001 AES/KCP 330\r\n",
		"a=ice-ufrag:",
		"a=ice-pwd:",
		"a=aes-key:",
		"a=candidate:",
		"a=end-of-candidates\r\n",
	} {
		if !strings.Contains(sdp, fragment) {
			t.Fatalf("LAN IMM SDP lacks %q: %s", fragment, sdp)
		}
	}
	parsed, err := ExtractSDPAESKey(sdp)
	if err != nil || string(parsed) != string(endpoint.MediaKey()) {
		t.Fatalf("SDP media key = %q, err = %v", parsed, err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Parse answer ICE credentials and host candidates for trickle setup.
func TestEndpointParsesRemoteSDPAndTrickleCandidate(t *testing.T) {
	endpoint, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	answer := "v=0\r\nm=application 9 imm 3\r\na=rtpmap:3 AES/KCP 3\r\na=ice-ufrag:remote\r\na=ice-pwd:remotepassword1234567890\r\na=candidate:1 1 UDP 2130706431 127.0.0.1 50000 typ host\r\n"
	if err := endpoint.SetRemoteSDP(answer); err != nil {
		t.Fatal(err)
	}
	if err := endpoint.AddRemoteCandidate("a=candidate:2 1 UDP 2130706430 127.0.0.1 50001 typ host\r"); err != nil {
		t.Fatal(err)
	}
	if err := endpoint.AddRemoteCandidate(""); err != nil {
		t.Fatalf("end-of-candidates marker rejected: %v", err)
	}
}

func TestEndpointAcceptsTuyaMQTTAnswer(t *testing.T) {
	endpoint, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	answer := "v=0\r\nm=application 9 tuya 6001\r\na=rtpmap:6001 AES/KCP 3\r\na=ice-ufrag:remote\r\na=ice-pwd:remotepassword1234567890\r\na=aes-key:00112233445566778899aabbccddeeff\r\n"
	if err := endpoint.SetRemoteSDP(answer); err != nil {
		t.Fatal(err)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Accept the transport name in the live Monai answer while retaining the AES/KCP requirement.
func TestEndpointAcceptsTuyaAnswerTransport(t *testing.T) {
	endpoint, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	answer := "v=0\r\nm=application 9 tuya 6001\r\na=rtpmap:6001 AES/KCP 3\r\na=ice-ufrag:remote\r\na=ice-pwd:remotepassword1234567890\r\n"
	if err := endpoint.SetRemoteSDP(answer); err != nil {
		t.Fatalf("live Monai transport shape rejected: %v", err)
	}
	if err := endpoint.SetRemoteSDP(strings.ReplaceAll(answer, "AES/KCP", "OTHER/PROTO")); err == nil {
		t.Fatal("unsupported media codec must remain rejected")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Establish ICE with a controlling camera, matching captured Monai checks.
func TestEndpointEstablishesICEWithControllingCamera(t *testing.T) {
	caller, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer caller.Close()
	callee, err := NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer callee.Close()
	if err := caller.SetRemoteSDP(callee.LocalSDP()); err != nil {
		t.Fatal(err)
	}
	if err := callee.SetRemoteSDP(caller.LocalSDP()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	accepted := make(chan net.Conn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := callee.agent.Dial(ctx, callee.remoteUfrag, callee.remotePwd)
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()
	callerConn, err := caller.Dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer callerConn.Close()
	var calleeConn net.Conn
	select {
	case calleeConn = <-accepted:
	case err := <-acceptErr:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("timed out waiting for ICE accept")
	}
	defer calleeConn.Close()
	_ = callerConn.SetDeadline(time.Now().Add(time.Second))
	_ = calleeConn.SetDeadline(time.Now().Add(time.Second))
	want := []byte("authenticated media datagram")
	if _, err := callerConn.Write(want); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(calleeConn, got); err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("ICE payload = %q, want %q", got, want)
	}
}
