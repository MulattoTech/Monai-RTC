package lanstream

import (
	"strings"
	"testing"
)

func TestConfigValidateRequiresExplicitTargetP2PSkill(t *testing.T) {
	config := Config{
		CameraIP:   "192.0.2.10",
		DeviceID:   "device",
		AccountUID: "account",
		LocalKey:   []byte("0123456789abcdef"),
	}
	err := config.validate()
	if err == nil || !strings.Contains(err.Error(), "target camera P2P skill") {
		t.Fatalf("validate() error = %v, want missing target camera P2P skill", err)
	}
}
