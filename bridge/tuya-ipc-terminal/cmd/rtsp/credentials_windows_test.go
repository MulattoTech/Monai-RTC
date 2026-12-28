//go:build windows

package rtsp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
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
	const importedKey = "fixture-key-1234"
	deviceInfo := func(deviceID, localKey string) string {
		return fmt.Sprintf(`{"success":true,"result":{"id":%q,"local_key":%q}}`, deviceID, localKey)
	}
	importKey := func(body string) error {
		root := NewRTSPCmd()
		root.SetIn(strings.NewReader(body))
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetArgs([]string{"save-camera-local-key", "--device-id", id, "--device-info-stdin"})
		return root.Execute()
	}
	for _, body := range []string{
		deviceInfo(id+"-other", importedKey),
		deviceInfo(id, "short"),
		deviceInfo(id, importedKey) + " trailing content",
		strings.Repeat(" ", 64<<10) + deviceInfo(id, importedKey),
		`{"success":false}`,
	} {
		if err := importKey(body); err == nil || strings.Contains(err.Error(), importedKey) {
			t.Fatal("device-info import accepted invalid input or leaked a key")
		}
		if got, err := camerasecrets.ReadLocalKey(id); err != nil || got != key {
			t.Fatal("rejected device-info import changed the saved key")
		}
	}
	if err := importKey(deviceInfo(id, importedKey)); err != nil {
		t.Fatal(err)
	}
	if got, err := camerasecrets.ReadLocalKey(id); err != nil || got != importedKey {
		t.Fatal("authorized device-info import did not save the key")
	}
	if _, err := camerasecrets.ReadPassword(id); err != camerasecrets.ErrNotFound {
		t.Fatal("LAN key was not isolated from the media password entry")
	}
	resume := func(command string, flags ...string) error {
		root := NewPairedRTSPCmd()
		root.SetIn(strings.NewReader(""))
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetArgs(append([]string{command, "--device-id", id, "--if-missing"}, flags...))
		return root.Execute()
	}
	if err := resume("save-camera-local-key"); err != nil {
		t.Fatal("setup prompted for a local key that was already imported")
	}
	if err := resume("save-camera-password", "--prompt"); err == nil || !strings.Contains(err.Error(), "requires a terminal") {
		t.Fatal("setup did not request the missing media password")
	}
	if got, err := camerasecrets.ReadLocalKey(id); err != nil || got != importedKey {
		t.Fatal("unfinished setup changed the imported local key")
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
	t.Setenv("MONAI_TEST_LOCAL_KEY", "alternate-key-12")
	t.Setenv("MONAI_TEST_MEDIA_PASSWORD", "alternate-media-password")
	if err := resume("save-camera-local-key", "--local-key-env", "MONAI_TEST_LOCAL_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := resume("save-camera-password", "--camera-password-env", "MONAI_TEST_MEDIA_PASSWORD"); err != nil {
		t.Fatal(err)
	}
	if got, err := camerasecrets.ReadLocalKey(id); err != nil || got != importedKey {
		t.Fatal("resuming setup replaced the imported local key")
	}
	if got, err := camerasecrets.ReadPassword(id); err != nil || got != password {
		t.Fatal("resuming setup replaced the saved password")
	}
	if err := check(id + "-other"); err == nil || !strings.Contains(err.Error(), "saved camera local key") {
		t.Fatal("credential check accepted a different camera")
	}
	if strings.Contains(output.String(), key) || strings.Contains(output.String(), password) || strings.Contains(output.String(), importedKey) {
		t.Fatal("credential check or provisioning exposed a secret")
	}
}
