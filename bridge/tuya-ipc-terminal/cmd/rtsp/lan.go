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

	"tuya-ipc-terminal/pkg/camerasecrets"
	"tuya-ipc-terminal/pkg/lanstream"
	"tuya-ipc-terminal/pkg/storage"
	"tuya-ipc-terminal/pkg/tuya"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Expose the local LAN 302 media pipeline as a long-running CLI command.
func newLANStartCmd() *cobra.Command {
	return lanStartCmd(true)
}

func lanStartCmd(allowMQTT bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lan-start",
		Short: "Stream a Tuya IPC camera over the local LAN",
		Long:  "Receive media from the paired camera on the local network and publish RTP to MediaMTX.",
		RunE:  runLANStart,
	}
	cmd.Flags().String("camera-ip", "", "camera IPv4 address")
	if allowMQTT {
		cmd.Flags().String("signaling", "lan", "signaling transport: lan (verified native camera path) or mqtt")
	} else {
		cmd.Flags().String("camera-mac", "", "saved camera MAC for Windows preview reconnect discovery")
	}
	cmd.Flags().Int("clarity", 4, "camera clarity: 2 SD, 4 HD, 8 UHD (actual dimensions depend on hardware)")
	cmd.Flags().String("control-address", "127.0.0.1:10001", "local desktop quality control address; empty disables")
	cmd.Flags().Bool("once", false, "perform one bounded stream attempt without reconnecting")
	cmd.Flags().Bool("probe-speaker", false, "diagnose speaker start and stop without sending audio (LAN and --once only)")
	cmd.Flags().String("probe-recordings", "", "query SD recording dates for YYYY-MM (LAN and --once only)")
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
	cmd.Flags().Duration("duration", 250*time.Millisecond, "maximum PTZ movement, 100ms to 2s")
	cmd.Flags().Bool("stop-on-stdin", false, "stop movement when stdin receives data or closes")
	cmd.Flags().String("device-id", "", "Tuya device identifier for Windows credential lookup")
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
	duration, _ := cmd.Flags().GetDuration("duration")
	stopOnStdin, _ := cmd.Flags().GetBool("stop-on-stdin")
	if dpID != "119" {
		return errors.New("PTZ movement requires DP119")
	}
	var released <-chan struct{}
	if stopOnStdin {
		stop := make(chan struct{})
		released = stop
		go func() { var b [1]byte; _, _ = cmd.InOrStdin().Read(b[:]); close(stop) }()
	}
	localKeyEnv, _ := cmd.Flags().GetString("local-key-env")
	deviceID, _ := cmd.Flags().GetString("device-id")
	localKey, err := resolveCameraLocalKey(deviceID, localKeyEnv, camerasecrets.ReadLocalKey)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	session, err := tuya.DialLan302(ctx, net.JoinHostPort(cameraIP, strconv.Itoa(tcpPort)), []byte(localKey))
	if err != nil {
		return err
	}
	defer session.Close()
	return tuya.MovePTZ(ctx, session.SendDPControl, value, duration, released)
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
	signaling, _ := cmd.Flags().GetString("signaling")
	if cmd.Flags().Lookup("signaling") == nil {
		signaling = "lan"
	}
	once, _ := cmd.Flags().GetBool("once")
	var resolveCameraIP func(context.Context, string) (string, error)
	if cmd.Flags().Lookup("camera-mac") != nil {
		mac, _ := cmd.Flags().GetString("camera-mac")
		if mac != "" {
			if once {
				return errors.New("camera MAC discovery is available only when reconnecting")
			}
			var err error
			resolveCameraIP, err = previewCameraResolver(mac)
			if err != nil {
				return err
			}
		}
	}
	probe, _ := cmd.Flags().GetBool("probe-speaker")
	calendar, _ := cmd.Flags().GetString("probe-recordings")
	clarity, _ := cmd.Flags().GetInt("clarity")
	if clarity != 2 && clarity != 4 && clarity != 8 {
		return errors.New("clarity must be 2, 4 or 8")
	}
	if signaling != "mqtt" && signaling != "lan" {
		return errors.New("signaling must be mqtt or lan")
	}
	if probe && (!once || signaling != "lan") {
		return errors.New("the speaker check requires --once and --signaling lan")
	}
	var month time.Time
	if calendar != "" {
		if probe || !once || signaling != "lan" {
			return errors.New("the recording calendar check requires --once and --signaling lan, without another probe")
		}
		var err error
		month, err = time.Parse("2006-01", calendar)
		if err != nil || month.IsZero() || month.Format("2006-01") != calendar {
			return errors.New("set --probe-recordings to a valid YYYY-MM")
		}
	}
	if accountUID == "" {
		accountUID = os.Getenv("MONAI_ACCOUNT_UID")
	}
	if accountUID == "" && signaling == "lan" {
		return errors.New("set --account-uid or MONAI_ACCOUNT_UID")
	}
	localKey, err := resolveCameraLocalKey(deviceID, localKeyEnv, camerasecrets.ReadLocalKey)
	if err != nil {
		return err
	}
	cameraPassword, err := resolveCameraPassword(deviceID, cameraPasswordEnv, camerasecrets.ReadPassword)
	if err != nil {
		return err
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
	config := lanstream.Config{
		CameraIP:        cameraIP,
		ResolveCameraIP: resolveCameraIP,
		TCPPort:         tcpPort,
		DeviceID:        deviceID,
		AccountUID:      accountUID,
		LocalKey:        []byte(localKey),
		CameraPassword:  cameraPassword,
		MotoID:          os.Getenv("MONAI_MOTO_ID"),
		SubDeviceID:     os.Getenv("MONAI_SUB_DEVICE_ID"),
		P2PSkill:        p2pSkill,
		StreamType:      0,
		Clarity:         clarity,
		SpeakerProbe:    probe,
		TokenJSON:       tokenJSON,
		TCPTokenJSON:    tcpTokenJSON,
		LogJSON:         logJSON,
		MediaMTXRTPAddr: mediamtxRTP,
	}
	var days []int
	if calendar != "" {
		config.RecordingMonth = month
		config.RecordingDays = func(result []int) { days = result }
	}
	if signaling == "mqtt" {
		config.NativeMQTT, err = readNativeMQTTCredentials(accountUID)
		if err != nil {
			return err
		}
		if config.NativeMQTT != nil {
			return lanstream.RunMQTT(ctx, config, nil)
		}
		users, err := storageManager.ListUsers()
		if err != nil {
			return err
		}
		cameras, err := storageManager.GetAllCameras()
		if err != nil {
			return err
		}
		session, err := selectCameraSession(deviceID, users, cameras)
		if err != nil {
			return err
		}
		// Authentication/signaling failures return to the operator rather than
		// repeatedly publishing offers under a potentially mismatched account.
		return lanstream.RunMQTT(ctx, config, session)
	}
	if once {
		if probe || calendar != "" {
			limited, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			err := lanstream.Run(limited, config)
			if err != nil {
				return err
			}
			if limited.Err() != nil {
				return limited.Err()
			}
			if probe {
				cmd.Println("Camera acknowledged speaker start and stop. No audio was sent.")
			} else if days != nil {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"month": calendar, "days": days})
			} else {
				return errors.New("camera did not return a recording calendar")
			}
			return nil
		}
		return lanstream.Run(ctx, config)
	}
	controlAddress, _ := cmd.Flags().GetString("control-address")
	if controlAddress != "" {
		return lanstream.RunControlled(ctx, config, controlAddress)
	}
	return lanstream.RunWithReconnect(ctx, config)
}

