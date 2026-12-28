// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Correct native LAN signaling and reliably start camera media.

package tuya

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

const (
	lan35Prefix         uint32 = 0x00006699
	lan35Suffix         uint32 = 0x00009966
	lan35HeaderLen             = 18
	lan35NonceLen              = 12
	lan35MaxPayload            = 1 << 20
	lanCmdSessionStart         = 3
	lanCmdSessionResp          = 4
	lanCmdSessionFinish        = 5
	lanCmdControlNew           = 13
	lanCmdDPQueryNew           = 16
	lanCmdUpdatedps            = 18
	lanCmdLANExtStream         = 64
	lanCommandTimeout          = 8 * time.Second
	lanOfferTimeout            = 20 * time.Second
)

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Represent authenticated Tuya 3.5 LAN frames without retaining secrets.
type lanFrame struct {
	Sequence uint32
	Command  uint32
	Payload  []byte
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Own the authenticated TCP session used for IPC_LAN_302 signaling.
type Lan302Session struct {
	// OnInitialStatus consumes the existing DP_QUERY reply during setup only.
	OnInitialStatus func(json.RawMessage)
	// OnStatus receives status reports while the single IPC reader is running.
	OnStatus          func(json.RawMessage)
	live              *LiveDeviceControls
	offerSessionID    string
	conn              net.Conn
	sessionKey        []byte
	sequence          uint32
	pendingCandidates []json.RawMessage
	sessionMu         sync.RWMutex
	writeMu           sync.Mutex
	closeOnce         sync.Once
	closeErr          error
	requestTimeout    time.Duration
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Represent an answer or trickle-candidate event received over command 32.
type Lan302Event struct {
	Type      string
	Message   json.RawMessage
	SDP       string
	Candidate string
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Supply app identity and SDP fields for the LAN 302 offer envelope.
type Lan302OfferConfig struct {
	AccountUID  string
	DeviceID    string
	SubDeviceID string
	SessionID   string
	TraceID     string
	MotoID      string
	P2PSkill    int
	StreamType  int
	SDP         string
	Token       json.RawMessage
	Log         json.RawMessage
	TCPToken    json.RawMessage
}

type lan302OfferEnvelope struct {
	Header lan302OfferHeader  `json:"header"`
	Msg    lan302OfferMessage `json:"msg"`
}

type lan302OfferHeader struct {
	From          string `json:"from"`
	To            string `json:"to"`
	SubDeviceID   string `json:"sub_dev_id"`
	MotoID        string `json:"moto_id"`
	Path          string `json:"path"`
	Type          string `json:"type"`
	IsPre         int    `json:"is_pre"`
	P2PSkill      int    `json:"p2p_skill"`
	SecurityLevel int    `json:"security_level"`
	SessionID     string `json:"sessionid"`
	TraceID       string `json:"trace_id"`
}

type lan302OfferMessage struct {
	SDP        string          `json:"sdp"`
	StreamType int             `json:"stream_type"`
	Token      json.RawMessage `json:"token"`
	Preconnect bool            `json:"preconnect"`
	Log        json.RawMessage `json:"log,omitempty"`
	TCPToken   json.RawMessage `json:"tcp_token,omitempty"`
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Encode 0x6699 AES-GCM frames with the Tuya 3.5 associated-data header.
func encodeV35Frame(frame lanFrame, key, nonce []byte) ([]byte, error) {
	if len(key) != 16 {
		return nil, errors.New("Tuya 3.5 key must be 16 bytes")
	}
	if len(nonce) != lan35NonceLen {
		return nil, errors.New("Tuya 3.5 GCM nonce must be 12 bytes")
	}
	if len(frame.Payload) > lan35MaxPayload {
		return nil, errors.New("Tuya 3.5 payload exceeds limit")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	sealedLen := lan35NonceLen + len(frame.Payload) + gcm.Overhead()
	packet := make([]byte, lan35HeaderLen, lan35HeaderLen+sealedLen+4)
	binary.BigEndian.PutUint32(packet[0:4], lan35Prefix)
	binary.BigEndian.PutUint16(packet[4:6], 0)
	binary.BigEndian.PutUint32(packet[6:10], frame.Sequence)
	binary.BigEndian.PutUint32(packet[10:14], frame.Command)
	binary.BigEndian.PutUint32(packet[14:18], uint32(sealedLen))
	sealed := gcm.Seal(nil, nonce, frame.Payload, packet[4:lan35HeaderLen])
	packet = append(packet, nonce...)
	packet = append(packet, sealed...)
	packet = binary.BigEndian.AppendUint32(packet, lan35Suffix)
	return packet, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Read and authenticate a complete Tuya 3.5 TCP frame.
func readV35Frame(r io.Reader, key []byte) (lanFrame, error) {
	var frame lanFrame
	if len(key) != 16 {
		return frame, errors.New("Tuya 3.5 key must be 16 bytes")
	}
	header := make([]byte, lan35HeaderLen)
	if _, err := io.ReadFull(r, header); err != nil {
		return frame, err
	}
	if binary.BigEndian.Uint32(header[:4]) != lan35Prefix {
		return frame, errors.New("invalid Tuya 3.5 frame prefix")
	}
	sealedLen := binary.BigEndian.Uint32(header[14:18])
	if sealedLen < lan35NonceLen+16 || sealedLen > lan35MaxPayload+lan35NonceLen+16 {
		return frame, fmt.Errorf("invalid Tuya 3.5 frame length %d", sealedLen)
	}
	body := make([]byte, int(sealedLen)+4)
	if _, err := io.ReadFull(r, body); err != nil {
		return frame, err
	}
	if binary.BigEndian.Uint32(body[len(body)-4:]) != lan35Suffix {
		return frame, errors.New("invalid Tuya 3.5 frame suffix")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return frame, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return frame, err
	}
	plain, err := gcm.Open(nil, body[:lan35NonceLen], body[lan35NonceLen:len(body)-4], header[4:lan35HeaderLen])
	if err != nil {
		return frame, errors.New("Tuya 3.5 frame authentication failed")
	}
	frame.Sequence = binary.BigEndian.Uint32(header[6:10])
	frame.Command = binary.BigEndian.Uint32(header[10:14])
	frame.Payload = plain
	versionHeader := v35VersionHeader()
	if len(frame.Payload) >= len(versionHeader) && string(frame.Payload[:len(versionHeader)]) == string(versionHeader) {
		frame.Payload = frame.Payload[len(versionHeader):]
	}
	return frame, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Write a single complete frame even when the TCP writer is partial.
func writeV35Frame(w io.Writer, frame lanFrame, key []byte) error {
	nonce := make([]byte, lan35NonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	packet, err := encodeV35Frame(frame, key, nonce)
	if err != nil {
		return err
	}
	for len(packet) > 0 {
		written, err := w.Write(packet)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		packet = packet[written:]
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Negotiate a fresh authenticated protocol 3.5 session key over TCP.
func negotiateV35Session(ctx context.Context, conn net.Conn, localKey []byte, random io.Reader) ([]byte, error) {
	if len(localKey) != 16 {
		return nil, errors.New("Tuya local key must be 16 bytes")
	}
	if random == nil {
		random = rand.Reader
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, err
		}
		defer conn.SetDeadline(time.Time{})
	}
	clientNonce := make([]byte, 16)
	if _, err := io.ReadFull(random, clientNonce); err != nil {
		return nil, fmt.Errorf("create LAN session nonce: %w", err)
	}
	if err := writeV35Frame(conn, lanFrame{Sequence: 1, Command: lanCmdSessionStart, Payload: clientNonce}, localKey); err != nil {
		return nil, fmt.Errorf("send LAN session start: %w", err)
	}
	response, err := readV35Frame(conn, localKey)
	if err != nil {
		return nil, fmt.Errorf("read LAN session response: %w", err)
	}
	// Tuya 3.5 devices use a global response counter that is independent of
	// the client's request counter. The authenticated command and nonce HMAC
	// provide the handshake correlation and integrity checks.
	if response.Command != lanCmdSessionResp || len(response.Payload) != 52 {
		return nil, fmt.Errorf("unexpected LAN session response command %d payload length %d", response.Command, len(response.Payload))
	}
	if status := binary.BigEndian.Uint32(response.Payload[:4]); status != 0 {
		return nil, fmt.Errorf("camera rejected LAN session negotiation with status %d", status)
	}
	remoteNonce := response.Payload[4:20]
	mac := hmac.New(sha256.New, localKey)
	_, _ = mac.Write(clientNonce)
	if !hmac.Equal(response.Payload[20:], mac.Sum(nil)) {
		return nil, errors.New("LAN session response nonce authentication failed")
	}
	mac = hmac.New(sha256.New, localKey)
	_, _ = mac.Write(remoteNonce)
	if err := writeV35Frame(conn, lanFrame{Sequence: 2, Command: lanCmdSessionFinish, Payload: mac.Sum(nil)}, localKey); err != nil {
		return nil, fmt.Errorf("send LAN session finish: %w", err)
	}
	return deriveV35SessionKey(localKey, clientNonce, remoteNonce), nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Establish a TCP session and complete the Tuya 3.5 key negotiation.
func DialLan302(ctx context.Context, address string, localKey []byte) (*Lan302Session, error) {
	ctx, cancel := timeoutContext(ctx, lanCommandTimeout)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: lanCommandTimeout}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect to camera LAN signaling endpoint: %w", err)
	}
	sessionKey, err := negotiateV35Session(ctx, conn, localKey, rand.Reader)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Lan302Session{conn: conn, sessionKey: sessionKey, sequence: 3}, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Build the LAN-specific IPC 302 offer envelope around generated SDP.
func BuildLan302Offer(config Lan302OfferConfig) ([]byte, error) {
	if config.AccountUID == "" || config.DeviceID == "" || config.SDP == "" || config.P2PSkill <= 0 {
		return nil, errors.New("LAN 302 offer requires account UID, device ID, SDP, and P2P skill")
	}
	if len(config.Log) != 0 && !json.Valid(config.Log) {
		return nil, errors.New("LAN 302 offer log must be valid JSON")
	}
	if len(config.TCPToken) != 0 && !json.Valid(config.TCPToken) {
		return nil, errors.New("LAN 302 TCP token must be valid JSON")
	}
	if config.SessionID == "" || config.TraceID == "" {
		generatedSession, generatedTrace, err := generateLan302Identifiers(config.DeviceID)
		if err != nil {
			return nil, fmt.Errorf("generate LAN 302 session identifiers: %w", err)
		}
		if config.SessionID == "" {
			config.SessionID = generatedSession
		}
		if config.TraceID == "" {
			config.TraceID = generatedTrace
		}
	}
	if len(config.Token) == 0 {
		config.Token = json.RawMessage(`[]`)
	}
	if !json.Valid(config.Token) {
		return nil, errors.New("LAN 302 offer token must be valid JSON")
	}
	return json.Marshal(lan302OfferEnvelope{
		Header: lan302OfferHeader{
			From: config.AccountUID, To: config.DeviceID, SubDeviceID: config.SubDeviceID, MotoID: config.MotoID, Path: "lan", Type: "offer",
			IsPre: 0, P2PSkill: config.P2PSkill, SecurityLevel: 3,
			SessionID: config.SessionID, TraceID: config.TraceID,
		},
		Msg: lan302OfferMessage{
			SDP: config.SDP, StreamType: config.StreamType, Token: config.Token, Preconnect: true, Log: config.Log,
			TCPToken: config.TCPToken,
		},
	})
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Build a Tuya 3.5 DP control request for local camera controls.
func BuildLanDPControl(dpID string, value any) ([]byte, error) {
	return buildLanDPControls(map[string]any{dpID: value})
}

func buildLanDPControls(points map[string]any) ([]byte, error) {
	if len(points) == 0 {
		return nil, errors.New("at least one DP is required")
	}
	if _, emptyID := points[""]; emptyID {
		return nil, errors.New("DP identifier is required")
	}
	return json.Marshal(struct {
		Protocol int                       `json:"protocol"`
		Type     string                    `json:"t"`
		Data     map[string]map[string]any `json:"data"`
	}{Protocol: 5, Type: "int", Data: map[string]map[string]any{
		"dps": points,
	}})
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Send one Tuya 3.5 DP control command over a fresh local session.
func (s *Lan302Session) SendDPControl(ctx context.Context, dpID string, value any) error {
	payload, err := BuildLanDPControl(dpID, value)
	if err != nil {
		return err
	}
	ctx, cancel := s.timeoutContext(ctx, lanCommandTimeout)
	defer cancel()
	if err := s.writeCommand(ctx, lanCmdControlNew, payload); err != nil {
		return err
	}
	for {
		reply, err := s.readFrame(ctx)
		if err != nil {
			return fmt.Errorf("read camera DP acknowledgement: %w", err)
		}
		// Direction changes also generate asynchronous STATUS frames. These
		// can arrive before the subsequent stop's CONTROL_NEW acknowledgement.
		if reply.Command == lanCmdStatus {
			continue
		}
		if reply.Command != lanCmdControlNew {
			return fmt.Errorf("unexpected DP control response command %d", reply.Command)
		}
		return verifyLanReturnCode(reply.Payload)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Publish a LAN offer and consume an inline or follow-up camera answer.
func (s *Lan302Session) OfferAndAwaitAnswer(ctx context.Context, config Lan302OfferConfig) (json.RawMessage, error) {
	ctx, cancel := s.timeoutContext(ctx, lanOfferTimeout)
	defer cancel()
	payload, err := BuildLan302Offer(config)
	if err != nil {
		return nil, err
	}
	defer clear(payload)
	var offered struct {
		Header lan302OfferHeader `json:"header"`
	}
	if err := json.Unmarshal(payload, &offered); err != nil {
		return nil, err
	}
	s.offerSessionID = offered.Header.SessionID
	if err := s.Prime(ctx); err != nil {
		return nil, err
	}
	ack, err := s.SendIPC302(ctx, payload)
	if err != nil {
		return nil, err
	}
	if !lanEventMatchesSession(ack, s.offerSessionID) {
		ack = nil
	}
	if event, ok, err := decodeInlineLan302Event(ack); err != nil {
		return nil, err
	} else if ok {
		if event.Type == "answer" {
			return append(json.RawMessage(nil), event.Message...), nil
		}
		s.pendingCandidates = append(s.pendingCandidates, append(json.RawMessage(nil), event.Message...))
	}
	for {
		event, err := s.ReadIPC302Event(ctx)
		if err != nil {
			return nil, fmt.Errorf("wait for camera IPC_LAN_302 answer: %w", err)
		}
		switch event.Type {
		case "candidate":
			s.pendingCandidates = append(s.pendingCandidates, append(json.RawMessage(nil), event.Message...))
		case "answer":
			return append(json.RawMessage(nil), event.Message...), nil
		default:
			return nil, fmt.Errorf("unexpected IPC_LAN_302 event type %q", event.Type)
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Recognize answer or candidate events included in the Type 32 ACK payload.
func decodeInlineLan302Event(message []byte) (Lan302Event, bool, error) {
	var header struct {
		Header struct {
			Type string `json:"type"`
		} `json:"header"`
	}
	if !json.Valid(message) || json.Unmarshal(message, &header) != nil {
		return Lan302Event{}, false, nil
	}
	if header.Header.Type != "answer" && header.Header.Type != "candidate" {
		return Lan302Event{}, false, nil
	}
	event, err := DecodeLan302Event(message)
	return event, true, err
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Prime the camera's LAN signaling state with its accepted DP_QUERY command.
func (s *Lan302Session) Prime(ctx context.Context) error {
	query := []byte(`{"data":{"dps":{}}}`)
	reply, err := s.exchange(ctx, lanCmdDPQuery, query)
	if err != nil {
		return fmt.Errorf("prime camera LAN session with DP_QUERY: %w", err)
	}
	if reply.Command != lanCmdDPQuery {
		return fmt.Errorf("unexpected DP_QUERY response command %d", reply.Command)
	}
	response, err := stripLanReturnCode(reply.Payload)
	if err != nil {
		return fmt.Errorf("camera rejected DP_QUERY primer: %w", err)
	}
	if !json.Valid(response) {
		return errors.New("camera DP_QUERY primer response is not valid JSON")
	}
	if s.OnInitialStatus != nil {
		s.OnInitialStatus(response)
	}
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Return buffered trickle candidates received before the command 32 answer.
func (s *Lan302Session) DrainPendingCandidates() []json.RawMessage {
	if s == nil {
		return nil
	}
	candidates := s.pendingCandidates
	s.pendingCandidates = nil
	return candidates
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Generate per-attempt LAN session and trace identifiers.
func generateLan302Identifiers(deviceID string) (string, string, error) {
	random := make([]byte, 20)
	if _, err := io.ReadFull(rand.Reader, random); err != nil {
		return "", "", err
	}
	ms := time.Now().UnixMilli()
	compactUUID := hex.EncodeToString(random[:16])
	uuid := fmt.Sprintf("%s-%s-%s-%s-%s", compactUUID[:8], compactUUID[8:12], compactUUID[12:16], compactUUID[16:20], compactUUID[20:])
	return fmt.Sprintf("%s%d%s", deviceID, time.Now().Unix(), hex.EncodeToString(random[16:])),
		fmt.Sprintf("%s_%s_%d", uuid, deviceID, ms), nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Send one IPC_LAN_302 frame and return its acknowledged payload.
func (s *Lan302Session) SendIPC302(ctx context.Context, payload []byte) ([]byte, error) {
	if s == nil {
		return nil, errors.New("LAN signaling session is closed")
	}
	reply, err := s.exchange(ctx, lanCmdIPC302, payload)
	if err != nil {
		return nil, fmt.Errorf("exchange IPC_LAN_302 frame: %w", err)
	}
	if reply.Command != lanCmdIPC302 {
		return nil, fmt.Errorf("unexpected IPC_LAN_302 response command %d", reply.Command)
	}
	return stripLanReturnCode(reply.Payload)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Send a Tuya heartbeat while the signaling reader continues handling camera events.
func (s *Lan302Session) SendHeartbeat(ctx context.Context, deviceID string) error {
	if s == nil {
		return errors.New("LAN signaling session is closed")
	}
	if deviceID == "" {
		return errors.New("device ID is required for a LAN heartbeat")
	}
	payload, err := json.Marshal(struct {
		GatewayID string `json:"gwId"`
		DeviceID  string `json:"devId"`
	}{GatewayID: deviceID, DeviceID: deviceID})
	if err != nil {
		return err
	}
	return s.writeCommand(ctx, lanCmdHeartbeat, payload)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Receive camera answer or candidate messages on IPC_LAN_302.
func (s *Lan302Session) ReadIPC302(ctx context.Context) ([]byte, error) {
	if s == nil {
		return nil, errors.New("LAN signaling session is closed")
	}
	for {
		frame, err := s.readFrame(ctx)
		if err != nil {
			return nil, err
		}
		if s.live != nil && s.live.accept(frame) {
			continue
		}
		if frame.Command == lanCmdStatus {
			if s.OnStatus != nil {
				if data, err := stripLanReturnCode(frame.Payload); err == nil && len(data) > 0 {
					s.OnStatus(data)
				}
			}
			continue
		}
		if frame.Command == lanCmdHeartbeat {
			continue
		}
		if frame.Command != lanCmdIPC302 {
			return nil, fmt.Errorf("unexpected IPC_LAN_302 message command %d", frame.Command)
		}
		return stripLanReturnCode(frame.Payload)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Decode a command 32 answer or trickle-candidate event for the caller.
func (s *Lan302Session) ReadIPC302Event(ctx context.Context) (Lan302Event, error) {
	for {
		message, err := s.ReadIPC302(ctx)
		if err != nil {
			return Lan302Event{}, err
		}
		if !lanEventMatchesSession(message, s.offerSessionID) {
			continue
		}
		return DecodeLan302Event(message)
	}
}

func lanEventMatchesSession(message []byte, sessionID string) bool {
	var event struct {
		Header struct {
			SessionID string `json:"sessionid"`
		} `json:"header"`
	}
	if json.Unmarshal(message, &event) != nil {
		return true
	} // Decoder reports malformed messages.
	return sessionID == "" || event.Header.SessionID == "" || event.Header.SessionID == sessionID
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Decode LAN events, including the camera's explicit empty end-of-candidates marker.
func DecodeLan302Event(message json.RawMessage) (Lan302Event, error) {
	var event Lan302Event
	if !json.Valid(message) {
		return event, errors.New("camera IPC_LAN_302 event is not valid JSON")
	}
	var envelope struct {
		Header struct {
			Type string `json:"type"`
		} `json:"header"`
		Msg struct {
			SDP       string  `json:"sdp"`
			Candidate *string `json:"candidate"`
		} `json:"msg"`
	}
	if err := json.Unmarshal(message, &envelope); err != nil {
		return event, err
	}
	if envelope.Header.Type != "answer" && envelope.Header.Type != "candidate" {
		return event, fmt.Errorf("unexpected IPC_LAN_302 event type %q", envelope.Header.Type)
	}
	event.Type = envelope.Header.Type
	event.Message = append(json.RawMessage(nil), message...)
	event.SDP = envelope.Msg.SDP
	if envelope.Msg.Candidate != nil {
		event.Candidate = *envelope.Msg.Candidate
	}
	if event.Type == "answer" && event.SDP == "" {
		return Lan302Event{}, errors.New("camera IPC_LAN_302 answer does not contain SDP")
	}
	if event.Type == "candidate" && envelope.Msg.Candidate == nil {
		return Lan302Event{}, errors.New("camera IPC_LAN_302 candidate event does not contain a candidate")
	}
	return event, nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Close the TCP session and erase its derived session key.
func (s *Lan302Session) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		// Close first to release blocked reads and writes. They retain a read lock
		// until frame authentication finishes, so the key remains valid meanwhile.
		if s.conn != nil {
			s.closeErr = s.conn.Close()
		}
		s.sessionMu.Lock()
		for i := range s.sessionKey {
			s.sessionKey[i] = 0
		}
		s.sessionKey = nil
		s.conn = nil
		s.sessionMu.Unlock()
	})
	return s.closeErr
}

const (
	lanCmdDPQuery   = 10 // legacy command; v3.5 remaps this to DP_QUERY_NEW.
	lanCmdIPC302    = 32
	lanCmdStatus    = 8
	lanCmdHeartbeat = 9
)

func v35VersionHeader() []byte {
	header := make([]byte, 15)
	copy(header, "3.5")
	return header
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Send LAN 302 JSON directly inside the authenticated 3.5 frame.
func v35CommandPayload(command uint32, payload []byte) []byte {
	switch command {
	case lanCmdSessionStart, lanCmdSessionResp, lanCmdSessionFinish,
		lanCmdDPQuery, lanCmdDPQueryNew, lanCmdUpdatedps,
		lanCmdHeartbeat, lanCmdLANExtStream, lanCmdIPC302:
		return append([]byte(nil), payload...)
	default:
		header := v35VersionHeader()
		framed := make([]byte, 0, len(header)+len(payload))
		framed = append(framed, header...)
		return append(framed, payload...)
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Exchange a command frame using the negotiated session key.
func (s *Lan302Session) exchange(ctx context.Context, command uint32, payload []byte) (lanFrame, error) {
	var empty lanFrame
	ctx, cancel := s.timeoutContext(ctx, lanCommandTimeout)
	defer cancel()
	if err := s.writeCommand(ctx, command, payload); err != nil {
		return empty, err
	}
	response, err := s.readFrame(ctx)
	if err != nil {
		return empty, err
	}
	// Response sequence numbers are device-global in 3.5 and do not echo the
	// request sequence. This exchange is synchronous, so command context and
	// the authenticated frame identify the response.
	return response, nil
}

func (s *Lan302Session) timeoutContext(ctx context.Context, defaultTimeout time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	if s != nil && s.requestTimeout > 0 {
		defaultTimeout = s.requestTimeout
	}
	return timeoutContext(ctx, defaultTimeout)
}

func timeoutContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, timeout)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Serialize outgoing requests and maintain the client's independent sequence counter.
func (s *Lan302Session) writeCommand(ctx context.Context, command uint32, payload []byte) error {
	if s == nil {
		return errors.New("LAN signaling session is closed")
	}
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	if s.conn == nil || len(s.sessionKey) != 16 {
		return errors.New("LAN signaling session is closed")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := s.conn.SetWriteDeadline(deadline); err != nil {
			return err
		}
		defer s.conn.SetWriteDeadline(time.Time{})
	}
	request := lanFrame{Sequence: s.sequence, Command: command, Payload: v35CommandPayload(command, payload)}
	if err := writeV35Frame(s.conn, request, s.sessionKey); err != nil {
		return err
	}
	s.sequence++
	return nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Keep the session key and connection stable for each authenticated signaling read.
func (s *Lan302Session) readFrame(ctx context.Context) (lanFrame, error) {
	var empty lanFrame
	if s == nil {
		return empty, errors.New("LAN signaling session is closed")
	}
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	if s.conn == nil || len(s.sessionKey) != 16 {
		return empty, errors.New("LAN signaling session is closed")
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := s.conn.SetReadDeadline(deadline); err != nil {
			return empty, err
		}
		defer s.conn.SetReadDeadline(time.Time{})
	}
	return readV35Frame(s.conn, s.sessionKey)
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Validate and remove a Tuya response return code prefix.
func stripLanReturnCode(payload []byte) ([]byte, error) {
	if len(payload) < 4 {
		return nil, errors.New("Tuya LAN response is missing its return code")
	}
	code := binary.BigEndian.Uint32(payload[:4])
	if code != 0 {
		return nil, fmt.Errorf("Tuya LAN command failed with return code %d", code)
	}
	return append([]byte(nil), payload[4:]...), nil
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Check a command response return code without exposing response data.
func verifyLanReturnCode(payload []byte) error {
	_, err := stripLanReturnCode(payload)
	return err
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-06
// Task / Issue: #1
// Objective: Derive the per-connection key from the captured Tuya GCM output slice.
func deriveV35SessionKey(localKey, clientNonce, remoteNonce []byte) []byte {
	xored := make([]byte, 16)
	for i := range xored {
		xored[i] = clientNonce[i] ^ remoteNonce[i]
	}
	block, _ := aes.NewCipher(localKey)
	gcm, _ := cipher.NewGCM(block)
	sealed := gcm.Seal(nil, clientNonce[:lan35NonceLen], xored, nil)
	// The reference helper slices [12:28] from nonce||ciphertext||tag. Go's
	// Seal returns ciphertext||tag without the nonce prefix, so the session key
	// is the first 16 bytes of sealed.
	return append([]byte(nil), sealed[:16]...)
}
