// [AI-CONTRIBUTION]
// Agent / Persona: Antigravity
// Model: Gemini 3.8 Flash
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Implement Tuya LAN Protocol 32 (IPC_LAN_302) Handshake

package tuya

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"tuya-ipc-terminal/pkg/core"
)

const (
	Prefix55AA uint32 = 0x000055AA
	SuffixAA55 uint32 = 0x0000AA55
	Prefix6699 uint32 = 0x00006699
	Suffix9966 uint32 = 0x00009966

	CmdSessKeyNegStart  uint32 = 0x03
	CmdSessKeyNegResp   uint32 = 0x04
	CmdSessKeyNegFinish uint32 = 0x05
	CmdHeartbeat        uint32 = 0x09
	CmdIPCLan302        uint32 = 0x20
)

type LanCameraClient struct {
	cameraIP   string
	port       int
	deviceID   string
	localKey   []byte
	sessionKey []byte
	seqNo      uint32
	conn       net.Conn
	mu         sync.Mutex
	closed     bool
}

type LanStreamOffer struct {
	Mode              string `json:"mode"`
	StreamType        int    `json:"stream_type"`
	Auth              string `json:"auth"`
	DatachannelEnable bool   `json:"datachannel_enable"`
	Sdp               string `json:"sdp,omitempty"`
}

type LanStreamResponse struct {
	ReturnCode int             `json:"retCode"`
	Data       json.RawMessage `json:"data,omitempty"`
}

func NewLanCameraClient(cameraIP string, port int, deviceID string, localKey string) *LanCameraClient {
	if port <= 0 {
		port = 6668
	}
	return &LanCameraClient{
		cameraIP: cameraIP,
		port:     port,
		deviceID: deviceID,
		localKey: []byte(localKey),
		seqNo:    1,
	}
}

func (c *LanCameraClient) Connect(timeout time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	target := net.JoinHostPort(c.cameraIP, fmt.Sprint(c.port))
	core.Logger.Info().Msgf("[LAN 302] Connecting to camera TCP %s...", target)

	conn, err := net.DialTimeout("tcp", target, timeout)
	if err != nil {
		return fmt.Errorf("failed to connect to camera %s: %w", target, err)
	}
	c.conn = conn
	c.closed = false

	if err := c.negotiateSessionKey(); err != nil {
		c.conn.Close()
		c.conn = nil
		return fmt.Errorf("session key negotiation failed: %w", err)
	}

	core.Logger.Info().Msgf("[LAN 302] Session key successfully negotiated with %s", target)
	return nil
}

func (c *LanCameraClient) negotiateSessionKey() error {
	clientNonce := make([]byte, 16)
	if _, err := rand.Read(clientNonce); err != nil {
		return err
	}

	step1Msg, err := c.pack6699Message(CmdSessKeyNegStart, clientNonce, c.localKey)
	if err != nil {
		return fmt.Errorf("pack step1 failed: %w", err)
	}
	if _, err := c.conn.Write(step1Msg); err != nil {
		return fmt.Errorf("send step1 failed: %w", err)
	}

	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	step2Resp, err := c.read6699Message(c.localKey)
	_ = c.conn.SetReadDeadline(time.Time{})
	if err != nil {
		return fmt.Errorf("read step2 failed: %w", err)
	}
	if step2Resp.Cmd != CmdSessKeyNegResp {
		return fmt.Errorf("unexpected step2 cmd: 0x%X (expected 0x%X)", step2Resp.Cmd, CmdSessKeyNegResp)
	}
	if len(step2Resp.Payload) < 48 {
		return fmt.Errorf("step2 payload too short: %d bytes (expected >= 48)", len(step2Resp.Payload))
	}

	deviceNonce := step2Resp.Payload[:16]
	hmacCheckExpected := computeHMAC(c.localKey, clientNonce)
	if !hmac.Equal(step2Resp.Payload[16:48], hmacCheckExpected) {
		return errors.New("step2 HMAC verification failed")
	}

	step3HMAC := computeHMAC(c.localKey, deviceNonce)
	step3Msg, err := c.pack6699Message(CmdSessKeyNegFinish, step3HMAC, c.localKey)
	if err != nil {
		return fmt.Errorf("pack step3 failed: %w", err)
	}
	if _, err := c.conn.Write(step3Msg); err != nil {
		return fmt.Errorf("send step3 failed: %w", err)
	}

	xorNonce := make([]byte, 16)
	for i := 0; i < 16; i++ {
		xorNonce[i] = clientNonce[i] ^ deviceNonce[i]
	}
	iv := clientNonce[:12]

	block, err := aes.NewCipher(c.localKey)
	if err != nil {
		return err
	}
	aesgcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return err
	}
	encrypted := aesgcm.Seal(nil, iv, xorNonce, nil)
	if len(encrypted) < 16 {
		return errors.New("encrypted session key derivation too short")
	}
	c.sessionKey = encrypted[:16]

	return nil
}

