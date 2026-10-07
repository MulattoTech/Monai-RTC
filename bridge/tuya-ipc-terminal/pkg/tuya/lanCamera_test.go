// [AI-CONTRIBUTION]
// Agent / Persona: Antigravity
// Model: Gemini 3.8 Flash
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Unit and integration tests for Tuya LAN Protocol 32 client

package tuya

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"net"
	"os"
	"testing"
	"time"
)

func TestPackUnpack6699Message(t *testing.T) {
	key := make([]byte, 16)
	_, _ = rand.Read(key)

	client := NewLanCameraClient("127.0.0.1", 6668, "testdevice", string(key))
	payload := []byte(`{"mode":"webrtc","stream_type":0}`)

	packed, err := client.pack6699Message(CmdIPCLan302, payload, key)
	if err != nil {
		t.Fatalf("pack6699Message failed: %v", err)
	}

	if len(packed) < 18+12+16+4 {
		t.Fatalf("packed frame too short: %d bytes", len(packed))
	}

	prefix := binary.BigEndian.Uint32(packed[0:4])
	if prefix != Prefix6699 {
		t.Fatalf("invalid prefix: 0x%08X", prefix)
	}

	suffix := binary.BigEndian.Uint32(packed[len(packed)-4:])
	if suffix != Suffix9966 {
		t.Fatalf("invalid suffix: 0x%08X", suffix)
	}
}

func TestPack55AAMessage(t *testing.T) {
	key := []byte("0123456789abcdef")
	client := NewLanCameraClient("127.0.0.1", 6668, "testdevice", string(key))
	payload := []byte("0123456789abcdef")

	packed := client.pack55AAMessage(CmdSessKeyNegStart, payload, key)
	if len(packed) < 16+len(payload)+32+4 {
		t.Fatalf("packed 55AA message too short: %d bytes", len(packed))
	}

	prefix := binary.BigEndian.Uint32(packed[0:4])
	if prefix != Prefix55AA {
		t.Fatalf("invalid 55AA prefix: 0x%08X", prefix)
	}

	suffix := binary.BigEndian.Uint32(packed[len(packed)-4:])
	if suffix != SuffixAA55 {
		t.Fatalf("invalid 55AA suffix: 0x%08X", suffix)
	}
}

