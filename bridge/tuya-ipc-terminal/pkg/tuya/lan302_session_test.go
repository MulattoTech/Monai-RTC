// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #4
// Objective: Prevent stale LAN events from terminating a replacement session.
package tuya

import "testing"

func TestLANEventSessionCorrelation(t *testing.T) {
	if lanEventMatchesSession([]byte(`{"header":{"type":"disconnect","sessionid":"old"}}`), "new") {
		t.Fatal("accepted obsolete disconnect")
	}
	if !lanEventMatchesSession([]byte(`{"header":{"type":"answer","sessionid":"new"}}`), "new") {
		t.Fatal("rejected current answer")
	}
	if !lanEventMatchesSession([]byte(`{"header":{"type":"candidate"}}`), "new") {
		t.Fatal("rejected legacy event without identity")
	}
}
