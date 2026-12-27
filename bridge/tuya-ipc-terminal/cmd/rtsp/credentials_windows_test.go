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
	t.Setenv("MONAI_TEST_LOCAL_KEY", key)
	t.Setenv("MONAI_CAMERA_LOCAL_KEY", "")
	t.Setenv("MONAI_CAMERA_PASSWORD", "")
	t.Cleanup(func() {
		if err := exec.Command("cmdkey.exe", "/delete:Monai-RTC/LocalKey/"+id).Run(); err != nil {
			if _, lookupErr := camerasecrets.ReadLocalKey(id); lookupErr == nil {
				t.Error("could not remove isolated Windows test credential")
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
}