func TestMockSessionKeyNegotiation(t *testing.T) {
	localKey := []byte("1234567890123456")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port

	// Mock camera server
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		// Read Step 1 (Cmd 3, 6699)
		header := make([]byte, 18)
		_, _ = conn.Read(header)
		len1 := binary.BigEndian.Uint32(header[14:18])
		body1 := make([]byte, len1+4)
		_, _ = conn.Read(body1)

		iv1 := body1[:12]
		ct1 := body1[12 : len1]
		block1, _ := aes.NewCipher(localKey)
		gcm1, _ := cipher.NewGCMWithNonceSize(block1, len(iv1))
		clientNonce, _ := gcm1.Open(nil, iv1, ct1, header[4:])

		// Send Step 2 (Cmd 4, 6699)
		deviceNonce := make([]byte, 16)
		_, _ = rand.Read(deviceNonce)
		step2Body := append(deviceNonce, computeHMAC(localKey, clientNonce)...)
		step2Payload := append([]byte{0, 0, 0, 0}, step2Body...)

		iv2 := make([]byte, 12)
		_, _ = rand.Read(iv2)
		header2 := make([]byte, 18)
		binary.BigEndian.PutUint32(header2[0:4], Prefix6699)
		binary.BigEndian.PutUint16(header2[4:6], 0)
		binary.BigEndian.PutUint32(header2[6:10], 1)
		binary.BigEndian.PutUint32(header2[10:14], CmdSessKeyNegResp)
		binary.BigEndian.PutUint32(header2[14:18], uint32(len(step2Payload)+16+12))

		gcm2, _ := cipher.NewGCMWithNonceSize(block1, len(iv2))
		sealed2 := gcm2.Seal(nil, iv2, step2Payload, header2[4:])
		step2Out := append(header2, iv2...)
		step2Out = append(step2Out, sealed2...)
		suf2 := make([]byte, 4)
		binary.BigEndian.PutUint32(suf2, Suffix9966)
		step2Out = append(step2Out, suf2...)
		_, _ = conn.Write(step2Out)

		// Read Step 3 (Cmd 5, 6699)
		header3 := make([]byte, 18)
		_, _ = conn.Read(header3)
		len3 := binary.BigEndian.Uint32(header3[14:18])
		body3 := make([]byte, len3+4)
		_, _ = conn.Read(body3)

		// Expect Type 32 frame (6699)
		header6699 := make([]byte, 18)
		_, _ = conn.Read(header6699)
		len6699 := binary.BigEndian.Uint32(header6699[14:18])
		body6699 := make([]byte, len6699+4)
		_, _ = conn.Read(body6699)

		// Derive session key to return ACK
		xorNonce := make([]byte, 16)
		for i := 0; i < 16; i++ {
			xorNonce[i] = clientNonce[i] ^ deviceNonce[i]
		}
		iv := clientNonce[:12]
		block, _ := aes.NewCipher(localKey)
		aesgcm, _ := cipher.NewGCMWithNonceSize(block, len(iv))
		sessionKey := aesgcm.Seal(nil, iv, xorNonce, nil)[:16]

		// Send Type 32 ACK (retcode 0)
		ackIv := make([]byte, 12)
		_, _ = rand.Read(ackIv)
		ackPayload := make([]byte, 4)
		binary.BigEndian.PutUint32(ackPayload, 0) // RetCode = 0

		ackHeader := make([]byte, 18)
		binary.BigEndian.PutUint32(ackHeader[0:4], Prefix6699)
		binary.BigEndian.PutUint16(ackHeader[4:6], 0)
		binary.BigEndian.PutUint32(ackHeader[6:10], 1)
		binary.BigEndian.PutUint32(ackHeader[10:14], CmdIPCLan302)
		binary.BigEndian.PutUint32(ackHeader[14:18], uint32(len(ackPayload)+16+12))

		ackAad := ackHeader[4:]
		blockAck, _ := aes.NewCipher(sessionKey)
		gcmAck, _ := cipher.NewGCMWithNonceSize(blockAck, len(ackIv))
		sealed := gcmAck.Seal(nil, ackIv, ackPayload, ackAad)

		out := append(ackHeader, ackIv...)
		out = append(out, sealed...)
		suf := make([]byte, 4)
		binary.BigEndian.PutUint32(suf, Suffix9966)
		out = append(out, suf...)
		_, _ = conn.Write(out)
	}()

	client := NewLanCameraClient("127.0.0.1", port, "dev123", string(localKey))
	err = client.Connect(2 * time.Second)
	if err != nil {
		t.Fatalf("mock Connect failed: %v", err)
	}
	defer client.Close()

	if len(client.sessionKey) != 16 {
		t.Fatalf("invalid session key length: %d", len(client.sessionKey))
	}

	resp, err := client.SendIPC302Offer(LanStreamOffer{
		Mode:       "webrtc",
		StreamType: 0,
	})
	if err != nil {
		t.Fatalf("SendIPC302Offer failed: %v", err)
	}

	if resp.RetCode != 0 {
		t.Fatalf("expected retcode 0, got %d", resp.RetCode)
	}
}

func TestLiveCameraType32Handshake(t *testing.T) {
	cameraIP := "192.168.1.209"
	port := 6668
	devID := "ebbf5f6d98fba329a5ia3j"
	localKey := os.Getenv("MONAI_CAMERA_LOCAL_KEY")
	if localKey == "" {
		t.Skip("MONAI_CAMERA_LOCAL_KEY not set, skipping live integration test")
		return
	}

	// Check if camera is online on LAN
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(cameraIP, "6668"), 1*time.Second)
	if err != nil {
		t.Skipf("Live camera not reachable at %s:%d, skipping live integration test", cameraIP, port)
		return
	}
	conn.Close()

	client := NewLanCameraClient(cameraIP, port, devID, localKey)
	if err := client.Connect(5 * time.Second); err != nil {
		t.Fatalf("Live camera Connect failed: %v", err)
	}
	defer client.Close()

	offer := LanStreamOffer{
		Mode:              "webrtc",
		StreamType:        0,
		Auth:              "",
		DatachannelEnable: false,
	}

	resp, err := client.SendIPC302Offer(offer)
	if err != nil {
		t.Fatalf("Live SendIPC302Offer failed: %v", err)
	}

	if resp.RetCode != 0 {
		t.Fatalf("Live SendIPC302Offer returned non-zero retCode: %d", resp.RetCode)
	}
	t.Logf("Live camera Type 32 handshake SUCCESS! ACK returned retCode=%d", resp.RetCode)
}

