package lanstream

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"tuya-ipc-terminal/pkg/lanmedia"
)

// Only the current signaling session may supply controls. During a reconnect
// discard its snapshot and reject pending replies from the previous session.
type liveDevice interface {
	Query(context.Context) (json.RawMessage, error)
	SetPoints(context.Context, map[string]any) error
	Nudge(context.Context, string) error
}

type cameraSettings struct {
	mu               sync.RWMutex
	transaction      sync.Mutex
	seen             time.Time
	values           map[string]any
	fields           map[string]any
	client           liveDevice
	followV2         bool
	calendar         lanmedia.RecordingCalendar
	calendarRevision uint64
}

func (s *cameraSettings) bindCalendar(calendar lanmedia.RecordingCalendar) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calendar = calendar
	s.calendarRevision++
}

func (s *cameraSettings) serveCalendar(w http.ResponseWriter, r *http.Request) {
	field, date, _ := strings.Cut(r.URL.RawQuery, "=")
	layout := "2006-01"
	if field == "day" {
		layout = "2006-01-02"
	}
	requested, err := time.Parse(layout, date)
	if (field != "day" && field != "month") || err != nil || requested.Year() < 1 || requested.Format(layout) != date {
		http.Error(w, "valid recording month or day required", http.StatusBadRequest)
		return
	}
	s.mu.RLock()
	query, revision := s.calendar, s.calendarRevision
	s.mu.RUnlock()
	if query == nil {
		http.Error(w, "waiting for camera calendar", http.StatusServiceUnavailable)
		return
	}
	var result map[string]any
	if field == "day" {
		var clips []lanmedia.RecordingClip
		clips, err = query.Clips(r.Context(), requested)
		result = map[string]any{"day": date, "clips": clips}
	} else {
		var days []int
		days, err = query.Days(r.Context(), requested)
		result = map[string]any{"month": date, "days": days}
	}
	s.mu.RLock()
	current := s.calendarRevision == revision
	s.mu.RUnlock()
	if !current {
		http.Error(w, "camera calendar session changed", http.StatusServiceUnavailable)
		return
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			http.Error(w, "camera recording query timed out", http.StatusGatewayTimeout)
		} else {
			http.Error(w, "camera recording information unavailable", http.StatusBadGateway)
		}
		return
	}
	json.NewEncoder(w).Encode(result)
}

