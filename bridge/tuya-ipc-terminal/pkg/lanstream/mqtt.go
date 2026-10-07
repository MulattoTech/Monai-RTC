// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1, #2
// Objective: Negotiate MQTT signaling and start authenticated native LAN video.
package lanstream

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/pion/ice/v4"
	"golang.org/x/net/publicsuffix"
	"tuya-ipc-terminal/pkg/lanmedia"
	"tuya-ipc-terminal/pkg/tuya"
)

type sessionTransport struct{ ctx context.Context }

func (t sessionTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return http.DefaultTransport.RoundTrip(r.WithContext(t.ctx))
}

// MQTT uses the saved account's broker credentials. A provisioned moto ID can
// select SDK signaling even when the generic web camera-config API is unavailable.
// No account identifier, cookie, SDP, or broker password is written to logs.
func RunMQTT(ctx context.Context, config Config, session *tuya.SessionData) error {
	if config.DeviceID == "" || config.P2PSkill <= 0 {
		return errors.New("device ID and target P2P skill are required")
	}
	if len(config.LocalKey) != 16 {
		return errors.New("native media startup requires the camera's 16-byte local key")
	}
	if config.CameraPassword == "" || len(config.CameraPassword) > 63 {
		return errors.New("native media startup requires a target camera password from rtc.config, at most 63 bytes")
	}
	if ip := net.ParseIP(config.CameraIP); ip == nil || ip.To4() == nil {
		return errors.New("camera-ip must be a valid IPv4 address")
	}
	credentials, motoID, err := resolveMQTTSession(ctx, config, session)
	if err != nil {
		return err
	}
	config.MotoID = motoID
	log.Print("MQTT configuration ready; binding direct LAN media endpoint")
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
	broker, err := tuya.NewNativeMqttClientContext(ctx, credentials)
	if err != nil {
		return errors.New("MQTT broker connection failed")
	}
	defer broker.Stop()
	if err := broker.Connected.Wait(); err != nil {
		return errors.New("MQTT answer subscription failed")
	}
	log.Print("MQTT connected and answer topic subscribed")
	camera := tuya.NewMqttCameraClient(broker, &tuya.Device{DeviceId: config.DeviceID}, &tuya.WebRTCConfig{MotoId: config.MotoID})
	answers := make(chan string, 1)
	candidates := make(chan string, 64)
	failures := make(chan error, 1)
	fail := func(err error) {
		select {
		case failures <- err:
		default:
		}
	}
	camera.HandleAnswer = func(answer tuya.AnswerFrame) {
		select {
		case answers <- answer.Sdp:
		default:
		}
	}
	camera.HandleCandidate = func(candidate tuya.CandidateFrame) {
		select {
		case candidates <- candidate.Candidate:
		default:
			fail(errors.New("camera candidate queue overflow"))
		}
	}
	camera.HandleDisconnect = func() { fail(errors.New("camera disconnected MQTT signaling")) }
	camera.HandleError = func(error) { fail(errors.New("invalid camera MQTT signaling frame")) }
	broker.AddCameraClient(camera.SessionId, camera)
	defer broker.RemoveCameraClient(camera.SessionId)
	offer := buildLANOfferConfig(config, endpoint, stunResponder.URL())
	// The target SDK advertises tuya/AES-KCP 3, unlike the legacy IMM 330 path.
	offer.SDP = strings.ReplaceAll(strings.ReplaceAll(offer.SDP, " imm 6001", " tuya 6001"), "AES/KCP 330", "AES/KCP 3")
	if err := camera.SendLANOffer(offer); err != nil {
		return err
	}
	defer camera.SendDisconnect()
	for _, line := range strings.Split(offer.SDP, "\r\n") {
		if strings.HasPrefix(line, "a=candidate:") {
			if err := camera.SendCandidate(line); err != nil {
				return err
			}
		}
	}
	log.Print("MQTT offer and local host candidates published; awaiting camera answer")
	answerCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var answer string
	select {
	case answer = <-answers:
	case err := <-failures:
		return err
	case err := <-broker.Disconnected:
		return err
	case <-answerCtx.Done():
		return fmt.Errorf("MQTT camera answer not received: %w; verify Monai account authorization and moto ID", answerCtx.Err())
	}
	filtered, err := cameraLANAnswer(answer, config.CameraIP)
	if err != nil {
		return err
	}
	if err := endpoint.SetRemoteSDP(filtered); err != nil {
		return err
	}
	mediaKey, err := lanmedia.ExtractSDPAESKey(answer)
	if err != nil {
		return err
	}
	defer clear(mediaKey)
	log.Print("MQTT camera answer received; establishing direct LAN ICE")
	mediaCtx, stop := context.WithCancel(ctx)
	defer stop()
	workerDone := make(chan struct{})
	defer func() { stop(); <-workerDone }()
	go func() {
		defer close(workerDone)
		for {
			select {
			case candidate := <-candidates:
				allowed, err := cameraLANMediaCandidate(candidate, config.CameraIP)
				if err != nil {
					fail(errors.New("invalid remote camera candidate"))
					stop()
					return
				}
				if !allowed {
					continue
				}
				if err := endpoint.AddRemoteCandidate(candidate); err != nil {
					fail(errors.New("invalid remote camera candidate"))
					stop()
					return
				}
			case <-mediaCtx.Done():
				return
			case err := <-broker.Disconnected:
				fail(err)
				stop()
				return
			}
		}
	}()
	iceCtx, cancelICE := context.WithTimeout(mediaCtx, 15*time.Second)
	conn, err := endpoint.Dial(iceCtx)
	cancelICE()
	if err != nil {
		return err
	}
	defer conn.Close()
	if config.MediaMTXRTPAddr == "" {
		config.MediaMTXRTPAddr = "127.0.0.1:10000"
	}
	media, err := lanmedia.NewRTPMediaPublisher(config.MediaMTXRTPAddr, config.MediaMTXRTPAddr)
	if err != nil {
		return err
	}
	defer media.Close()
	serveErr, stopMedia := startMediaWorker(mediaCtx, conn, func(ctx context.Context) error {
		return media.ServeICEConnWithStartup(ctx, conn, mediaKey, lanmedia.MediaStartConfig{
			CameraPassword: config.CameraPassword, LocalKey: config.LocalKey, Clarity: config.Clarity,
		})
	})
	defer stopMedia()
	log.Print("Direct LAN ICE established; authenticating and starting camera media")
	started := time.Now()
	watchdog := time.NewTicker(mediaWatchdogInterval)
	defer watchdog.Stop()
	for {
		select {
		case err := <-serveErr:
			return err
		case err := <-failures:
			return err
		case <-ctx.Done():
			return nil
		case <-watchdog.C:
			if mediaHasStalled(media.Stats(), started, time.Now(), stallTimeoutForClarity(config.Clarity)) {
				return errors.New("camera media stalled after MQTT signaling")
			}
		}
	}
}

