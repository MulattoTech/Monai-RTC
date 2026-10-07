package tuya

import (
	"context"
	"encoding/json"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"testing"
	"time"
)

type pendingToken struct {
	mqtt.Token
	done chan struct{}
}

func (t pendingToken) Done() <-chan struct{} { return t.done }
func TestMQTTWaitCancelsWithoutWaitingForBroker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if err := waitMQTTToken(ctx, pendingToken{done: make(chan struct{})}); err != context.Canceled {
		t.Fatalf("error=%v", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("MQTT cancellation blocked")
	}
}

type sentToken struct{}

func (sentToken) Wait() bool                     { return true }
func (sentToken) WaitTimeout(time.Duration) bool { return true }
func (sentToken) Done() <-chan struct{}          { ch := make(chan struct{}); close(ch); return ch }
func (sentToken) Error() error                   { return nil }

type recordingBroker struct {
	mqtt.Client
	topic   string
	payload []byte
}

type testMQTTMessage struct {
	mqtt.Message
	payload []byte
}

func (m testMQTTMessage) Payload() []byte { return m.payload }

func TestMQTTDispatchRequiresCameraAndSessionRouting(t *testing.T) {
	m := &MQTTClient{uid: "viewer"}
	c := NewMqttCameraClient(m, &Device{DeviceId: "camera"}, &WebRTCConfig{MotoId: "moto"})
	m.AddCameraClient(c.SessionId, c)
	answers := 0
	c.HandleAnswer = func(a AnswerFrame) {
		if a.Sdp != "answer-sdp" {
			t.Fatal("lost answer SDP")
		}
		answers++
	}
	valid := MqttMessage{Protocol: 302, Data: MqttFrame{Header: MqttFrameHeader{Type: "answer", From: "camera", To: "viewer", SessionID: c.SessionId, MotoID: "moto", Path: "mqtt"}, Message: json.RawMessage(`{"sdp":"answer-sdp"}`)}}
	for _, mutate := range []func(*MqttMessage){
		func(v *MqttMessage) { v.Protocol = 301 },
		func(v *MqttMessage) { v.Data.Header.From = "other-camera" },
		func(v *MqttMessage) { v.Data.Header.To = "other-viewer" },
		func(v *MqttMessage) { v.Data.Header.SessionID = "old-session" },
		func(v *MqttMessage) { v.Data.Header.MotoID = "other-moto" },
		func(v *MqttMessage) { v.Data.Header.Path = "lan" },
	} {
		v := valid
		mutate(&v)
		raw, _ := json.Marshal(v)
		m.consume(nil, testMQTTMessage{payload: raw})
	}
	if answers != 0 {
		t.Fatal("unrelated message dispatched to camera session")
	}
	raw, _ := json.Marshal(valid)
	m.consume(nil, testMQTTMessage{payload: raw})
	if answers != 1 {
		t.Fatal("matching answer was not dispatched")
	}
	m.RemoveCameraClient(c.SessionId)
	m.consume(nil, testMQTTMessage{payload: raw})
	if answers != 1 {
		t.Fatal("closed camera session still receives answers")
	}
}

func (b *recordingBroker) Publish(topic string, qos byte, retained bool, payload interface{}) mqtt.Token {
	b.topic = topic
	b.payload = payload.([]byte)
	return sentToken{}
}

func TestMQTTLANOfferRoutesProtocol302AndCandidates(t *testing.T) {
	b := &recordingBroker{}
	m := &MQTTClient{mqtt: b, uid: "mqtt-account"}
	c := NewMqttCameraClient(m, &Device{DeviceId: "camera"}, &WebRTCConfig{MotoId: "moto"})
	err := c.SendLANOffer(Lan302OfferConfig{AccountUID: "app-account", DeviceID: "camera", MotoID: "moto", P2PSkill: 1603, SDP: "test-sdp"})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Protocol int `json:"protocol"`
		Data     struct {
			Header map[string]interface{} `json:"header"`
			Msg    map[string]interface{} `json:"msg"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b.payload, &got); err != nil {
		t.Fatal(err)
	}
	if b.topic != "/av/moto/moto/u/camera" || got.Protocol != 302 || got.Data.Header["path"] != "mqtt" || got.Data.Header["type"] != "offer" || got.Data.Header["p2p_skill"] != float64(1603) || got.Data.Header["sessionid"] != c.SessionId || got.Data.Header["from"] != "mqtt-account" || got.Data.Msg["sdp"] != "test-sdp" {
		t.Fatal("incorrect MQTT LAN offer routing or payload")
	}
	if err := c.SendCandidate("a=candidate:1 1 UDP 2130706431 192.0.2.1 50000 typ host"); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b.payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Data.Header["path"] != "mqtt" || got.Data.Header["type"] != "candidate" || got.Data.Header["sessionid"] != c.SessionId {
		t.Fatal("candidate lost MQTT session routing")
	}
}
