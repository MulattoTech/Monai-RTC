// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Exercise shared connection/endpoint ownership on concurrent close.
package lanmedia

import (
	"github.com/pion/ice/v4"
	"sync"
	"testing"
)

func TestEndpointAndConnectionConcurrentClose(t *testing.T) {
	agent, err := ice.NewAgent(&ice.AgentConfig{})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := &Endpoint{agent: agent}
	conn := endpointConn{endpoint: endpoint}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _ = endpoint.Close() }()
		go func() { defer wg.Done(); _ = conn.Close() }()
	}
	wg.Wait()
}
