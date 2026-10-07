// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Provision camera passwords without secrets in arguments or files.
package rtsp

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"tuya-ipc-terminal/pkg/camerasecrets"
)

func newSaveCameraPasswordCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "save-camera-password", Short: "Save a camera password from the environment to this Windows user's credential store"}
	cmd.Flags().String("device-id", "", "camera identifier")
	cmd.Flags().String("camera-password-env", "MONAI_CAMERA_PASSWORD", "environment variable containing this camera's RTC password")
	_ = cmd.MarkFlagRequired("device-id")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		deviceID, _ := cmd.Flags().GetString("device-id")
		name, _ := cmd.Flags().GetString("camera-password-env")
		if err := camerasecrets.SavePassword(deviceID, os.Getenv(name)); err != nil {
			return err
		}
		cmd.Println("Camera password saved in the current Windows user's credential store.")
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