// Native credentials must come from one authorized Monai session. A partial
// native configuration fails without selecting an unrelated saved web account.
func readNativeMQTTCredentials(accountUID string) (*tuya.MQTTCredentials, error) {
	credentials := &tuya.MQTTCredentials{
		BrokerURL:  os.Getenv("MONAI_MQTT_BROKER_URL"),
		ClientID:   os.Getenv("MONAI_MQTT_CLIENT_ID"),
		Username:   os.Getenv("MONAI_MQTT_USERNAME"),
		Password:   os.Getenv("MONAI_MQTT_PASSWORD"),
		AccountUID: accountUID,
	}
	if credentials.BrokerURL == "" && credentials.ClientID == "" && credentials.Username == "" && credentials.Password == "" {
		return nil, nil
	}
	if err := credentials.Validate(); err != nil {
		return nil, err
	}
	return credentials, nil
}

func selectCameraSession(deviceID string, users []storage.UserSession, cameras []storage.CameraInfo) (*tuya.SessionData, error) {
	key := ""
	for _, camera := range cameras {
		if camera.DeviceID == deviceID {
			if key != "" && key != camera.UserKey {
				return nil, errors.New("camera registry has conflicting account owners")
			}
			key = camera.UserKey
		}
	}
	var selected *tuya.SessionData
	if key == "" {
		return nil, errors.New("camera is not associated with a saved account in .tuya-data/cameras.json")
	}
	for _, user := range users {
		if key != "" && user.UserKey != key {
			continue
		}
		if user.SessionData == nil || user.SessionData.LoginResult == nil {
			continue
		}
		if selected != nil {
			return nil, errors.New("multiple saved sessions match; fix camera account association")
		}
		selected = user.SessionData
	}
	if selected == nil {
		return nil, errors.New("no saved session matches camera; run from the project containing .tuya-data")
	}
	return selected, nil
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