func (c *LanCameraClient) SendIPC302Offer(offer LanStreamOffer) (*TuyaMessage6699, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil || c.closed {
		return nil, errors.New("camera connection not active")
	}

	payloadBytes, err := json.Marshal(offer)
	if err != nil {
		return nil, err
	}

	core.Logger.Info().Msgf("[LAN 302] Dispatching Type 32 request (%d bytes)...", len(payloadBytes))

	packed, err := c.pack6699Message(CmdIPCLan302, payloadBytes, c.sessionKey)
	if err != nil {
		return nil, fmt.Errorf("failed to pack 6699 frame: %w", err)
	}

	if _, err := c.conn.Write(packed); err != nil {
		return nil, fmt.Errorf("failed to send Type 32 frame: %w", err)
	}

	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	resp, err := c.read6699Message(c.sessionKey)
	_ = c.conn.SetReadDeadline(time.Time{})
	if err != nil {
		return nil, fmt.Errorf("failed to read Type 32 response: %w", err)
	}

	if resp.RetCode != 0 {
		return nil, fmt.Errorf("Type 32 response return code non-zero: %d", resp.RetCode)
	}

	core.Logger.Info().Msgf("[LAN 302] Type 32 ACK received with retCode 0 (payload=%d bytes)", len(resp.Payload))
	return resp, nil
}

func (c *LanCameraClient) SendHeartbeat() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil || c.closed {
		return errors.New("not connected")
	}

	packed, err := c.pack6699Message(CmdHeartbeat, []byte{}, c.sessionKey)
	if err != nil {
		return err
	}
	_, err = c.conn.Write(packed)
	return err
}

func (c *LanCameraClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		return err
	}
	return nil
}

type TuyaMessage55AA struct {
	SeqNo   uint32
	Cmd     uint32
	Payload []byte
}

type TuyaMessage6699 struct {
	SeqNo   uint32
	Cmd     uint32
	RetCode uint32
	Payload []byte
}

func (c *LanCameraClient) pack55AAMessage(cmd uint32, payload []byte, hmacKey []byte) []byte {
	seq := c.seqNo
	c.seqNo++

	endLen := 32 + 4 // HMAC-SHA256 (32) + Suffix (4)
	msgLen := uint32(len(payload) + endLen)

	buf := new(bytes.Buffer)
	_ = binary.Write(buf, binary.BigEndian, Prefix55AA)
	_ = binary.Write(buf, binary.BigEndian, seq)
	_ = binary.Write(buf, binary.BigEndian, cmd)
	_ = binary.Write(buf, binary.BigEndian, msgLen)
	buf.Write(payload)

	hmacVal := computeHMAC(hmacKey, buf.Bytes())
	buf.Write(hmacVal)
	_ = binary.Write(buf, binary.BigEndian, SuffixAA55)

	return buf.Bytes()
}

func (c *LanCameraClient) read55AAMessage(hmacKey []byte) (*TuyaMessage55AA, error) {
	header := make([]byte, 16)
	if _, err := io.ReadFull(c.conn, header); err != nil {
		return nil, err
	}

	prefix := binary.BigEndian.Uint32(header[0:4])
	if prefix != Prefix55AA {
		return nil, fmt.Errorf("invalid 55AA prefix: 0x%08X", prefix)
	}

	seq := binary.BigEndian.Uint32(header[4:8])
	cmd := binary.BigEndian.Uint32(header[8:12])
	length := binary.BigEndian.Uint32(header[12:16])

	body := make([]byte, length)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return nil, err
	}

	if length < 36 {
		return nil, errors.New("55AA body too short for HMAC and suffix")
	}

	payload := body[:length-36]
	suffix := binary.BigEndian.Uint32(body[length-4:])
	if suffix != SuffixAA55 {
		return nil, fmt.Errorf("invalid 55AA suffix: 0x%08X", suffix)
	}

	fullWithoutEnd := append(header, payload...)
	expectedHMAC := computeHMAC(hmacKey, fullWithoutEnd)
	if !hmac.Equal(body[length-36:length-4], expectedHMAC) {
		return nil, errors.New("55AA HMAC mismatch")
	}

	return &TuyaMessage55AA{
		SeqNo:   seq,
		Cmd:     cmd,
		Payload: payload,
	}, nil
}

