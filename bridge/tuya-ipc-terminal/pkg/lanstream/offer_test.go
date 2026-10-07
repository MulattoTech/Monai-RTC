package lanstream

import (
	"encoding/json"
	"net"
	"testing"

	"tuya-ipc-terminal/pkg/lanmedia"
	"tuya-ipc-terminal/pkg/tuya"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Ensure Type32 offers advertise the route-local STUN service to the camera.
func TestBuildLANOfferConfigIncludesLocalSTUNServer(t *testing.T) {
	endpoint, err := lanmedia.NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = endpoint.Close() })
	loopback := net.ParseIP("127.0.0.1")
	responder, err := lanmedia.StartLocalSTUNResponder(endpoint.LocalIP(), loopback)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = responder.Close() })

	offer := buildLANOfferConfig(Config{
		AccountUID: "account", DeviceID: "device", P2PSkill: 1635,
	}, endpoint, responder.URL())
	encoded, err := tuya.BuildLan302Offer(offer)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Msg struct {
			Token []tuya.ICEServer `json:"token"`
		} `json:"msg"`
	}
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Msg.Token) != 1 || envelope.Msg.Token[0].Urls != responder.URL() {
		t.Fatalf("offer token = %#v, want one LAN-local server %q", envelope.Msg.Token, responder.URL())
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Pass target-configured identity fields and the issue-requested HD stream selector.
func TestBuildLANOfferConfigPassesConfiguredFields(t *testing.T) {
	endpoint, err := lanmedia.NewEndpoint("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = endpoint.Close() })

	config := Config{
		AccountUID: "account", DeviceID: "device", MotoID: "moto", SubDeviceID: "sub-device",
		P2PSkill: 1603, StreamType: 0,
		TokenJSON:    json.RawMessage(`[{"urls":["stun:10.0.0.2:3478"]}]`),
		TCPTokenJSON: json.RawMessage(`{"sessionId":"session"}`),
		LogJSON:      json.RawMessage(`{"level":"info"}`),
	}
	offer := buildLANOfferConfig(config, endpoint, "stun:127.0.0.1:3478")
	encoded, err := tuya.BuildLan302Offer(offer)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Header map[string]any             `json:"header"`
		Msg    map[string]json.RawMessage `json:"msg"`
	}
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Header["moto_id"] != "moto" || envelope.Header["sub_dev_id"] != "sub-device" || envelope.Header["sessionid"] == "" || envelope.Header["trace_id"] == "" {
		t.Fatalf("LAN offer header does not preserve configured fields: %#v", envelope.Header)
	}
	for field, want := range map[string]string{
		"token":     `[{"urls":["stun:10.0.0.2:3478"]}]`,
		"tcp_token": `{"sessionId":"session"}`,
		"log":       `{"level":"info"}`,
		"stream_type": `0`,
	} {
		if string(envelope.Msg[field]) != want {
			t.Fatalf("LAN offer %s = %s, want %s", field, envelope.Msg[field], want)
		}
	}
}
