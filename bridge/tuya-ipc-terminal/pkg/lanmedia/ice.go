// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanmedia

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/ice/v4"
)

const mediaUDPReadBufferBytes = 4 << 20

type udpReadBufferSetter interface {
	SetReadBuffer(int) error
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #2
// Objective: Request burst capacity on the UDP socket used by ICE media.
func configureICEReceiveBuffer(conn udpReadBufferSetter) error {
	if conn == nil {
		return errors.New("ICE media UDP socket is required")
	}
	if err := conn.SetReadBuffer(mediaUDPReadBufferBytes); err != nil {
		return fmt.Errorf("set ICE media UDP receive buffer: %w", err)
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Own local and remote ICE candidates for the Tuya LAN IMM media session.
type Endpoint struct {
	closeOnce   sync.Once
	closeErr    error
	agent       *ice.Agent
	mediaMux    *ice.UDPMuxDefault
	localIP     net.IP
	localUfrag  string
	localPwd    string
	localSDP    string
	mediaKey    []byte
	remoteUfrag string
	remotePwd   string
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Gather a route-specific UDP host candidate and build the LAN IMM offer SDP.
func NewEndpoint(cameraIP string) (*Endpoint, error) {
	remoteIP := net.ParseIP(cameraIP)
	if remoteIP == nil || remoteIP.To4() == nil {
		return nil, errors.New("camera IP must be a valid IPv4 address")
	}
	route, err := net.Dial("udp4", net.JoinHostPort(remoteIP.String(), "9"))
	if err != nil {
		return nil, fmt.Errorf("select LAN route to camera: %w", err)
	}
	local, ok := route.LocalAddr().(*net.UDPAddr)
	_ = route.Close()
	if !ok || local.IP == nil || local.IP.To4() == nil {
		return nil, errors.New("could not determine local IPv4 route to camera")
	}

	localIP := append(net.IP(nil), local.IP.To4()...)
	mediaConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: localIP})
	if err != nil {
		return nil, fmt.Errorf("bind ICE media UDP socket: %w", err)
	}
	if err := configureICEReceiveBuffer(mediaConn); err != nil {
		_ = mediaConn.Close()
		return nil, err
	}
	mediaMux := ice.NewUDPMuxDefault(ice.UDPMuxParams{UDPConn: mediaConn})
	agent, err := ice.NewAgent(&ice.AgentConfig{
		NetworkTypes:        []ice.NetworkType{ice.NetworkTypeUDP4},
		CandidateTypes:      []ice.CandidateType{ice.CandidateTypeHost},
		MulticastDNSMode:    ice.MulticastDNSModeDisabled,
		IncludeLoopback:     localIP.IsLoopback(),
		IPFilter:            func(ip net.IP) bool { return ip.Equal(localIP) },
		UDPMux:              mediaMux,
		KeepaliveInterval:   durationPointer(2 * time.Second),
		DisconnectedTimeout: durationPointer(5 * time.Second),
	})
	if err != nil {
		_ = mediaMux.Close()
		return nil, fmt.Errorf("create ICE agent: %w", err)
	}
	endpoint := &Endpoint{agent: agent, mediaMux: mediaMux, localIP: localIP}
	endpoint.mediaKey, err = newMediaKey()
	if err != nil {
		_ = agent.Close()
		_ = mediaMux.Close()
		return nil, err
	}
	if err := endpoint.gather(); err != nil {
		_ = agent.Close()
		_ = mediaMux.Close()
		return nil, err
	}
	return endpoint, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Declare the native BUNDLE media association and hex-encode the SDP media key.
func (e *Endpoint) gather() error {
	candidates := make(chan ice.Candidate, 16)
	complete := make(chan struct{})
	if err := e.agent.OnCandidate(func(candidate ice.Candidate) {
		if candidate == nil {
			close(complete)
			return
		}
		candidates <- candidate
	}); err != nil {
		return fmt.Errorf("register ICE candidate callback: %w", err)
	}
	if err := e.agent.GatherCandidates(); err != nil {
		return fmt.Errorf("gather ICE candidates: %w", err)
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	var localCandidates []string
gatherLoop:
	for {
		select {
		case candidate := <-candidates:
			localCandidates = append(localCandidates, "candidate:"+strings.TrimRight(candidate.Marshal(), "\r\n"))
		case <-complete:
			break gatherLoop
		case <-timer.C:
			return errors.New("timed out gathering local ICE candidates")
		}
	}
	if len(localCandidates) == 0 {
		return errors.New("ICE agent gathered no local UDP host candidates")
	}
	e.localUfrag, e.localPwd, _ = e.agent.GetLocalUserCredentials()
	if e.localUfrag == "" || e.localPwd == "" {
		return errors.New("ICE agent returned empty local credentials")
	}
	sessionID, err := newSDPSessionID()
	if err != nil {
		return err
	}
	var sdp strings.Builder
	fmt.Fprintf(&sdp, "v=0\r\no=- %s 2 IN IP4 %s\r\ns=Monai LAN\r\nc=IN IP4 0.0.0.0\r\nt=0 0\r\na=group:BUNDLE 0\r\na=ice-options:trickle\r\na=ice-ufrag:%s\r\na=ice-pwd:%s\r\nm=application 9 imm 6001\r\nc=IN IP4 0.0.0.0\r\na=mid:0\r\na=rtpmap:6001 AES/KCP 330\r\na=aes-key:%s\r\n", sessionID, e.localIP.String(), e.localUfrag, e.localPwd, hex.EncodeToString(e.mediaKey))
	for _, candidate := range localCandidates {
		fmt.Fprintf(&sdp, "a=%s\r\n", strings.TrimPrefix(candidate, "a="))
	}
	sdp.WriteString("a=end-of-candidates\r\n")
	e.localSDP = sdp.String()
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Return the generated LAN IMM offer SDP.
func (e *Endpoint) LocalSDP() string {
	if e == nil {
		return ""
	}
	return e.localSDP
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Return a copy of the selected LAN interface address for signaling helpers.
func (e *Endpoint) LocalIP() net.IP {
	if e == nil {
		return nil
	}
	return append(net.IP(nil), e.localIP...)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Return a copy of the AES-128 key advertised by this endpoint's offer.
func (e *Endpoint) MediaKey() []byte {
	if e == nil {
		return nil
	}
	return append([]byte(nil), e.mediaKey...)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Read ICE credentials and accept the live camera's tuya answer transport.
func (e *Endpoint) SetRemoteSDP(answer string) error {
	if e == nil || e.agent == nil {
		return errors.New("ICE endpoint is closed")
	}
	hasIMMMedia, hasKCPCodec := false, false
	for _, line := range strings.Split(strings.ReplaceAll(answer, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "m=application ") && (strings.Contains(line, " imm ") || strings.Contains(line, " tuya ")):
			hasIMMMedia = true
		case strings.HasPrefix(line, "a=rtpmap:") && strings.Contains(line, " AES/KCP "):
			hasKCPCodec = true
		case strings.HasPrefix(line, "a=ice-ufrag:"):
			e.remoteUfrag = strings.TrimPrefix(line, "a=ice-ufrag:")
		case strings.HasPrefix(line, "a=ice-pwd:"):
			e.remotePwd = strings.TrimPrefix(line, "a=ice-pwd:")
		case strings.HasPrefix(line, "a=candidate:"):
			if err := e.AddRemoteCandidate(strings.TrimPrefix(line, "a=")); err != nil {
				return err
			}
		}
	}
	if e.remoteUfrag == "" || e.remotePwd == "" {
		return errors.New("camera answer SDP is missing ICE credentials")
	}
	if !hasIMMMedia || !hasKCPCodec {
		return errors.New("camera answer SDP does not describe the Tuya IMM AES/KCP media mode")
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Add trickled ICE candidates and pass the empty completion marker to Pion.
func (e *Endpoint) AddRemoteCandidate(raw string) error {
	if e == nil || e.agent == nil {
		return errors.New("ICE endpoint is closed")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return e.agent.AddRemoteCandidate(nil)
	}
	raw = strings.TrimPrefix(raw, "a=")
	raw = strings.TrimSuffix(raw, "\r")
	candidate, err := ice.UnmarshalCandidate(raw)
	if err != nil {
		return fmt.Errorf("parse remote ICE candidate: %w", err)
	}
	if err := e.agent.AddRemoteCandidate(candidate); err != nil {
		return fmt.Errorf("add remote ICE candidate: %w", err)
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Accept the controlling camera's nomination and avoid its observed STUN 487 role conflict.
func (e *Endpoint) Dial(ctx context.Context) (net.Conn, error) {
	if e == nil || e.agent == nil {
		return nil, errors.New("ICE endpoint is closed")
	}
	if e.remoteUfrag == "" || e.remotePwd == "" {
		return nil, errors.New("remote ICE credentials have not been set")
	}
	conn, err := e.agent.Accept(ctx, e.remoteUfrag, e.remotePwd)
	if err != nil {
		return nil, fmt.Errorf("establish camera ICE media connection: %w", err)
	}
	return endpointConn{Conn: conn, endpoint: e}, nil
}

// Conn.Close and Endpoint.Close must share one owner: Pion v4.0.10 does not
// tolerate concurrent calls through these two paths during cancellation.
type endpointConn struct {
	net.Conn
	endpoint *Endpoint
}

func (c endpointConn) Close() error { return c.endpoint.Close() }

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Release ICE sockets and candidate state.
func (e *Endpoint) Close() error {
	if e == nil || e.agent == nil {
		return nil
	}
	e.closeOnce.Do(func() {
		e.closeErr = e.agent.Close()
		clear(e.mediaKey)
		if e.mediaMux != nil {
			e.closeErr = errors.Join(e.closeErr, e.mediaMux.Close())
		}
	})
	return e.closeErr
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Generate a unique numeric SDP origin identifier.
func newSDPSessionID() (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", fmt.Errorf("generate SDP session identifier: %w", err)
	}
	value := binary.BigEndian.Uint64(random[:])
	if value == 0 {
		value = 1
	}
	return strconv.FormatUint(value, 10), nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #2
// Objective: Generate a printable 16-byte key for the Tuya SDP aes-key attribute.
func newMediaKey() ([]byte, error) {
	var random [10]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, fmt.Errorf("generate media key: %w", err)
	}
	value := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(random[:])
	if len(value) != 16 {
		return nil, errors.New("generated media key has an invalid length")
	}
	return []byte(value), nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Supply duration values to the Pion ICE agent configuration.
func durationPointer(value time.Duration) *time.Duration {
	return &value
}