func (c *LanCameraClient) pack6699Message(cmd uint32, payload []byte, sessionKey []byte) ([]byte, error) {
	seq := c.seqNo
	c.seqNo++

	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}

	// In 6699 format:
	// Header: Prefix(4) + unknown(2) + seq(4) + cmd(4) + length(4) = 18 bytes
	// Header format: >IHIII -> Prefix uint32, unknown uint16, seq uint32, cmd uint32, length uint32
	// Length = len(payload) + tag(16) + iv(12)
	msgLen := uint32(len(payload) + 16 + 12)

	headerBuf := new(bytes.Buffer)
	_ = binary.Write(headerBuf, binary.BigEndian, Prefix6699)
	_ = binary.Write(headerBuf, binary.BigEndian, uint16(0))
	_ = binary.Write(headerBuf, binary.BigEndian, seq)
	_ = binary.Write(headerBuf, binary.BigEndian, cmd)
	_ = binary.Write(headerBuf, binary.BigEndian, msgLen)

	headerBytes := headerBuf.Bytes()
	aad := headerBytes[4:] // AAD is header excluding prefix

	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return nil, err
	}
	aesgcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return nil, err
	}

	encryptedWithTag := aesgcm.Seal(nil, iv, payload, aad)

	out := new(bytes.Buffer)
	out.Write(headerBytes)
	out.Write(iv)
	out.Write(encryptedWithTag)
	_ = binary.Write(out, binary.BigEndian, Suffix9966)

	return out.Bytes(), nil
}

func (c *LanCameraClient) read6699Message(sessionKey []byte) (*TuyaMessage6699, error) {
	header := make([]byte, 18)
	if _, err := io.ReadFull(c.conn, header); err != nil {
		return nil, err
	}

	prefix := binary.BigEndian.Uint32(header[0:4])
	if prefix != Prefix6699 {
		return nil, fmt.Errorf("invalid 6699 prefix: 0x%08X", prefix)
	}

	seq := binary.BigEndian.Uint32(header[6:10])
	cmd := binary.BigEndian.Uint32(header[10:14])
	length := binary.BigEndian.Uint32(header[14:18])

	body := make([]byte, length)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return nil, err
	}

	suffixBuf := make([]byte, 4)
	if _, err := io.ReadFull(c.conn, suffixBuf); err != nil {
		return nil, err
	}
	suffix := binary.BigEndian.Uint32(suffixBuf)
	if suffix != Suffix9966 {
		return nil, fmt.Errorf("invalid 6699 suffix: 0x%08X", suffix)
	}

	if length < 28 { // 12 (IV) + 16 (Tag)
		return nil, errors.New("6699 body too short for IV and Tag")
	}

	iv := body[:12]
	ciphertextAndTag := body[12:]
	aad := header[4:]

	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return nil, err
	}
	aesgcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return nil, err
	}

	plaintext, err := aesgcm.Open(nil, iv, ciphertextAndTag, aad)
	if err != nil {
		return nil, fmt.Errorf("6699 GCM decryption failed: %w", err)
	}

	retCode := uint32(0)
	var payload []byte
	if len(plaintext) >= 4 && (len(plaintext) < 5 || plaintext[0] != '{') {
		retCode = binary.BigEndian.Uint32(plaintext[:4])
		payload = plaintext[4:]
	} else {
		payload = plaintext
	}

	return &TuyaMessage6699{
		SeqNo:   seq,
		Cmd:     cmd,
		RetCode: retCode,
		Payload: payload,
	}, nil
}

func computeHMAC(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}
