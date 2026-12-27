//go:build !windows

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Preserve environment provisioning on platforms without WinCred.
package camerasecrets

import "errors"

func ReadPassword(deviceID string) (string, error) { return "", ErrNotFound }
func ReadLocalKey(deviceID string) (string, error) { return "", ErrNotFound }
func SavePassword(deviceID, password string) error {
	return errors.New("camera credential storage requires Windows")
}

func SaveLocalKey(deviceID, key string) error {
	return errors.New("camera credential storage requires Windows")
}
