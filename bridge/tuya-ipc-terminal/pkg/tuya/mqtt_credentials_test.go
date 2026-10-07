// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #1
// Objective: Preserve native broker authentication and reject unsafe partial input.
package tuya

import (
	"strings"
	"testing"
)

func TestNativeMQTTOptionsKeepBrokerIssuedIdentity(t *testing.T) {
	credentials := MQTTCredentials{BrokerURL: "ssl://broker.example:8883", ClientID: "native-client", Username: "native-user", Password: "synthetic-secret", AccountUID: "app-account"}
	opts, err := mqttOptions(credentials, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.Servers) != 1 || opts.Servers[0].String() != "ssl://broker.example:8883" || opts.ClientID != "native-client" || opts.Username != "native-user" || opts.Password != "synthetic-secret" || opts.AutoReconnect {
		t.Fatal("native broker settings were replaced with web credentials or reconnect policy")
	}
}

func TestNativeMQTTOptionsRejectIncompleteAndInsecureCredentials(t *testing.T) {
	base := MQTTCredentials{BrokerURL: "ssl://broker.example:8883", ClientID: "native-client", Username: "native-user", Password: "synthetic-secret", AccountUID: "app-account"}
	for _, mutate := range []func(*MQTTCredentials){
		func(c *MQTTCredentials) { c.Password = "" },
		func(c *MQTTCredentials) { c.ClientID = "" },
		func(c *MQTTCredentials) { c.AccountUID = "another/account" },
		func(c *MQTTCredentials) { c.AccountUID = "+" },
		func(c *MQTTCredentials) { c.BrokerURL = "tcp://broker.example:1883" },
		func(c *MQTTCredentials) { c.BrokerURL = "ssl://user:synthetic-secret@broker.example:8883" },
		func(c *MQTTCredentials) { c.BrokerURL = "ssl://broker.example:99999" },
	} {
		c := base
		mutate(&c)
		_, err := mqttOptions(c, false)
		if err == nil {
			t.Fatal("unsafe or incomplete native authentication accepted")
		}
		if strings.Contains(err.Error(), "synthetic-secret") {
			t.Fatal("validation disclosed credentials")
		}
	}
}
