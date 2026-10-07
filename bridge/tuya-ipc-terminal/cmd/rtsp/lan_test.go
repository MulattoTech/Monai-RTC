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
// Task / Issue: #3
// Objective: Unit tests for LAN RTSP startup command and CLI flags

package rtsp

import (
	"strings"
	"testing"
)

func TestReadOptionalJSONEnvPreservesCapturedLANValue(t *testing.T) {
	t.Setenv("MONAI_TEST_LAN_TOKEN", `[{"urls":["stun:192.0.2.2:3478"]}]`)
	raw, err := readOptionalJSONEnv("MONAI_TEST_LAN_TOKEN")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `[{"urls":["stun:192.0.2.2:3478"]}]` {
		t.Fatalf("raw LAN token = %s, want captured JSON preserved", raw)
	}
}

func TestLANStartUsesOneMediaMTXRTPIngestAddress(t *testing.T) {
	cmd := newLANStartCmd()
	if cmd.Flags().Lookup("mediamtx-audio-rtp") != nil {
		t.Fatal("LAN stream must use one MediaMTX RTP ingest address for all tracks")
	}
}

func TestLANStartAcceptsOnlyEnvironmentReferenceForMediaPassword(t *testing.T) {
	cmd := newLANStartCmd()
	f := cmd.Flags().Lookup("camera-password-env")
	if f == nil || f.DefValue != "MONAI_CAMERA_PASSWORD" {
		t.Fatal("camera password environment flag is missing")
	}
	if cmd.Flags().Lookup("camera-password") != nil {
		t.Fatal("camera password must not appear in process arguments")
	}
}

func TestLANStartRejectsMissingMediaPasswordBeforeNetwork(t *testing.T) {
	t.Setenv("MONAI_ACCOUNT_UID", "synthetic")
	t.Setenv("MONAI_CAMERA_LOCAL_KEY", "0123456789abcdef")
	t.Setenv("MONAI_CAMERA_PASSWORD", "")
	cmd := newLANStartCmd()
	_ = cmd.Flags().Set("camera-ip", "invalid")
	_ = cmd.Flags().Set("device-id", "synthetic")
	_ = cmd.Flags().Set("p2p-skill", "3")
	err := runLANStart(cmd, nil)
	if err == nil || !strings.Contains(err.Error(), "MONAI_CAMERA_PASSWORD") {
		t.Fatalf("missing environment configuration error: %v", err)
	}
}

func TestReadOptionalJSONEnvRejectsInvalidValueWithoutEchoingIt(t *testing.T) {
	secretLikeValue := `{"username":"private","credential":"private"}`
	t.Setenv("MONAI_TEST_LAN_TOKEN", secretLikeValue+" trailing")
	_, err := readOptionalJSONEnv("MONAI_TEST_LAN_TOKEN")
	if err == nil || !strings.Contains(err.Error(), "valid JSON") {
		t.Fatalf("error = %v, want JSON validation error", err)
	}
	if strings.Contains(err.Error(), secretLikeValue) {
		t.Fatalf("validation error should not expose the value: %v", err)
	}
}