func (s *cameraSettings) serveSpeakerCheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirmed bool `json:"confirmed"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || !body.Confirmed {
		http.Error(w, "speaker check requires confirmation", http.StatusBadRequest)
		return
	}
	s.mu.RLock()
	check, ok := s.calendar.(interface{ CheckSpeaker(context.Context) error })
	revision := s.calendarRevision
	s.mu.RUnlock()
	if !ok {
		http.Error(w, "waiting for a camera media session", http.StatusServiceUnavailable)
		return
	}
	if err := check.CheckSpeaker(r.Context()); err != nil {
		http.Error(w, "camera speaker start and stop were not both confirmed", http.StatusBadGateway)
		return
	}
	s.mu.RLock()
	current := revision == s.calendarRevision
	s.mu.RUnlock()
	if !current {
		http.Error(w, "camera media session changed", http.StatusServiceUnavailable)
		return
	}
	json.NewEncoder(w).Encode(map[string]bool{"startAcknowledged": true, "stopAcknowledged": true})
}

func (s *cameraSettings) bind(device liveDevice) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client = device
	if device == nil {
		s.values = nil
		s.fields = nil
		s.seen = time.Time{}
		s.followV2 = false
	}
}

func (s *cameraSettings) update(raw json.RawMessage) {
	points := parsePoints(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store(points)
}

func (s *cameraSettings) store(p devicePoints) {
	s.followV2 = p.followV2()
	s.values = p.valuesForTracking(s.followV2)
	hideUnavailableCardCapacity(s.values)
	s.fields = p.shape()
	s.seen = time.Now().UTC()
}

func (s *cameraSettings) mergeStatus(client liveDevice, raw json.RawMessage) {
	points := parsePoints(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != client {
		return
	}
	if _, reported := points["253"]; reported {
		followV2 := points.followV2()
		if followV2 != s.followV2 {
			delete(s.values, "trackingActive")
			delete(s.values, "trackingTarget")
			s.followV2 = followV2
		}
	}
	values := points.valuesForTracking(s.followV2)
	if _, reported := points["237"]; reported && values["fencePolygon"] == nil {
		delete(s.values, "fencePolygon")
	}
	if values["fenceRegion"] == nil {
		for _, id := range []string{"103", "235", "236", "237"} {
			if _, reported := points[id]; reported {
				delete(s.values, "fenceRegion")
				break
			}
		}
	}
	if len(values) == 0 {
		return
	}
	if s.values == nil {
		s.values = make(map[string]any)
	}
	for name, value := range values {
		s.values[name] = value
	}
	hideUnavailableCardCapacity(s.values)
	s.seen = time.Now().UTC()
}

func hideUnavailableCardCapacity(values map[string]any) {
	status, reported := values["cardStatus"]
	if reported && status != float64(1) && status != float64(3) {
		delete(values, "totalKB")
		delete(values, "usedKB")
		delete(values, "freeKB")
	}
}

func calibrationAvailable(values map[string]any) bool {
	return values["privacy"] == false && values["cameraPan"] != nil && values["cameraTilt"] != nil
}

func (s *cameraSettings) serve(w http.ResponseWriter) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.values) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var editable []string
	if s.client != nil {
		for name := range s.values {
			if writableDeviceField(name, s.values) {
				editable = append(editable, name)
			}
		}
	}
	json.NewEncoder(w).Encode(map[string]any{
		"at": s.seen, "values": s.values, "editable": editable, "connected": s.client != nil,
		"trackingConfirmation": true, "calibrationAvailable": s.client != nil && calibrationAvailable(s.values),
	})
}

func (s *cameraSettings) inspect(w http.ResponseWriter) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.client == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	json.NewEncoder(w).Encode(s.fields)
}

func (s *cameraSettings) refresh(ctx context.Context, client liveDevice) (devicePoints, error) {
	raw, err := client.Query(ctx)
	p := parsePoints(raw)
	if err != nil || len(p) == 0 {
		return nil, errors.New("camera status unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != client {
		return nil, errors.New("camera reconnected")
	}
	s.store(p)
	return p, nil
}

func decodeRequest(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 384))
	dec.DisallowUnknownFields()
	return dec.Decode(into) == nil && dec.Decode(new(any)) == io.EOF
}

func (s *cameraSettings) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	client := s.client
	s.mu.RUnlock()
	if client == nil {
		http.Error(w, "waiting for camera", 503)
		return
	}
	if r.URL.Path == "/nudge" {
		var move struct{ Direction string }
		if !decodeRequest(w, r, &move) {
			http.Error(w, "invalid direction", 400)
			return
		}
		dir, ok := map[string]string{"up": "0", "right": "2", "down": "4", "left": "6"}[move.Direction]
		if !ok {
			http.Error(w, "invalid direction", 400)
			return
		}
		if client.Nudge(r.Context(), dir) != nil {
			http.Error(w, "movement or stop unconfirmed", 502)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/calibrate" {
		var request struct{ Confirmed bool }
		if !decodeRequest(w, r, &request) || !request.Confirmed {
			http.Error(w, "calibration confirmation required", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		points, err := s.refresh(ctx, client)
		if err != nil || !calibrationAvailable(points.values()) {
			http.Error(w, "camera position unavailable or privacy is on", http.StatusServiceUnavailable)
			return
		}
		if err := client.SetPoints(ctx, map[string]any{"132": true}); err != nil {
			http.Error(w, "calibration command unconfirmed", http.StatusBadGateway)
			return
		}
		// The command acknowledgment does not describe the motor's completion.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var edit struct {
		Field    string   `json:"field"`
		Expected any      `json:"expected"`
		Value    any      `json:"value"`
		Disable  []string `json:"disable"`
	}
	if !decodeRequest(w, r, &edit) {
		http.Error(w, "invalid request", 400)
		return
	}
	if edit.Field == "" && (edit.Expected != nil || edit.Value != nil) {
		http.Error(w, "setting required", 400)
		return
	}
	if edit.Disable != nil {
		if edit.Field != "trackingTarget" || edit.Value == float64(0) ||
			len(edit.Disable) == 0 || len(edit.Disable) > len(trackingDependencies) {
			http.Error(w, "unsupported tracking confirmation", 400)
			return
		}
		for _, field := range edit.Disable {
			if !slices.Contains(trackingDependencies[:], field) {
				http.Error(w, "unsupported tracking prerequisite", 400)
				return
			}
		}
	}
	if edit.Field != "" {
		spec, ok := deviceFields[edit.Field]
		if !ok || !spec.writable || !spec.valid(edit.Expected) || !spec.valid(edit.Value) ||
			reflect.DeepEqual(edit.Expected, edit.Value) || (edit.Field == "soothingPlayback" && edit.Value != float64(0)) {
			http.Error(w, "unsupported setting", 400)
			return
		}
	}
	// Local, LAN and remote gateways can share this bridge. Keep the compare,
	// write and readback together so an edit cannot restore stale siblings.
	if !s.transaction.TryLock() {
		http.Error(w, "another camera settings request is in progress", http.StatusConflict)
		return
	}
	defer s.transaction.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()
	before, err := s.refresh(ctx, client)
	if err != nil {
		http.Error(w, "camera did not report settings", 502)
		return
	}
	if edit.Field == "" {
		s.serve(w)
		return
	}
	var change map[string]any
	if edit.Disable != nil {
		change, err = before.confirmedTrackingMutation(edit.Expected.(float64), edit.Value.(float64), edit.Disable)
	} else if edit.Field == "fenceRegion" {
		change, err = before.fenceMutation(edit.Expected.(map[string]any), edit.Value.(map[string]any))
	} else {
		var id string
		var payload any
		id, payload, err = before.mutation(edit.Field, edit.Expected, edit.Value)
		change = map[string]any{id: payload}
	}
	if err != nil {
		http.Error(w, "state changed; read the camera again", 409)
		return
	}
	if err = client.SetPoints(ctx, change); err != nil {
		http.Error(w, "change not acknowledged; check the camera", 502)
		return
	}
	// Only read after the write. A transport ACK is never a verified setting.
	for _, delay := range []time.Duration{180 * time.Millisecond, 500 * time.Millisecond, 950 * time.Millisecond} {
		select {
		case <-ctx.Done():
			http.Error(w, "readback interrupted", 504)
			return
		case <-time.After(delay):
		}
		after, err := s.refresh(ctx, client)
		if err != nil {
			break
		}
		values := after.values()
		if !reflect.DeepEqual(values[edit.Field], edit.Value) {
			continue
		}
		if edit.Disable != nil {
			conflicts, known := trackingConflicts(values)
			if !known || len(conflicts) != 0 {
				continue
			}
		}
		s.serve(w)
		return
	}
	http.Error(w, "camera did not confirm this setting", 502)
}
