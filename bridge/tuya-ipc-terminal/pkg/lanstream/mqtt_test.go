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
	err := RunMQTT(context.Background(), Config{DeviceID: "camera", P2PSkill: 1603}, session)
	if err == nil || !strings.Contains(err.Error(), "MQTT credentials") || strings.Contains(err.Error(), "private-session-cookie") {
		t.Fatalf("unsafe or missing bootstrap failure: %v", err)
	}
}
