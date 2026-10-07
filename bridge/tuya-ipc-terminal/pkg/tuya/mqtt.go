// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Share bounded MQTT lifecycle across native TLS and web sessions.
package tuya

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
	"tuya-ipc-terminal/pkg/core"
	"tuya-ipc-terminal/pkg/utils"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type MQTTClient struct {
	ctx            context.Context
	Disconnected   chan error
	mu             sync.RWMutex
	mqtt           mqtt.Client
	uid            string
	subscribeTopic string
	cameras        map[string]*MQTTCameraClient // sessionId -> camera
	closed         bool
	Connected      utils.Waiter
}

type MqttFrameHeader struct {
	Path          string `json:"path,omitempty"`
	Type          string `json:"type"`
	From          string `json:"from"`
	To            string `json:"to"`
	SubDevID      string `json:"sub_dev_id"`
	SessionID     string `json:"sessionid"`
	MotoID        string `json:"moto_id"`
	TransactionID string `json:"tid"`
	Seq           int    `json:"seq"`
	Rtx           int    `json:"rtx"`
}

type MqttFrame struct {
	Header  MqttFrameHeader `json:"header"`
	Message json.RawMessage `json:"msg"`
}

type MqttMessage struct {
	Protocol int       `json:"protocol"`
	Pv       string    `json:"pv"`
	T        int64     `json:"t"`
	Data     MqttFrame `json:"data"`
}

func NewMqttClient(clientId, mobileMqttsUrl string, mqttConfig *MQTConfig) (*MQTTClient, error) {
	return newMqttClient(context.Background(), mobileMqttsUrl, mqttConfig, true)
}

// A supervised LAN attempt ends on broker loss instead of silently reusing a
// stale camera session after reconnecting the broker.
func NewMqttClientContext(ctx context.Context, mobileMqttsUrl string, mqttConfig *MQTConfig) (*MQTTClient, error) {
	return newMqttClient(ctx, mobileMqttsUrl, mqttConfig, false)
}

func newMqttClient(ctx context.Context, mobileMqttsUrl string, mqttConfig *MQTConfig, reconnect bool) (*MQTTClient, error) {
	if mqttConfig == nil || mqttConfig.Msid == "" || mqttConfig.Password == "" {
		return nil, errors.New("MQTT credentials are incomplete")
	}
	username := fmt.Sprintf("web_%s", mqttConfig.Msid)
	return connectMQTT(ctx, MQTTCredentials{
		BrokerURL: fmt.Sprintf("wss://%s/mqtt", mobileMqttsUrl),
		ClientID:  username, Username: username, Password: mqttConfig.Password, AccountUID: mqttConfig.Msid,
	}, reconnect)
}

func connectMQTT(ctx context.Context, credentials MQTTCredentials, reconnect bool) (*MQTTClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts, err := mqttOptions(credentials, reconnect)
	if err != nil {
		return nil, err
	}
	client := &MQTTClient{
		ctx:            ctx,
		Disconnected:   make(chan error, 1),
		uid:            credentials.AccountUID,
		subscribeTopic: fmt.Sprintf("/av/u/%s", credentials.AccountUID),
		Connected:      utils.Waiter{},
	}

	opts.SetOnConnectHandler(client.onConnect)
	opts.SetConnectionLostHandler(client.onDisconnect)

	client.mqtt = mqtt.NewClient(opts)
	if err := waitMQTTToken(ctx, client.mqtt.Connect()); err != nil {
		client.Stop()
		return nil, err
	}

	return client, nil
}

func (c *MQTTClient) Stop() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	if c.mqtt != nil {
		c.mqtt.Disconnect(250)
	}
}

func (c *MQTTClient) AddCameraClient(sessionId string, cameraClient *MQTTCameraClient) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cameras == nil {
		c.cameras = make(map[string]*MQTTCameraClient)
	}
	c.cameras[sessionId] = cameraClient
}

func (c *MQTTClient) RemoveCameraClient(sessionId string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cameras == nil {
		return
	}
	delete(c.cameras, sessionId)
}

func (c *MQTTClient) onConnect(client mqtt.Client) {
	core.Logger.Trace().Msgf("Connected to mqtt broker")
	core.Logger.Trace().Msg("Subscribing to MQTT answer topic")

	token := client.Subscribe(c.subscribeTopic, 1, c.consume)
	if err := waitMQTTToken(c.ctx, token); err != nil {
		c.Connected.Done(err)
		return
	}
	c.mu.Lock()
	c.closed = false
	c.mu.Unlock()

	core.Logger.Trace().Msgf("Subscribed")
	c.Connected.Done(nil)
}

func (c *MQTTClient) onDisconnect(client mqtt.Client, err error) {
	select {
	case c.Disconnected <- errors.New("MQTT broker disconnected"):
	default:
	}
	if err != nil {
		c.Connected.Done(err)
	} else {
		c.Connected.Done(errors.New("mqtt client disconnected"))
	}

	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
}

func waitMQTTToken(ctx context.Context, token mqtt.Token) error {
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errors.New("MQTT operation timed out")
	case <-token.Done():
		return token.Error()
	}
}

func (c *MQTTClient) consume(client mqtt.Client, msg mqtt.Message) {
	var rmqtt MqttMessage
	if err := json.Unmarshal(msg.Payload(), &rmqtt); err != nil {
		core.Logger.Error().Msg("Invalid MQTT signaling message")
		return
	}

	sessionId := rmqtt.Data.Header.SessionID
	c.mu.RLock()
	cameraClient, ok := c.cameras[sessionId]
	c.mu.RUnlock()
	if !ok {
		return
	}
	if rmqtt.Protocol != 302 || rmqtt.Data.Header.From != cameraClient.deviceId || rmqtt.Data.Header.To != c.uid || (rmqtt.Data.Header.MotoID != "" && rmqtt.Data.Header.MotoID != cameraClient.motoId) || (rmqtt.Data.Header.Path != "" && rmqtt.Data.Header.Path != "mqtt") {
		return
	}

	switch rmqtt.Data.Header.Type {
	case "answer":
		cameraClient.onMqttAnswer(&rmqtt)
	case "candidate":
		cameraClient.onMqttCandidate(&rmqtt)
	case "disconnect":
		cameraClient.onMqttDisconnect()
	}
}
