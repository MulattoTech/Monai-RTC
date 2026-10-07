// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Use issued native TLS MQTT credentials without rewriting their identity.
package tuya

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// MQTTCredentials is in-memory session configuration. Do not log this value.
type MQTTCredentials struct {
	BrokerURL  string
	ClientID   string
	Username   string
	Password   string
	AccountUID string
}

func (c MQTTCredentials) Validate() error {
	if c.BrokerURL == "" || c.ClientID == "" || c.Username == "" || c.Password == "" || strings.TrimSpace(c.AccountUID) == "" {
		return errors.New("MQTT credentials are incomplete")
	}
	if strings.ContainsAny(c.AccountUID, "/+#\x00") {
		return errors.New("MQTT account identity must be a single answer-topic segment")
	}
	u, err := url.Parse(c.BrokerURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("invalid MQTT broker URL")
	}
	if u.Scheme != "ssl" && u.Scheme != "tls" && u.Scheme != "wss" {
		return errors.New("MQTT broker must use TLS or secure WebSocket transport")
	}
	if u.Scheme != "wss" && u.Path != "" && u.Path != "/" {
		return errors.New("TLS MQTT broker URL must not contain a path")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("invalid MQTT broker port")
		}
	}
	return nil
}

func mqttOptions(c MQTTCredentials, reconnect bool) (*mqtt.ClientOptions, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	opts := mqtt.NewClientOptions()
	opts.AddBroker(c.BrokerURL)
	opts.SetClientID(c.ClientID)
	opts.SetUsername(c.Username)
	opts.SetPassword(c.Password)
	opts.SetAutoReconnect(reconnect)
	opts.SetConnectTimeout(10 * time.Second)
	opts.SetKeepAlive(60 * time.Second)
	opts.SetCleanSession(true)
	return opts, nil
}

func NewNativeMqttClientContext(ctx context.Context, credentials MQTTCredentials) (*MQTTClient, error) {
	return connectMQTT(ctx, credentials, false)
}
