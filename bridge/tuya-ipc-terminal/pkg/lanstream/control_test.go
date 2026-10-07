// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Validate local quality commands and reject cross-origin mutations.
package lanstream

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQualityControlValidation(t *testing.T) {
	updates := make(chan int, 1)
	handler := qualityHandler(8, updates)
	for _, tc := range []struct {
		body, origin string
		code         int
	}{
		{`{"clarity":7}`, "", 400}, {`{"clarity":2}`, "http://evil.invalid", 403},
		{`{"clarity":2}`, "", 202},
	} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:10001/quality", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Monai-Control", "desktop")
		req.Header.Set("Origin", tc.origin)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Fatalf("code %d want %d", rec.Code, tc.code)
		}
	}
	if <-updates != 2 {
		t.Fatal("wrong clarity queued")
	}
}
