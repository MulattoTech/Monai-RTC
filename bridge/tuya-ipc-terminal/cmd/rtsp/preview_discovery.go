package rtsp

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func previewCameraResolver(mac string) (func(context.Context, string) (string, error), error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("preview camera address discovery requires Windows")
	}
	hardware, err := net.ParseMAC(mac)
	if err != nil || len(hardware) != 6 || hardware[0]&1 != 0 || hardware.String() == "00:00:00:00:00:00" {
		return nil, errors.New("camera MAC must be a unicast Ethernet address")
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	script := filepath.Join(filepath.Dir(executable), "..", "..", "scripts", "find_camera_address.ps1")
	systemRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(systemRoot) {
		return nil, errors.New("Windows system root is unavailable")
	}
	powershell := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	return func(ctx context.Context, current string) (string, error) {
		args := []string{"-NoProfile", "-NonInteractive", "-File", script,
			"-MacAddress", hardware.String(), "-ProbeLocalSubnet", "-RequireReachable", "-PrivateOnly", "-Quiet"}
		if ip := net.ParseIP(current); ip.To4() != nil && ip.IsPrivate() {
			args = append(args, "-CameraIPHint", ip.String())
		}
		cmd := exec.CommandContext(ctx, powershell, args...)
		cmd.WaitDelay = time.Second
		output, err := cmd.Output()
		if err != nil {
			return "", errors.New("the saved camera could not be located")
		}
		return strings.TrimSpace(string(output)), nil
	}, nil
}
