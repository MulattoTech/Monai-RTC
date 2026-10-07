package lanstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"tuya-ipc-terminal/pkg/tuya"
)

func TestMQTTMediaCandidatesStayOnTargetLAN(t *testing.T) {
	for _, tc := range []struct {
		candidate string
		want      bool
	}{
		{"", true},
		{" \r\n", true},
		{"a=candidate:1 1 UDP 2130706431 192.0.2.9 50000 typ host", true},
		{"a=candidate:2 1 UDP 2130706431 192.0.2.8 50000 typ host", false},
		{"a=candidate:3 1 UDP 2130706431 192.0.2.9 50000 typ relay", false},
		{"a=candidate:4 1 TCP 2130706431 192.0.2.9 50000 typ host tcptype passive", false},
	} {
		got, err := cameraLANMediaCandidate(tc.candidate, "192.0.2.9")
		if err != nil || got != tc.want {
			t.Fatalf("candidate acceptance=%v err=%v want=%v", got, err, tc.want)
		}
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Reject a missing native startup key before any cloud request.
func TestMQTTRequiresLocalKeyForNativeStartup(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = previous }()
	session := &tuya.SessionData{ServerHost: strings.TrimPrefix(server.URL, "https://"), LoginResult: &tuya.LoginResult{Domain: tuya.Domain{MobileMqttsUrl: "unused.invalid"}}}
	err := RunMQTT(context.Background(), Config{CameraIP: "127.0.0.1", DeviceID: "camera", P2PSkill: 1603}, session)
	if err == nil || !strings.Contains(err.Error(), "local key") || requests != 0 {
		t.Fatalf("native startup prerequisite not checked before cloud access: error=%v requests=%d", err, requests)
	}
}

func TestMQTTRejectsInvalidCameraBeforeCloudAccess(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++; w.WriteHeader(http.StatusForbidden) }))
	defer server.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = previous }()
	session := &tuya.SessionData{ServerHost: strings.TrimPrefix(server.URL, "https://"), LoginResult: &tuya.LoginResult{Domain: tuya.Domain{MobileMqttsUrl: "unused.invalid"}}}
	err := RunMQTT(context.Background(), Config{CameraIP: "invalid", DeviceID: "camera", P2PSkill: 1603, LocalKey: []byte("0123456789abcdef"), CameraPassword: "synthetic"}, session)
	if err == nil || !strings.Contains(err.Error(), "IPv4") || requests != 0 {
		t.Fatalf("invalid camera reached cloud: err=%v requests=%d", err, requests)
	}
}

func TestMQTTAnswerFiltersIndentedForeignCandidate(t *testing.T) {
	answer := "v=0\r\n a=candidate:1 1 UDP 2130706431 192.0.2.8 50000 typ host\r\na=candidate:2 1 UDP 2130706431 192.0.2.9 50000 typ host\r\n"
	filtered, err := cameraLANAnswer(answer, "192.0.2.9")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(filtered, "192.0.2.8") || !strings.Contains(filtered, "192.0.2.9") {
		t.Fatal("SDP candidate filter did not preserve the target-only boundary")
	}
}

func TestMQTTBootstrapRedactsServerErrorAndStopsBeforeBroker(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		w.Write([]byte("private-session-cookie"))
	}))
	defer server.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = previous }()
	session := &tuya.SessionData{ServerHost: strings.TrimPrefix(server.URL, "https://"), LoginResult: &tuya.LoginResult{Domain: tuya.Domain{MobileMqttsUrl: "unused.invalid"}}}
	err := RunMQTT(context.Background(), Config{CameraIP: "127.0.0.1", DeviceID: "camera", P2PSkill: 1603, LocalKey: []byte("0123456789abcdef"), CameraPassword: "synthetic"}, session)
	if err == nil || !strings.Contains(err.Error(), "MQTT credentials") || strings.Contains(err.Error(), "private-session-cookie") {
		t.Fatalf("unsafe or missing bootstrap failure: %v", err)
	}
}

func TestNativeMQTTUsesItsOwnAuthorizedIdentityWithoutWebSession(t *testing.T) {
	want := tuya.MQTTCredentials{BrokerURL: "ssl://broker.example:8883", ClientID: "native-client", Username: "native-user", Password: "synthetic", AccountUID: "native-account"}
	got, moto, err := resolveMQTTSession(context.Background(), Config{MotoID: "target-moto", NativeMQTT: &want}, nil)
	if err != nil || got != want || moto != "target-moto" {
		t.Fatal("native identity required or inherited a web session")
	}
	want.Password = ""
	if _, _, err := resolveMQTTSession(context.Background(), Config{MotoID: "target-moto", NativeMQTT: &want}, nil); err == nil {
		t.Fatal("incomplete native credentials accepted")
	}
}

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Keep broker login identity distinct from the native SDK answer identity.
func TestSavedSessionUsesAuthenticatedNativeUIDForSDKSignaling(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":true,"result":{"msid":"issued-msid","password":"synthetic"}}`))
	}))
	defer server.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = previous }()
	session := &tuya.SessionData{
		ServerHost:  strings.TrimPrefix(server.URL, "https://"),
		LoginResult: &tuya.LoginResult{Uid: "authenticated-native-uid", Domain: tuya.Domain{MobileMqttsUrl: "broker.example"}},
	}
	got, _, err := resolveMQTTSession(context.Background(), Config{MotoID: "moto", AccountUID: "numeric-monai-id"}, session)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccountUID != session.LoginResult.Uid || got.ClientID != "web_issued-msid" || got.Username != "web_issued-msid" {
		t.Fatal("SDK signaling did not retain the authenticated native UID independently of broker credentials")
	}
	session.LoginResult.Uid = ""
	if _, _, err := resolveMQTTSession(context.Background(), Config{MotoID: "moto"}, session); err == nil {
		t.Fatal("missing authenticated native UID fell back to a different signaling identity")
	}
}
