// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Read and explicitly provision camera passwords through WinCred.
package camerasecrets

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const credentialGeneric = 1

var (
	advapi    = windows.NewLazySystemDLL("advapi32.dll")
	credRead  = advapi.NewProc("CredReadW")
	credWrite = advapi.NewProc("CredWriteW")
	credFree  = advapi.NewProc("CredFree")
)

type credential struct {
	Flags, Type             uint32
	TargetName, Comment     *uint16
	LastWritten             windows.Filetime
	BlobSize                uint32
	Blob                    *byte
	Persist, AttributeCount uint32
	Attributes              unsafe.Pointer
	TargetAlias, UserName   *uint16
}

func ReadPassword(deviceID string) (string, error) {
	return readCredential(passwordPrefix, deviceID, validatePassword)
}

func ReadLocalKey(deviceID string) (string, error) {
	return readCredential(localKeyPrefix, deviceID, ValidateLocalKey)
}

func readCredential(prefix, deviceID string, validate func(string) error) (string, error) {
	target, err := targetName(prefix, deviceID)
	if err != nil {
		return "", err
	}
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", errors.New("invalid credential target")
	}
	var saved *credential
	ok, _, callErr := credRead.Call(uintptr(unsafe.Pointer(name)), credentialGeneric, 0, uintptr(unsafe.Pointer(&saved)))
	runtime.KeepAlive(name)
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("read Windows camera credential: %w", callErr)
	}
	defer credFree.Call(uintptr(unsafe.Pointer(saved)))
	if saved == nil || saved.Blob == nil || saved.BlobSize == 0 || saved.BlobSize > 63 {
		return "", errors.New("stored camera credential has an invalid size")
	}
	blob := unsafe.Slice(saved.Blob, int(saved.BlobSize))
	value := string(blob)
	clear(blob)
	if err := validate(value); err != nil {
		return "", err
	}
	return value, nil
}

// SavePassword is called only by the explicit provisioning command. The vault
// entry persists for this Windows user on this computer, not other accounts.
func SavePassword(deviceID, password string) error {
	return saveCredential(passwordPrefix, deviceID, password, validatePassword)
}

func SaveLocalKey(deviceID, key string) error {
	return saveCredential(localKeyPrefix, deviceID, key, ValidateLocalKey)
}

func saveCredential(prefix, deviceID, value string, validate func(string) error) error {
	target, err := targetName(prefix, deviceID)
	if err != nil {
		return err
	}
	if err := validate(value); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return errors.New("invalid credential target")
	}
	user, _ := windows.UTF16PtrFromString(deviceID)
	blob := []byte(value)
	defer clear(blob)
	saved := credential{Type: credentialGeneric, TargetName: name, BlobSize: uint32(len(blob)), Blob: &blob[0], Persist: 2, UserName: user}
	ok, _, callErr := credWrite.Call(uintptr(unsafe.Pointer(&saved)), 0)
	runtime.KeepAlive(saved)
	runtime.KeepAlive(blob)
	if ok == 0 {
		return fmt.Errorf("save Windows camera credential: %w", callErr)
	}
	return nil
}
