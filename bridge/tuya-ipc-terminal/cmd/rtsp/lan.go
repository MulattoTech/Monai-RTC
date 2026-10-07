// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package rtsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"tuya-ipc-terminal/pkg/lanstream"
	"tuya-ipc-terminal/pkg/tuya"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Expose the local LAN 302 media pipeline as a long-running CLI command.
func newLANStartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lan-start",
		Short: "Stream a Tuya IPC camera over the local LAN",
		Long:  "Negotiate Tuya LAN Protocol 32, receive AES/KCP media over ICE, and publish RTP to MediaMTX.",
		RunE:  runLANStart,
	}
	cmd.Flags().String("camera-ip", "", "camera IPv4 address")
	cmd.Flags().Int("tcp-port", 6668, "camera LAN signaling TCP port")
	cmd.Flags().String("device-id", "", "Tuya device identifier")
	cmd.Flags().String("account-uid", "", "Tuya account UID (or MONAI_ACCOUNT_UID)")
	cmd.Flags().String("local-key-env", "MONAI_CAMERA_LOCAL_KEY", "environment variable containing the 16-byte local key")
	cmd.Flags().String("camera-password-env", "MONAI_CAMERA_PASSWORD", "environment variable containing this camera's rtc.config password")
	cmd.Flags().Int("p2p-skill", 0, "target camera LAN P2P skill value (required; no inferred default)")
	cmd.Flags().String("mediamtx-rtp", "127.0.0.1:10000", "MediaMTX RTP ingest address")
	_ = cmd.MarkFlagRequired("camera-ip")
	_ = cmd.MarkFlagRequired("device-id")
	return cmd
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Expose an authenticated local DP write for the console PTZ controls.
func newPTZCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ptz",
		Short: "Send a Tuya DP control command over the local camera network",
		RunE:  runPTZ,
	}
	cmd.Flags().String("camera-ip", "", "camera IPv4 address")
	cmd.Flags().Int("tcp-port", 6668, "camera LAN signaling TCP port")
	cmd.Flags().String("dp-id", "119", "data point identifier")
	cmd.Flags().String("value", "", "data point value")
	cmd.Flags().String("local-key-env", "MONAI_CAMERA_LOCAL_KEY", "environment variable containing the 16-byte local key")
	_ = cmd.MarkFlagRequired("camera-ip")
	_ = cmd.MarkFlagRequired("value")
	return cmd
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Authenticate and send one DP control without logging or exposing the local key.
func runPTZ(cmd *cobra.Command, _ []string) error {
	cameraIP, _ := cmd.Flags().GetString("camera-ip")
	tcpPort, _ := cmd.Flags().GetInt("tcp-port")
	dpID, _ := cmd.Flags().GetString("dp-id")
	value, _ := cmd.Flags().GetString("value")
	localKeyEnv, _ := cmd.Flags().GetString("local-key-env")
	localKey := os.Getenv(localKeyEnv)
	if localKey == "" {
		return fmt.Errorf("local key environment variable %q is not set", localKeyEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	session, err := tuya.DialLan302(ctx, net.JoinHostPort(cameraIP, strconv.Itoa(tcpPort)), []byte(localKey))
	if err != nil {
		return err
	}
	defer session.Close()
	if err := session.SendDPControl(ctx, dpID, value); err != nil {
		return err
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Run LAN 302 streaming without placing the local key in process arguments or logs.
func runLANStart(cmd *cobra.Command, _ []string) error {
	cameraIP, _ := cmd.Flags().GetString("camera-ip")
	tcpPort, _ := cmd.Flags().GetInt("tcp-port")
	deviceID, _ := cmd.Flags().GetString("device-id")
	accountUID, _ := cmd.Flags().GetString("account-uid")
	localKeyEnv, _ := cmd.Flags().GetString("local-key-env")
	cameraPasswordEnv, _ := cmd.Flags().GetString("camera-password-env")
	p2pSkill, _ := cmd.Flags().GetInt("p2p-skill")
	mediamtxRTP, _ := cmd.Flags().GetString("mediamtx-rtp")
	if accountUID == "" {
		accountUID = os.Getenv("MONAI_ACCOUNT_UID")
	}
	if accountUID == "" {
		return errors.New("set --account-uid or MONAI_ACCOUNT_UID")
	}
	localKey := os.Getenv(localKeyEnv)
	if localKey == "" {
		return fmt.Errorf("local key environment variable %q is not set", localKeyEnv)
	}
	cameraPassword := os.Getenv(cameraPasswordEnv)
	if cameraPassword == "" {
		return fmt.Errorf("camera media password environment variable %q is not set (rtc.config.password)", cameraPasswordEnv)
	}
	tokenJSON, err := readOptionalJSONEnv("MONAI_LAN_TOKEN_JSON")
	if err != nil {
		return err
	}
	tcpTokenJSON, err := readOptionalJSONEnv("MONAI_LAN_TCP_TOKEN_JSON")
	if err != nil {
		return err
	}
	logJSON, err := readOptionalJSONEnv("MONAI_LAN_LOG_JSON")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return lanstream.RunWithReconnect(ctx, lanstream.Config{
		CameraIP:        cameraIP,
		TCPPort:         tcpPort,
		DeviceID:        deviceID,
		AccountUID:      accountUID,
		LocalKey:        []byte(localKey),
		CameraPassword:  cameraPassword,
		MotoID:          os.Getenv("MONAI_MOTO_ID"),
		SubDeviceID:     os.Getenv("MONAI_SUB_DEVICE_ID"),
		P2PSkill:        p2pSkill,
		StreamType:      0,
		TokenJSON:       tokenJSON,
		TCPTokenJSON:    tcpTokenJSON,
		LogJSON:         logJSON,
		MediaMTXRTPAddr: mediamtxRTP,
	})
}

// readOptionalJSONEnv reads a captured LAN offer value without echoing it to logs or errors.
func readOptionalJSONEnv(name string) (json.RawMessage, error) {
	value := os.Getenv(name)
	if value == "" {
		return nil, nil
	}
	raw := json.RawMessage(value)
	if !json.Valid(raw) {
		return nil, fmt.Errorf("environment variable %q must contain valid JSON", name)
	}
	return raw, nil
}
