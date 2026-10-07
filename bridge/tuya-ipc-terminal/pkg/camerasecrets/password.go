// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Keep reusable camera authentication in the Windows user credential vault.
package camerasecrets

import (
	"errors"
	"strings"
)

var ErrNotFound = errors.New("camera password is not provisioned in this Windows user's credential store")

func targetName(deviceID string) (string, error) {
	if len(deviceID) == 0 || len(deviceID) > 128 || strings.ContainsAny(deviceID, "\x00/\\*?") {
		return "", errors.New("invalid camera identifier for credential storage")
	}
	return "Monai-RTC/Camera/" + deviceID, nil
}

func validatePassword(password string) error {
	if len(password) == 0 || len(password) > 63 {
		return errors.New("camera media password must contain 1 to 63 bytes")
	}
	return nil
}
