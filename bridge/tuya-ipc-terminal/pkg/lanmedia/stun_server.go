package lanmedia

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/pion/stun/v3"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Serve camera-only RFC 5389 binding queries for local ICE gathering.
type LocalSTUNStats struct {
	Datagrams             uint64
	CameraDatagrams       uint64
	BindingRequests       uint64
	AuthenticatedRequests uint64
	InvalidRequests       uint64
	Responses             uint64
}

type LocalSTUNResponder struct {
	conn                  *net.UDPConn
	cameraIP              net.IP
	close                 sync.Once
	closeErr              error
	done                  chan struct{}
	datagrams             atomic.Uint64
	cameraDatagrams       atomic.Uint64
	bindingRequests       atomic.Uint64
	authenticatedRequests atomic.Uint64
	invalidRequests       atomic.Uint64
	responses             atomic.Uint64
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Bind a route-local STUN responder restricted to the target camera.
func StartLocalSTUNResponder(bindIP, cameraIP net.IP) (*LocalSTUNResponder, error) {
	if bindIP == nil || bindIP.To4() == nil {
		return nil, errors.New("local STUN bind address must be IPv4")
	}
	if cameraIP == nil || cameraIP.To4() == nil {
		return nil, errors.New("local STUN camera address must be IPv4")
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: append(net.IP(nil), bindIP.To4()...)})
	if err != nil {
		return nil, fmt.Errorf("bind LAN-local STUN responder: %w", err)
	}
	responder := &LocalSTUNResponder{
		conn:     conn,
		cameraIP: append(net.IP(nil), cameraIP.To4()...),
		done:     make(chan struct{}),
	}
	go responder.serve()
	return responder, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Return the numeric LAN address to place in the IPC_LAN_302 token.
func (s *LocalSTUNResponder) URL() string {
	if s == nil || s.conn == nil {
		return ""
	}
	addr, ok := s.conn.LocalAddr().(*net.UDPAddr)
	if !ok || addr.IP == nil {
		return ""
	}
	return "stun:" + net.JoinHostPort(addr.IP.String(), strconv.Itoa(addr.Port))
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Expose the bound address for local transport verification.
func (s *LocalSTUNResponder) Addr() string {
	if s == nil || s.conn == nil {
		return ""
	}
	return s.conn.LocalAddr().String()
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Report successful camera STUN queries for LAN negotiation diagnostics.
func (s *LocalSTUNResponder) RequestCount() uint64 {
	if s == nil {
		return 0
	}
	return s.responses.Load()
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Report safe packet counts for diagnosing the live ICE signaling boundary.
func (s *LocalSTUNResponder) Stats() LocalSTUNStats {
	if s == nil {
		return LocalSTUNStats{}
	}
	return LocalSTUNStats{
		Datagrams:             s.datagrams.Load(),
		CameraDatagrams:       s.cameraDatagrams.Load(),
		BindingRequests:       s.bindingRequests.Load(),
		AuthenticatedRequests: s.authenticatedRequests.Load(),
		InvalidRequests:       s.invalidRequests.Load(),
		Responses:             s.responses.Load(),
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Answer only unauthenticated STUN Binding Requests from the camera.
func (s *LocalSTUNResponder) serve() {
	defer close(s.done)
	packet := make([]byte, 1500)
	for {
		n, source, err := s.conn.ReadFromUDP(packet)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if netErr, ok := err.(net.Error); ok && netErr.Temporary() {
				continue
			}
			return
		}
		s.datagrams.Add(1)
		if source.IP == nil || !source.IP.Equal(s.cameraIP) {
			continue
		}
		s.cameraDatagrams.Add(1)
		var request stun.Message
		if err := request.UnmarshalBinary(packet[:n]); err != nil || request.Type != stun.BindingRequest {
			s.invalidRequests.Add(1)
			continue
		}
		s.bindingRequests.Add(1)
		if _, err := request.Get(stun.AttrUsername); err == nil {
			// Username-bearing ICE checks are handled by the ICE agent's media socket.
			s.authenticatedRequests.Add(1)
			continue
		}
		response := new(stun.Message)
		mapped := &stun.XORMappedAddress{IP: source.IP, Port: source.Port}
		if err := response.Build(stun.BindingSuccess, &request, mapped, stun.Fingerprint); err != nil {
			continue
		}
		if _, err := s.conn.WriteToUDP(response.Raw, source); err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		s.responses.Add(1)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Stop the responder and wait until its UDP receive loop exits.
func (s *LocalSTUNResponder) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	s.close.Do(func() {
		s.closeErr = s.conn.Close()
		<-s.done
	})
	return s.closeErr
}