func cameraLANMediaCandidate(raw, cameraIP string) (bool, error) {
	if strings.TrimSpace(raw) == "" {
		return true, nil
	}
	candidate, err := ice.UnmarshalCandidate(strings.TrimPrefix(strings.TrimSpace(raw), "a="))
	if err != nil {
		return false, errors.New("invalid camera ICE candidate")
	}
	return candidate.Type() == ice.CandidateTypeHost && candidate.NetworkType() == ice.NetworkTypeUDP4 && candidate.Component() == 1 && net.ParseIP(candidate.Address()).Equal(net.ParseIP(cameraIP)), nil
}

func cameraLANAnswer(answer, cameraIP string) (string, error) {
	var filtered []string
	for _, line := range strings.Split(strings.ReplaceAll(answer, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "a=candidate:") {
			allowed, err := cameraLANMediaCandidate(line, cameraIP)
			if err != nil {
				return "", err
			}
			if !allowed {
				continue
			}
		}
		filtered = append(filtered, line)
	}
	return strings.Join(filtered, "\r\n"), nil
}

// resolveMQTTSession uses an explicitly provisioned native session without
// falling back to a web account when that configuration is incomplete.
func resolveMQTTSession(ctx context.Context, config Config, session *tuya.SessionData) (tuya.MQTTCredentials, string, error) {
	if config.NativeMQTT != nil {
		if err := config.NativeMQTT.Validate(); err != nil {
			return tuya.MQTTCredentials{}, "", err
		}
		if config.MotoID == "" {
			return tuya.MQTTCredentials{}, "", errors.New("native MQTT session requires the target moto ID")
		}
		return *config.NativeMQTT, config.MotoID, nil
	}
	if session == nil || session.LoginResult == nil || session.ServerHost == "" || session.LoginResult.Domain.MobileMqttsUrl == "" {
		return tuya.MQTTCredentials{}, "", errors.New("MQTT signaling requires a saved authenticated user session or complete native MQTT credentials")
	}
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return tuya.MQTTCredentials{}, "", err
	}
	serverURL, err := url.Parse("https://" + session.ServerHost)
	if err != nil || serverURL.Hostname() == "" {
		return tuya.MQTTCredentials{}, "", errors.New("invalid saved session server host")
	}
	for _, cookie := range session.Cookies {
		if cookie == nil {
			continue
		}
		jar.SetCookies(serverURL, []*http.Cookie{{Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path, Expires: cookie.Expires, Secure: cookie.Secure, HttpOnly: cookie.HttpOnly}})
	}
	client := &http.Client{Timeout: 15 * time.Second, Jar: jar, Transport: sessionTransport{ctx}}
	mqttConfig, err := tuya.GetMQTTConfig(client, session.ServerHost)
	if err != nil {
		return tuya.MQTTCredentials{}, "", errors.New("saved session could not obtain MQTT credentials; refresh the matching Monai account session")
	}
	if mqttConfig.Result.Msid == "" || mqttConfig.Result.Password == "" {
		return tuya.MQTTCredentials{}, "", errors.New("server returned incomplete MQTT credentials")
	}
	if config.MotoID == "" {
		webConfig, err := tuya.GetWebRTCConfig(client, session.ServerHost, config.DeviceID)
		if err != nil {
			return tuya.MQTTCredentials{}, "", errors.New("saved account cannot obtain this camera's signaling configuration; use the matching Monai session or provision MONAI_MOTO_ID")
		}
		config.MotoID = webConfig.Result.MotoId
	}
	if config.MotoID == "" {
		return tuya.MQTTCredentials{}, "", errors.New("camera signaling moto ID is missing")
	}
	username := "web_" + mqttConfig.Result.Msid
	// This adapter sends native SDK offers. Keep the issued web transport login,
	// but route answers to the authenticated native account rather than its web
	// session ID or the separate numeric Monai account identifier.
	credentials := tuya.MQTTCredentials{BrokerURL: "wss://" + session.LoginResult.Domain.MobileMqttsUrl + "/mqtt", ClientID: username, Username: username, Password: mqttConfig.Result.Password, AccountUID: session.LoginResult.Uid}
	return credentials, config.MotoID, credentials.Validate()
}
