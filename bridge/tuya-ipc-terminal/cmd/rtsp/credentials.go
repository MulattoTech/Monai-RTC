// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Provision camera passwords without secrets in arguments or files.
package rtsp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"
	"tuya-ipc-terminal/pkg/camerasecrets"
)

func readCameraSecret(cmd *cobra.Command, label string) (string, error) {
	in, ok := cmd.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return "", errors.New("interactive credential entry requires a terminal")
	}
	cmd.Printf("%s (input hidden): ", label)
	input, err := term.ReadPassword(int(in.Fd()))
	cmd.Println()
	defer clear(input)
	if err != nil {
		return "", fmt.Errorf("read camera credential: %w", err)
	}
	return string(input), nil
}

func newSaveCameraLocalKeyCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "save-camera-local-key", Short: "Save a camera local key to this Windows user's credential store"}
	cmd.Flags().String("device-id", "", "camera identifier")
	cmd.Flags().Bool("if-missing", false, "keep a valid saved local key")
	cmd.Flags().String("local-key-env", "", "read the key from this environment variable instead of prompting")
	cmd.Flags().Bool("device-info-stdin", false, "read an authorized Tuya device-information API response from stdin")
	cmd.MarkFlagsMutuallyExclusive("device-info-stdin", "local-key-env")
	_ = cmd.MarkFlagRequired("device-id")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		deviceID, _ := cmd.Flags().GetString("device-id")
		if skip, err := preserveSavedCredential(cmd, deviceID, "local key", camerasecrets.ReadLocalKey); skip || err != nil {
			return err
		}
		name, _ := cmd.Flags().GetString("local-key-env")
		importDeviceInfo, _ := cmd.Flags().GetBool("device-info-stdin")
		var key string
		var err error
		switch {
		case importDeviceInfo:
			key, err = localKeyFromDeviceInfo(cmd.InOrStdin(), deviceID)
		case name != "":
			key = os.Getenv(name)
		default:
			key, err = readCameraSecret(cmd, "Camera local key")
		}
		if err != nil {
			return err
		}
		if err := camerasecrets.SaveLocalKey(deviceID, key); err != nil {
			return err
		}
		cmd.Println("Camera local key saved in the current Windows user's credential store.")
		return nil
	}
	return cmd
}

func localKeyFromDeviceInfo(input io.Reader, deviceID string) (string, error) {
	const maxResponseBytes = 64 << 10
	data, err := io.ReadAll(io.LimitReader(input, maxResponseBytes+1))
	defer clear(data)
	if err != nil || len(data) > maxResponseBytes {
		return "", errors.New("unable to read the Tuya device-information response")
	}
	var response struct {
		Success bool `json:"success"`
		Result  struct {
			ID       string `json:"id"`
			LocalKey string `json:"local_key"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &response) != nil || !response.Success {
		return "", errors.New("expected a successful Tuya device-information response")
	}
	if deviceID == "" || response.Result.ID != deviceID {
		return "", errors.New("the Tuya response does not identify the selected camera")
	}
	if err := camerasecrets.ValidateLocalKey(response.Result.LocalKey); err != nil {
		return "", err
	}
	return response.Result.LocalKey, nil
}

func resolveCameraLocalKey(deviceID, envName string, lookup func(string) (string, error)) (string, error) {
	if key := os.Getenv(envName); key != "" {
		return key, camerasecrets.ValidateLocalKey(key)
	}
	if deviceID != "" {
		key, err := lookup(deviceID)
		if err == nil {
			return key, camerasecrets.ValidateLocalKey(key)
		}
		if !errors.Is(err, camerasecrets.ErrNotFound) {
			return "", err
		}
	}
	return "", fmt.Errorf("local key environment variable %q is not set; pass the device ID and provision its Windows credential with rtsp save-camera-local-key", envName)
}

func newSaveCameraPasswordCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "save-camera-password", Short: "Save a camera password to this Windows user's credential store"}
	cmd.Flags().String("device-id", "", "camera identifier")
	cmd.Flags().Bool("if-missing", false, "keep a valid saved media password")
	cmd.Flags().String("camera-password-env", "MONAI_CAMERA_PASSWORD", "environment variable containing this camera's RTC password")
	cmd.Flags().Bool("prompt", false, "read the media password from a terminal with input hidden")
	cmd.MarkFlagsMutuallyExclusive("prompt", "camera-password-env")
	_ = cmd.MarkFlagRequired("device-id")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		deviceID, _ := cmd.Flags().GetString("device-id")
		if skip, err := preserveSavedCredential(cmd, deviceID, "media password", camerasecrets.ReadPassword); skip || err != nil {
			return err
		}
		name, _ := cmd.Flags().GetString("camera-password-env")
		prompt, _ := cmd.Flags().GetBool("prompt")
		password := os.Getenv(name)
		if prompt {
			var err error
			password, err = readCameraSecret(cmd, "Camera media password")
			if err != nil {
				return err
			}
		}
		if err := camerasecrets.SavePassword(deviceID, password); err != nil {
			return err
		}
		cmd.Println("Camera password saved in the current Windows user's credential store.")
		return nil
	}
	return cmd
}

func preserveSavedCredential(cmd *cobra.Command, deviceID, label string, read func(string) (string, error)) (bool, error) {
	keepSaved, _ := cmd.Flags().GetBool("if-missing")
	if !keepSaved {
		return false, nil
	}
	_, err := read(deviceID)
	if errors.Is(err, camerasecrets.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("unable to check saved camera %s: %w", label, err)
	}
	cmd.Printf("Using the saved camera %s from Windows Credential Manager.\n", label)
	return true, nil
}

func newCheckCameraCredentialsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "check-camera-credentials", Short: "Check whether the selected camera's credentials are saved without printing them"}
	cmd.Flags().String("device-id", "", "camera identifier")
	_ = cmd.MarkFlagRequired("device-id")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		deviceID, _ := cmd.Flags().GetString("device-id")
		if _, err := camerasecrets.ReadLocalKey(deviceID); err != nil {
			return fmt.Errorf("saved camera local key: %w", err)
		}
		if _, err := camerasecrets.ReadPassword(deviceID); err != nil {
			return fmt.Errorf("saved camera media password: %w", err)
		}
		cmd.Println("Camera local key and media password are saved for this Windows user.")
		return nil
	}
	return cmd
}

func resolveCameraPassword(deviceID, envName string, lookup func(string) (string, error)) (string, error) {
	if password := os.Getenv(envName); password != "" {
		return password, nil
	}
	password, err := lookup(deviceID)
	if err == nil && password != "" {
		return password, nil
	}
	if err != nil && !errors.Is(err, camerasecrets.ErrNotFound) {
		return "", err
	}
	return "", fmt.Errorf("camera media password %q is not set and this camera has no saved Windows credential; provision rtc.config.password with rtsp save-camera-password", envName)
}
