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
	"errors"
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

func TestLANStartDefaultsToVerifiedLocalSignaling(t *testing.T) {
	if newLANStartCmd().Flags().Lookup("signaling").DefValue != "lan" {
		t.Fatal("CLI default does not match the verified native launcher")
	}
}

func TestNativeMQTTEnvironmentDoesNotSilentlyFallBack(t *testing.T) {
	for _, name := range []string{"MONAI_MQTT_BROKER_URL", "MONAI_MQTT_CLIENT_ID", "MONAI_MQTT_USERNAME", "MONAI_MQTT_PASSWORD"} {
		t.Setenv(name, "")
	}
	if native, err := readNativeMQTTCredentials("account"); native != nil || err != nil {
		t.Fatal("absent native config did not preserve saved-session selection")
	}
	t.Setenv("MONAI_MQTT_BROKER_URL", "ssl://broker.example:8883")
	if _, err := readNativeMQTTCredentials("account"); err == nil {
		t.Fatal("partial native configuration silently selected web session")
	}
	t.Setenv("MONAI_MQTT_CLIENT_ID", "native-client")
	t.Setenv("MONAI_MQTT_USERNAME", "native-user")
	t.Setenv("MONAI_MQTT_PASSWORD", "synthetic-secret")
	got, err := readNativeMQTTCredentials("account")
	if err != nil || got.AccountUID != "account" || got.ClientID != "native-client" {
		t.Fatal("native session did not preserve issued identity")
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

func TestCameraPasswordCanBeSavedWithoutASecretArgument(t *testing.T) {
	root := NewRTSPCmd()
	cmd, _, err := root.Find([]string{"save-camera-password"})
	if err != nil || cmd.Name() != "save-camera-password" {
		t.Fatal("missing explicit camera password provisioning command")
	}
	if cmd.Flags().Lookup("camera-password") != nil || cmd.Flags().Lookup("camera-password-env") == nil {
		t.Fatal("provisioning must accept an environment reference, not a password argument")
	}
}

func TestCameraPasswordPromptRequiresTerminal(t *testing.T) {
	t.Setenv("MONAI_CAMERA_PASSWORD", "synthetic-value")
	root := NewRTSPCmd()
	root.SetIn(strings.NewReader("synthetic-piped-value\n"))
	root.SetArgs([]string{"save-camera-password", "--device-id", "camera", "--prompt"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "requires a terminal") {
		t.Fatal("prompt must reject redirected input even with a configured environment password")
	}
}

func TestCameraPasswordLoadsOnlyRequestedCameraFromVault(t *testing.T) {
	t.Setenv("MONAI_TEST_MEDIA_PASSWORD", "")
	got, err := resolveCameraPassword("target-camera", "MONAI_TEST_MEDIA_PASSWORD", func(deviceID string) (string, error) {
		if deviceID != "target-camera" {
			t.Fatal("looked up another camera")
		}
		return "synthetic-password", nil
	})
	if err != nil || got != "synthetic-password" {
		t.Fatal("did not load the target camera password from the vault")
	}
}

func TestCameraPasswordEnvironmentWinsWithoutReadingVault(t *testing.T) {
	t.Setenv("MONAI_TEST_MEDIA_PASSWORD", "synthetic-env-password")
	got, err := resolveCameraPassword("camera", "MONAI_TEST_MEDIA_PASSWORD", func(string) (string, error) {
		t.Fatal("vault read despite explicit environment password")
		return "", errors.New("unused")
	})
	if err != nil || got != "synthetic-env-password" {
		t.Fatal("environment password was not preserved")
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
