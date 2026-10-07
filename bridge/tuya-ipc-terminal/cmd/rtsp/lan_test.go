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
	"tuya-ipc-terminal/pkg/storage"
	"tuya-ipc-terminal/pkg/tuya"
)

func TestSelectCameraSessionDoesNotFallBackToWrongOwner(t *testing.T) {
	users := []storage.UserSession{{UserKey: "wrong-account", SessionData: &tuya.SessionData{LoginResult: &tuya.LoginResult{}}}}
	cameras := []storage.CameraInfo{{DeviceID: "camera", UserKey: "matching-account"}}
	if _, err := selectCameraSession("camera", users, cameras); err == nil {
		t.Fatal("selected an unrelated account")
	}
	users = append(users, storage.UserSession{UserKey: "matching-account", SessionData: &tuya.SessionData{LoginResult: &tuya.LoginResult{}}})
	got, err := selectCameraSession("camera", users, cameras)
	if err != nil || got != users[1].SessionData {
		t.Fatal("did not select camera owner")
	}
	if _, err := selectCameraSession("unregistered", users, cameras); err == nil {
		t.Fatal("ambiguous fallback selected an account")
	}
}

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
