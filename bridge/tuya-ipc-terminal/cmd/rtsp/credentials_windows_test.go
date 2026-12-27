//go:build windows

package rtsp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os/exec"
	"strings"
	"testing"

	"tuya-ipc-terminal/pkg/camerasecrets"
)

func TestLocalKeyProvisioningAndLANStartUseWindowsVault(t *testing.T) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	id := "monai-test-" + hex.EncodeToString(nonce[:])
	key := "0123456789abcdef"
	password := "monai-test-password"
	t.Setenv("MONAI_TEST_LOCAL_KEY", key)
	t.Setenv("MONAI_TEST_MEDIA_PASSWORD", password)
	t.Setenv("MONAI_CAMERA_LOCAL_KEY", "")
	t.Setenv("MONAI_CAMERA_PASSWORD", "")
	t.Cleanup(func() {
		if err := exec.Command("cmdkey.exe", "/delete:Monai-RTC/LocalKey/"+id).Run(); err != nil {
			if _, lookupErr := camerasecrets.ReadLocalKey(id); lookupErr == nil {
				t.Error("could not remove isolated Windows test credential")
			}
		}
		if err := exec.Command("cmdkey.exe", "/delete:Monai-RTC/Camera/"+id).Run(); err != nil {
			if _, lookupErr := camerasecrets.ReadPassword(id); lookupErr == nil {
				t.Error("could not remove isolated Windows test password")
			}
		}
	})
	var output bytes.Buffer
	root := NewRTSPCmd()
	root.SetOut(&output)
	root.SetArgs([]string{"save-camera-local-key", "--device-id", id, "--local-key-env", "MONAI_TEST_LOCAL_KEY"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), key) {
		t.Fatal("provisioning exposed the key")
	}
	if err := camerasecrets.SaveLocalKey(id, "too-short"); err == nil {
		t.Fatal("allowed invalid replacement key")
	}
	if got, err := camerasecrets.ReadLocalKey(id); err != nil || got != key {
		t.Fatal("did not read the saved key from Windows Credential Manager")
	}
	if _, err := camerasecrets.ReadPassword(id); err != camerasecrets.ErrNotFound {
		t.Fatal("LAN key was not isolated from the media password entry")
	}
	cli := newLANStartCmd()
	cli.SetArgs([]string{"--camera-ip", "invalid", "--device-id", id, "--account-uid", "synthetic"})
	cli.SetErr(&output)
	cli.SetOut(&output)
	if err := cli.Execute(); err == nil || !strings.Contains(err.Error(), "MONAI_CAMERA_PASSWORD") {
		t.Fatal("LAN startup did not pass key lookup and stop at the missing media password")
	}
	check := func(deviceID string) error {
		root := NewRTSPCmd()
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetArgs([]string{"check-camera-credentials", "--device-id", deviceID})
		return root.Execute()
	}
	if err := check(id); err == nil || !strings.Contains(err.Error(), "saved camera media password") {
		t.Fatal("credential check accepted a camera with only a local key")
	}
	save := NewRTSPCmd()
	save.SetOut(&output)
	save.SetArgs([]string{"save-camera-password", "--device-id", id, "--camera-password-env", "MONAI_TEST_MEDIA_PASSWORD"})
	if err := save.Execute(); err != nil {
		t.Fatal(err)
	}
	if err := check(id); err != nil {
		t.Fatal(err)
	}
	if err := check(id + "-other"); err == nil || !strings.Contains(err.Error(), "saved camera local key") {
		t.Fatal("credential check accepted a different camera")
	}
	if strings.Contains(output.String(), key) || strings.Contains(output.String(), password) {
		t.Fatal("credential check or provisioning exposed a secret")
	}
}
