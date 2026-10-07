// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanstream

import (
	"strings"
	"testing"
)

func TestConfigValidateRequiresExplicitTargetP2PSkill(t *testing.T) {
	config := Config{
		CameraIP:   "192.0.2.10",
		DeviceID:   "device",
		AccountUID: "account",
		LocalKey:   []byte("0123456789abcdef"),
	}
	err := config.validate()
	if err == nil || !strings.Contains(err.Error(), "target camera P2P skill") {
		t.Fatalf("validate() error = %v, want missing target camera P2P skill", err)
	}
}

func TestConfigRequiresCameraMediaPassword(t *testing.T) {
	config := Config{CameraIP: "192.0.2.10", DeviceID: "device", AccountUID: "account", LocalKey: []byte("0123456789abcdef"), P2PSkill: 3}
	if err := config.validate(); err == nil || !strings.Contains(err.Error(), "camera media password") {
		t.Fatalf("missing media password error: %v", err)
	}
}
