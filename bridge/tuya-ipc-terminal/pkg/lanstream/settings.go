package lanstream

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Keep only known typed fields. Never retain the raw device response.
type cameraSettings struct {
	mu     sync.RWMutex
	seen   time.Time
	values map[string]any
}

func (s *cameraSettings) update(raw json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = nil
	var reply struct {
		DPS  map[string]any
		Data struct{ DPS map[string]any }
	}
	if json.Unmarshal(raw, &reply) != nil {
		return
	}
	dp := reply.DPS
	if dp == nil {
		dp = reply.Data.DPS
	}
	fields := map[string]any{}
	if n, ok := dp["160"].(float64); ok && n >= 0 && n <= 100 && n == float64(int(n)) {
		fields["volume"] = int(n)
	}
	if b, ok := dp["104"].(bool); ok {
		fields["indicator"] = b
	}
	for id, names := range map[string]map[string]string{
		"249": {"open": "sleepSchedule"},
		"250": {"detectionOpen": "cry", "comfortOpen": "soothing"},
		"251": {"faceCover": "covered", "faceMiss": "missing"},
	} {
		text, ok := dp[id].(string)
		var data map[string]any
		if !ok || json.Unmarshal([]byte(text), &data) != nil {
			continue
		}
		for field, label := range names {
			if b, ok := data[field].(bool); ok {
				fields[label] = b
			}
		}
	}
	s.seen = time.Now().UTC()
	s.values = fields
}

func (s *cameraSettings) serve(w http.ResponseWriter) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.values) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"at": s.seen, "values": s.values})
}
