// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package lanstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	"tuya-ipc-terminal/pkg/lanmedia"
	"tuya-ipc-terminal/pkg/tuya"
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Separate initial media startup grace from active stream stall detection.
const (
	mediaStallTimeout     = 750 * time.Millisecond
	mediaStartupTimeout   = 5 * time.Second
	mediaWatchdogInterval = 100 * time.Millisecond
)

func stallTimeoutForClarity(clarity int) time.Duration {
	// UHD keyframes/retransmission bursts can exceed the SD/HD watchdog budget.
	if clarity == 8 {
		return 3 * time.Second
	}
	return mediaStallTimeout
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Supply the inputs for an end-to-end local Tuya IPC stream.
type Config struct {
	settings          *cameraSettings
	nextAddressLookup time.Time
	CameraIP          string
	ResolveCameraIP   func(context.Context, string) (string, error)
	TCPPort           int
	DeviceID          string
	AccountUID        string
	LocalKey          []byte
	CameraPassword    string
	NativeMQTT        *tuya.MQTTCredentials
	MotoID            string
	SubDeviceID       string
	P2PSkill          int
	StreamType        int
	Clarity           int
	SpeakerProbe      bool
	RecordingMonth    time.Time
	RecordingDays     func([]int)
	TokenJSON         json.RawMessage
	TCPTokenJSON      json.RawMessage
	LogJSON           json.RawMessage
	MediaMTXRTPAddr   string
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Negotiate LAN 302, select the direct ICE path, decode IMM media, and publish RTP.
func Run(ctx context.Context, config Config) error {
	return run(ctx, config, nil)
}

func run(ctx context.Context, config Config, markStable func()) error {
	if err := config.validate(); err != nil {
		return err
	}
	if config.TCPPort == 0 {
		config.TCPPort = 6668
	}
	if config.MediaMTXRTPAddr == "" {
		config.MediaMTXRTPAddr = "127.0.0.1:10000"
	}

	endpoint, err := lanmedia.NewEndpoint(config.CameraIP)
	if err != nil {
		return err
	}
	defer endpoint.Close()
	stunResponder, err := lanmedia.StartLocalSTUNResponder(endpoint.LocalIP(), net.ParseIP(config.CameraIP))
	if err != nil {
		return err
	}
	defer stunResponder.Close()
	mediaBridge, err := lanmedia.NewRTPMediaPublisher(config.MediaMTXRTPAddr, config.MediaMTXRTPAddr)
	if err != nil {
		return fmt.Errorf("create MediaMTX publisher: %w", err)
	}
	defer mediaBridge.Close()
	defer func() { log.Printf("LAN media final counters: %+v", mediaBridge.Stats()) }()

	session, err := tuya.DialLan302(ctx, net.JoinHostPort(config.CameraIP, strconv.Itoa(config.TCPPort)), config.LocalKey)
	if err != nil {
		return err
	}
	defer session.Close()
	if config.settings != nil {
		session.OnInitialStatus = config.settings.update
		defer config.settings.bind(nil)
	}
	// Close the signaling socket on cancellation to release a blocked answer/candidate read.
	stopClose := make(chan struct{})
	defer close(stopClose)
	go func() {
		select {
		case <-ctx.Done():
			_ = session.Close()
		case <-stopClose:
		}
	}()
	log.Print("LAN TCP authenticated; sending camera offer")
	answerRaw, err := session.OfferAndAwaitAnswer(ctx, buildLANOfferConfig(config, endpoint, stunResponder.URL()))
	if err != nil {
		return fmt.Errorf("%w (LAN STUN stats: %+v)", err, stunResponder.Stats())
	}
	answer, err := tuya.DecodeLan302Event(answerRaw)
	if err != nil {
		return fmt.Errorf("decode camera LAN answer: %w", err)
	}
	if err := endpoint.SetRemoteSDP(answer.SDP); err != nil {
		return err
	}
	log.Print("LAN camera answer received; establishing direct ICE")
	for _, raw := range session.DrainPendingCandidates() {
		event, err := tuya.DecodeLan302Event(raw)
		if err != nil {
			return err
		}
		if err := endpoint.AddRemoteCandidate(event.Candidate); err != nil {
			return err
		}
	}
	mediaKey := endpoint.MediaKey()
	defer clear(mediaKey)
	if len(mediaKey) != 16 {
		return errors.New("generated LAN media key is not AES-128")
	}

	// Keep the IPC reader as the only reader of the paired LAN connection.
	var controls *tuya.LiveDeviceControls
	if config.settings != nil {
		lifetime, cancel := context.WithCancel(ctx)
		defer cancel()
		controls = session.LiveControls(lifetime)
		session.OnStatus = func(raw json.RawMessage) {
			config.settings.mergeStatus(controls, raw)
		}
	}
	readErr := make(chan error, 1)
	go func() {
		for {
			event, err := session.ReadIPC302Event(ctx)
			if err != nil {
				readErr <- err
				return
			}
			if event.Type == "candidate" {
				if err := endpoint.AddRemoteCandidate(event.Candidate); err != nil {
					readErr <- err
					return
				}
			}
		}
	}()
	iceConn, err := endpoint.Dial(ctx)
	if err != nil {
		select {
		case readErr := <-readErr:
			return fmt.Errorf("camera signaling ended while establishing ICE: %w", readErr)
		default:
		}
		return err
	}
	defer iceConn.Close()
	log.Print("Direct LAN ICE established; authenticating and starting camera media")
	var bindCalendar func(lanmedia.RecordingCalendar)
	if config.settings != nil {
		bindCalendar = config.settings.bindCalendar
	}
	serveErr, stopMedia := startMediaWorker(ctx, iceConn, func(mediaCtx context.Context) error {
		return mediaBridge.ServeICEConnWithStartup(mediaCtx, iceConn, mediaKey, lanmedia.MediaStartConfig{
			CameraPassword: config.CameraPassword, LocalKey: config.LocalKey, Clarity: config.Clarity,
			SpeakerProbe:   config.SpeakerProbe,
			RecordingMonth: config.RecordingMonth, RecordingDays: config.RecordingDays,
			BindCalendar: bindCalendar,
		})
	})
	// This defer runs before clear(mediaKey), closing and joining every media
	// reader/sender before its session key or publisher can be released.
	defer stopMedia()
	if controls != nil {
		config.settings.bind(controls)
	}
	mediaStarted := time.Now()
	heartbeatTicker := time.NewTicker(5 * time.Second)
	defer heartbeatTicker.Stop()
	mediaWatchdog := time.NewTicker(mediaWatchdogInterval)
	defer mediaWatchdog.Stop()
	var videoSince time.Time
	for {
		select {
		case err := <-serveErr:
			return err
		case err := <-readErr:
			return fmt.Errorf("camera signaling stopped during media: %w", err)
		case <-ctx.Done():
			return nil
		case now := <-heartbeatTicker.C:
			if controls != nil && controls.ReplyOverdue(now) {
				return errors.New("camera control reply did not arrive; reconnecting without replay")
			}
			log.Printf("LAN media counters: %+v", mediaBridge.Stats())
			if err := session.SendHeartbeat(ctx, config.DeviceID); err != nil {
				return fmt.Errorf("send camera heartbeat: %w", err)
			}
		case now := <-mediaWatchdog.C:
			stats := mediaBridge.Stats()
			if mediaHasStalled(stats, mediaStarted, now, stallTimeoutForClarity(config.Clarity)) {
				return fmt.Errorf("camera media stream stalled for more than %s", stallTimeoutForClarity(config.Clarity))
			}
			if markStable != nil && stats.VideoRTPPacket != 0 {
				if videoSince.IsZero() {
					videoSince = now
				}
				if stats.LastVideoPacketAt.Sub(videoSince) >= 5*time.Second {
					markStable()
					markStable = nil
				}
			}
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Synchronize receiver shutdown with session-key lifetime.
func startMediaWorker(ctx context.Context, conn net.Conn, serve func(context.Context) error) (<-chan error, func()) {
	mediaCtx, cancel := context.WithCancel(ctx)
	errs := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		errs <- serve(mediaCtx)
	}()
	return errs, func() {
		cancel()
		_ = conn.Close()
		<-done
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Include the LAN-local STUN responder in the camera's Type32 offer.
func buildLANOfferConfig(config Config, endpoint *lanmedia.Endpoint, stunURL string) tuya.Lan302OfferConfig {
	token := config.TokenJSON
	if len(token) == 0 {
		token, _ = json.Marshal([]tuya.ICEServer{{Urls: stunURL}})
	}
	return tuya.Lan302OfferConfig{
		AccountUID:  config.AccountUID,
		DeviceID:    config.DeviceID,
		MotoID:      config.MotoID,
		SubDeviceID: config.SubDeviceID,
		P2PSkill:    config.P2PSkill,
		StreamType:  config.StreamType,
		SDP:         endpoint.LocalSDP(),
		Token:       token,
		TCPToken:    config.TCPTokenJSON,
		Log:         config.LogJSON,
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Restart failed LAN stream attempts until the owner cancels the service context.
func RunWithReconnect(ctx context.Context, config Config) error {
	return runWithReconnect(ctx, &config, run)
}

func runWithReconnect(ctx context.Context, config *Config, attempt func(context.Context, Config, func()) error) error {
	if err := config.validate(); err != nil {
		return err
	}
	initial, maximum := reconnectBackoff()
	failedStarts := 0
	return retryUntilCancelled(ctx, initial, maximum, func() (bool, error) {
		stable := false
		err := attempt(ctx, *config, func() { stable = true })
		if stable {
			failedStarts = 0
		} else if failedStarts < 3 {
			failedStarts++
		}
		return stable, err
	}, func(err error, delay time.Duration) {
		if config.ResolveCameraIP != nil && failedStarts == 3 && !time.Now().Before(config.nextAddressLookup) {
			lookup, stop := context.WithTimeout(ctx, 13*time.Second)
			address, lookupErr := config.ResolveCameraIP(lookup, config.CameraIP)
			stop()
			config.nextAddressLookup = time.Now().Add(30 * time.Second)
			if ctx.Err() == nil && lookupErr == nil {
				ip := net.ParseIP(address)
				if ip.To4() != nil && ip.IsPrivate() && ip.String() != config.CameraIP {
					config.CameraIP = ip.String()
					log.Print("The saved camera moved to a new LAN address; reconnecting")
				}
			}
		}
		log.Printf("LAN camera stream stopped: %v; retrying in %s", err, delay)
	})
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Start quickly after a live session, then slow down repeated failures.
func reconnectBackoff() (time.Duration, time.Duration) {
	return 250 * time.Millisecond, 8 * time.Second
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Apply bounded exponential backoff and allow cancellation during recovery.
func retryUntilCancelled(ctx context.Context, initial, maximum time.Duration, attempt func() (bool, error), onFailure func(error, time.Duration)) error {
	if initial <= 0 || maximum < initial {
		return errors.New("retry backoff must have a positive initial delay and maximum at least as large")
	}
	if attempt == nil {
		return errors.New("retry attempt function is required")
	}
	delay := initial
	for {
		if ctx.Err() != nil {
			return nil
		}
		stable, err := attempt()
		if ctx.Err() != nil || err == nil {
			return nil
		}
		if stable {
			delay = initial
		}
		if onFailure != nil {
			onFailure(err, delay)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		if delay >= maximum-delay {
			delay = maximum
		} else {
			delay *= 2
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Detect a stream that has yet to deliver video or has stopped delivering video.
func mediaHasStalled(stats lanmedia.UDPStats, started, now time.Time, timeout time.Duration) bool {
	if stats.VideoRTPPacket == 0 {
		return now.Sub(started) > mediaStartupTimeout
	}
	return now.Sub(stats.LastVideoPacketAt) > timeout
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Reject incomplete LAN runtime configuration before opening sockets.
func (config Config) validate() error {
	if net.ParseIP(config.CameraIP) == nil || net.ParseIP(config.CameraIP).To4() == nil {
		return errors.New("camera-ip must be a valid IPv4 address")
	}
	if config.DeviceID == "" || config.AccountUID == "" {
		return errors.New("device-id and account-uid are required")
	}
	if len(config.LocalKey) != 16 {
		return errors.New("local key must contain exactly 16 bytes")
	}
	if config.TCPPort < 0 || config.TCPPort > 65535 {
		return errors.New("TCP port must be between 1 and 65535")
	}
	if config.P2PSkill <= 0 {
		return errors.New("target camera P2P skill is required")
	}
	if config.CameraPassword == "" || len(config.CameraPassword) > 63 {
		return errors.New("camera media password from rtc.config is required and must be at most 63 bytes")
	}
	for name, raw := range map[string]json.RawMessage{
		"LAN token":     config.TokenJSON,
		"LAN tcp_token": config.TCPTokenJSON,
		"LAN log":       config.LogJSON,
	} {
		if len(raw) != 0 && !json.Valid(raw) {
			return fmt.Errorf("%s must contain valid JSON", name)
		}
	}
	return nil
}
