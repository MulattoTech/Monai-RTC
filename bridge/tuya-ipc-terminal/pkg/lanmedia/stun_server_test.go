package lanmedia

import (
	"net"
	"testing"
	"time"

	"github.com/pion/stun/v3"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Prove the LAN STUN responder reflects a camera binding query to its source tuple.
func TestLocalSTUNResponderReturnsXORMappedAddress(t *testing.T) {
	loopback := net.ParseIP("127.0.0.1")
	responder, err := StartLocalSTUNResponder(loopback, loopback)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = responder.Close() })

	serverAddr, err := net.ResolveUDPAddr("udp4", responder.Addr())
	if err != nil {
		t.Fatal(err)
	}
	client, err := net.DialUDP("udp4", nil, serverAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	request := stun.MustBuild(stun.TransactionID, stun.BindingRequest, stun.Fingerprint)
	if _, err := client.Write(request.Raw); err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, 512)
	n, err := client.Read(packet)
	if err != nil {
		t.Fatalf("read STUN binding response: %v", err)
	}
	var response stun.Message
	if err := response.UnmarshalBinary(packet[:n]); err != nil {
		t.Fatal(err)
	}
	if response.Type != stun.BindingSuccess {
		t.Fatalf("STUN response type = %v, want BindingSuccess", response.Type)
	}
	if response.TransactionID != request.TransactionID {
		t.Fatalf("STUN transaction id = %x, want %x", response.TransactionID, request.TransactionID)
	}
	var mapped stun.XORMappedAddress
	if err := response.Parse(&mapped); err != nil {
		t.Fatal(err)
	}
	clientAddr := client.LocalAddr().(*net.UDPAddr)
	if !mapped.IP.Equal(clientAddr.IP) || mapped.Port != clientAddr.Port {
		t.Fatalf("XOR-MAPPED-ADDRESS = %s, want %s", &mapped, clientAddr)
	}
	stats := responder.Stats()
	if stats.Datagrams != 1 || stats.CameraDatagrams != 1 || stats.BindingRequests != 1 || stats.Responses != 1 {
		t.Fatalf("STUN responder stats = %+v, want one camera binding request and response", stats)
	}
}
