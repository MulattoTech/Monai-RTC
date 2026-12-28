package lanstream

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"tuya-ipc-terminal/pkg/lanmedia"
)

type recordingErrorCalendar struct{ err error }

func (c recordingErrorCalendar) Days(context.Context, time.Time) ([]int, error) {
	return nil, c.err
}

func (c recordingErrorCalendar) Clips(context.Context, time.Time) ([]lanmedia.RecordingClip, error) {
	return nil, c.err
}

func TestRecordingCalendarDistinguishesTimeoutFromInvalidReply(t *testing.T) {
	for _, path := range []string{"/recordings?month=2026-02", "/recordings?day=2026-02-01"} {
		for _, tc := range []struct {
			err  error
			code int
		}{
			{context.DeadlineExceeded, 504},
			{errors.New("invalid camera reply"), 502},
		} {
			settings := &cameraSettings{calendar: recordingErrorCalendar{err: tc.err}}
			request := httptest.NewRequest("GET", "http://127.0.0.1:10001"+path, nil)
			request.Header.Set("X-Monai-Control", "desktop")
			response := httptest.NewRecorder()
			controlHandler(4, make(chan int, 1), settings).ServeHTTP(response, request)
			if response.Code != tc.code {
				t.Fatalf("%s returned %d for %v; want %d", path, response.Code, tc.err, tc.code)
			}
		}
	}
}

type fakeLiveDevice struct {
	raw           json.RawMessage
	writes        int
	fails, ignore bool
	ignorePoint   string
	queryCount    int
	dir           string
}

func (d *fakeLiveDevice) Query(context.Context) (json.RawMessage, error) {
	d.queryCount++
	if d.fails {
		return nil, errors.New("offline")
	}
	return d.raw, nil
}
func (d *fakeLiveDevice) SetPoints(_ context.Context, change map[string]any) error {
	d.writes++
	if !d.ignore {
		points := parsePoints(d.raw)
		for id, value := range change {
			if id != d.ignorePoint {
				points[id], _ = json.Marshal(value)
			}
		}
		d.raw, _ = json.Marshal(map[string]any{"dps": points})
	}
	return nil
}
func (d *fakeLiveDevice) Nudge(_ context.Context, dir string) error {
	d.dir = dir
	return nil
}
func testSettingsCall(s *cameraSettings, path, body, origin string) (int, string) {
	r := httptest.NewRequest("POST", "http://127.0.0.1:10001"+path, strings.NewReader(body))
	r.Header.Set("X-Monai-Control", "desktop")
	r.Header.Set("Content-Type", "application/json")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	controlHandler(4, make(chan int, 1), s).ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestDeviceFieldsExcludeUnknownValuesAndKeepSiblings(t *testing.T) {
	raw := []byte(`{"dps":{"101":false,"103":true,"104":true,"108":"0","109":"30000000/25000000/5000000","110":1,"160":51,"250":"{\"detectionOpen\":true,\"humOpen\":false,\"startTime\":\"19:00\",\"sen\":1,\"label\":\"private\",\"other\":9007199254740993}","251":"{\"faceCover\":true,\"faceMiss\":false}","252":"private-value"}}`)
	p := parsePoints(raw)
	values := p.values()
	if values["indicator"] != false || values["watermark"] != true || values["rotate"] != true || values["night"] != "0" || values["volume"] != float64(51) || values["totalKB"] != int64(30000000) || values["sootheStart"] != "19:00" {
		t.Fatal("mismatched standard camera fields")
	}
	id, next, err := p.mutation("coo", false, true)
	if err != nil || id != "250" || !strings.Contains(next.(string), `"humOpen":true`) || !strings.Contains(next.(string), `"other":9007199254740993`) || !strings.Contains(next.(string), `"label":"private"`) {
		t.Fatal("changed unrelated fields")
	}
	for _, input := range []any{nil, 0, 0.5, "25:00", "8:1", "00:60"} {
		if _, _, err := p.mutation("sootheStart", "19:00", input); err == nil {
			t.Fatal("invalid schedule accepted")
		}
	}
	for _, bad := range []string{"0/0/0", "999/1200/200", "1234/private/1", "999/120/1200", "300|200/100", "300||100"} {
		dp := devicePoints{}
		dp["109"], _ = json.Marshal(bad)
		if len(dp.values()) != 0 {
			t.Fatal("invalid capacity")
		}
	}
	for _, obj := range []any{p.shape(), values} {
		encoded, _ := json.Marshal(obj)
		if strings.Contains(string(encoded), "private") {
			t.Fatal("a private value escaped")
		}
	}
}

func TestSDCardCapacityFollowsCurrentCardStatus(t *testing.T) {
	device := &fakeLiveDevice{}
	state := &cameraSettings{client: device}
	state.update(json.RawMessage(`{"dps":{"109":"30000000 | 25000000 | 5000000","110":1}}`))
	if state.values["totalKB"] != int64(30000000) || state.values["freeKB"] != int64(5000000) {
		t.Fatalf("unexpected card capacity: %v", state.values)
	}
	state.mergeStatus(device, json.RawMessage(`{"dps":{"110":3}}`))
	if state.values["freeKB"] != int64(5000000) {
		t.Fatal("low space should retain readable card capacity")
	}
	state.mergeStatus(device, json.RawMessage(`{"dps":{"110":7}}`))
	if len(state.values) != 1 || state.values["cardStatus"] != float64(7) {
		t.Fatalf("loading card retained stale capacity: %v", state.values)
	}
	state.mergeStatus(device, json.RawMessage(`{"dps":{"109":"30000000|25000000|5000000"}}`))
	if len(state.values) != 1 {
		t.Fatal("standalone capacity update restored capacity while the card was unavailable")
	}
	state.update(json.RawMessage(`{"dps":{"109":"30000000|25000000|5000000","110":5}}`))
	if len(state.values) != 1 || state.values["cardStatus"] != float64(5) {
		t.Fatal("full device reply reported capacity from an unavailable card")
	}
	state.mergeStatus(device, json.RawMessage(`{"dps":{"109":"32000000|2000000|30000000","110":1}}`))
	if state.values["totalKB"] != int64(32000000) || state.values["usedKB"] != int64(2000000) {
		t.Fatalf("new card capacity unavailable: %v", state.values)
	}
}

func TestSDRecordingEditsRequireCurrentUsableCardStatus(t *testing.T) {
	const disable = `{"field":"cardRecording","expected":true,"value":false}`
	const continuous = `{"field":"cardMode","expected":"1","value":"2"}`
	for _, report := range []struct {
		name   string
		status string
		usable bool
	}{
		{"ready", `,"110":1`, true},
		{"low space", `,"110":3`, true},
		{"card error", `,"110":2`, false},
		{"formatting", `,"110":4`, false},
		{"missing card", `,"110":5`, false},
		{"waiting", `,"110":7`, false},
		{"not reported", "", false},
	} {
		t.Run(report.name, func(t *testing.T) {
			raw := json.RawMessage(`{"dps":{"150":true,"151":"1"` + report.status + `}}`)
			// The UI first sees a usable card. The write must recheck the active
			// device even when that older snapshot advertised the edit.
			device := &fakeLiveDevice{raw: raw}
			s := &cameraSettings{}
			s.bind(device)
			s.update(json.RawMessage(`{"dps":{"110":1,"150":true,"151":"1"}}`))
			for _, edit := range []string{disable, continuous} {
				code, _ := testSettingsCall(s, "/settings", edit, "")
				if report.usable && code != 200 || !report.usable && code != 409 {
					t.Fatalf("recording edit returned %d for %s", code, report.name)
				}
			}
			wantWrites := 0
			if report.usable {
				wantWrites = 2
			}
			if device.writes != wantWrites {
				t.Fatalf("recording edits sent %d writes, want %d", device.writes, wantWrites)
			}
			response := httptest.NewRecorder()
			s.serve(response)
			var snapshot struct{ Editable []string }
			if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"cardRecording", "cardMode"} {
				if slices.Contains(snapshot.Editable, key) != report.usable {
					t.Fatalf("%s editability for %s does not match the current card", key, report.name)
				}
			}
		})
	}
}

func TestMonaiAIFieldsKeepCoupledSettingsReadOnly(t *testing.T) {
	raw := []byte(`{"dps":{"235":true,"239":false,"241":0,"245":true,"250":"{\"sen\":1,\"detectionOpen\":true,\"humOpen\":false}","251":"{\"faceCover\":1,\"faceMiss\":0,\"mode\":0}"}}`)
	points := parsePoints(raw)
	values := points.values()
	if values["trackingActive"] != false || values["covered"] != true || values["missing"] != false ||
		values["fenceEnabled"] != true || values["faceMode"] != float64(0) || values["sleepDetection"] != false {
		t.Fatalf("unexpected normalized AI values: %v", values)
	}
	id, data, err := points.mutation("detectionOverlay", true, false)
	if err != nil || id != "245" || data != false {
		t.Fatal("overlay did not produce a standalone boolean change")
	}
	id, data, err = points.mutation("crySensitivity", float64(1), float64(2))
	if err != nil || id != "250" || !strings.Contains(data.(string), `"sen":2`) ||
		!strings.Contains(data.(string), `"detectionOpen":true`) {
		t.Fatal("cry sensitivity edit changed a sibling setting or wrote the wrong type")
	}
	if deviceFields["trackingActive"].writable {
		t.Error("compatibility tracking flag advertised writable")
	}
}

func TestSleepDetectionChangesWithoutEditingPrivacyScheduleOrTracking(t *testing.T) {
	const original = `{"dps":{"105":false,"239":false,"241":2,"249":"{\"open\":false,\"startTime\":72000,\"endTime\":25200}"}}`
	device := &fakeLiveDevice{raw: json.RawMessage(original)}
	state := &cameraSettings{}
	state.bind(device)
	const turnOn = `{"field":"sleepDetection","expected":false,"value":true}`
	const turnOff = `{"field":"sleepDetection","expected":true,"value":false}`
	if code, _ := testSettingsCall(state, "/settings", turnOn, ""); code != 409 || device.writes != 0 {
		t.Fatal("enabled sleep detection while tracking was active")
	}
	points := parsePoints(device.raw)
	delete(points, "241")
	if _, _, err := points.mutation("sleepDetection", false, true); err == nil {
		t.Fatal("enabled sleep detection with unreported tracking status")
	}
	points["241"] = json.RawMessage("0")
	device.raw, _ = json.Marshal(map[string]any{"dps": points})
	if code, reply := testSettingsCall(state, "/settings", turnOn, ""); code != 200 ||
		!strings.Contains(reply, `"sleepDetection":true`) {
		t.Fatalf("sleep detection did not read back as on: %d", code)
	}
	if code, reply := testSettingsCall(state, "/settings", turnOff, ""); code != 200 ||
		!strings.Contains(reply, `"sleepDetection":false`) {
		t.Fatalf("sleep detection did not read back as off: %d", code)
	}
	final := parsePoints(device.raw)
	if device.writes != 2 || string(final["105"]) != "false" || string(final["241"]) != "0" ||
		string(final["249"]) != string(points["249"]) {
		t.Fatal("sleep detection edit changed manual privacy, tracking, or the privacy schedule")
	}
}

func TestFaceAlertEditsPreserveRelatedCameraSettings(t *testing.T) {
	device := &fakeLiveDevice{raw: json.RawMessage(`{"dps":{"239":false,"241":1,"251":"{\"faceCover\":0,\"faceMiss\":0,\"mode\":1,\"other\":37}"}}`)}
	state := &cameraSettings{}
	state.bind(device)
	const enableCover = `{"field":"covered","expected":false,"value":true}`
	if code, _ := testSettingsCall(state, "/settings", enableCover, ""); code != 409 || device.writes != 0 {
		t.Fatal("allowed the first face alert with tracking enabled")
	}
	device.raw = json.RawMessage(`{"dps":{"239":false,"241":0,"251":"{\"faceCover\":0,\"faceMiss\":0,\"mode\":1,\"other\":37}"}}`)
	if code, reply := testSettingsCall(state, "/settings", enableCover, ""); code != 200 ||
		device.writes != 1 || !strings.Contains(reply, `"covered":true`) {
		t.Fatalf("face alert change did not receive a matching readback: %d", code)
	}
	points := parsePoints(device.raw)
	if string(points["239"]) != "false" || string(points["241"]) != "0" ||
		string(points.nested("251")["faceCover"]) != "1" || string(points.nested("251")["faceMiss"]) != "0" ||
		string(points.nested("251")["other"]) != "37" {
		t.Fatal("face alert changed another setting or used the wrong wire type")
	}
	const afterSleep = `{"field":"faceMode","expected":1,"value":0}`
	if code, _ := testSettingsCall(state, "/settings", afterSleep, ""); code != 409 || device.writes != 1 {
		t.Fatal("allowed a mode change that would require turning on sleep detection")
	}
	points["239"] = json.RawMessage("true")
	id, _, err := points.mutation("faceMode", float64(1), float64(0))
	if id != "251" || err != nil {
		t.Fatal("blocked after-sleep mode with sleep detection already on")
	}
}

func TestTrackingTargetPreservesOtherAISettings(t *testing.T) {
	legacy := parsePoints(json.RawMessage(`{"dps":{"241":2,"235":false,"239":false,"251":"{\"faceCover\":0,\"faceMiss\":0}"}}`))
	if values := legacy.values(); values["trackingTarget"] != float64(2) || values["trackingActive"] != true {
		t.Fatalf("legacy target not reported: %v", values)
	}
	id, value, err := legacy.mutation("trackingTarget", float64(2), float64(1))
	if id != "241" || value != float64(1) || err != nil {
		t.Fatal("legacy mode did not produce a standalone numeric update")
	}
	legacy["235"] = json.RawMessage(`true`)
	if _, _, err := legacy.mutation("trackingTarget", float64(2), float64(1)); err == nil {
		t.Fatal("accepted enabling tracking with the fence on")
	}
	delete(legacy, "239")
	legacy["235"] = json.RawMessage(`false`)
	if _, _, err := legacy.mutation("trackingTarget", float64(2), float64(1)); err == nil {
		t.Fatal("accepted enabling tracking without current sleep status")
	}
	if id, data, err := legacy.mutation("trackingTarget", float64(2), float64(0)); err != nil || id != "241" || data != float64(0) {
		t.Fatal("turning tracking off was blocked")
	}

	v2 := parsePoints(json.RawMessage(`{"dps":{"253":"{\"hfV2\":true}","241":1,"235":false,"239":false,"251":"{\"faceCover\":0,\"faceMiss\":0}","250":"{\"hfOpen\":true,\"hfMode\":2,\"sen\":1}"}}`))
	if values := v2.values(); values["trackingTarget"] != float64(2) {
		t.Fatalf("V2 target did not override the legacy field: %v", values)
	}
	id, value, err = v2.mutation("trackingTarget", float64(2), float64(0))
	if id != "250" || value != `{"hfMode":1,"hfOpen":false,"sen":1}` || err != nil {
		t.Fatal("V2 update did not preserve the sibling cry configuration")
	}

	device := &fakeLiveDevice{}
	state := &cameraSettings{}
	state.bind(device)
	state.store(v2)
	state.mergeStatus(device, json.RawMessage(`{"dps":{"241":0,"250":"{\"hfOpen\":true,\"hfMode\":1}"}}`))
	if state.values["trackingTarget"] != float64(1) || state.values["crySensitivity"] != float64(1) {
		t.Fatal("V2 partial readback selected legacy mode or discarded sibling fields")
	}
	state.mergeStatus(device, json.RawMessage(`{"dps":{"253":"{\"hfV2\":false}"}}`))
	if state.values["trackingTarget"] != nil || state.values["trackingActive"] != nil {
		t.Fatal("a capability switch exposed a stale target from the previous setting source")
	}
	state.mergeStatus(device, json.RawMessage(`{"dps":{"241":2}}`))
	if state.values["trackingTarget"] != float64(2) {
		t.Fatal("target unavailable after the legacy source reported it")
	}
}

func TestTrackingConfirmationMatchesFreshPrerequisitesAndReadback(t *testing.T) {
	const initial = `{"dps":{"241":0,"235":true,"239":true,"251":"{\"faceCover\":1,\"faceMiss\":0,\"mode\":0,\"other\":8}"}}`
	const edit = `{"field":"trackingTarget","expected":0,"value":2,"disable":["fenceEnabled","sleepDetection","covered"]}`
	device := &fakeLiveDevice{raw: json.RawMessage(initial)}
	state := &cameraSettings{}
	state.bind(device)
	for _, invalid := range []string{
		`{"field":"trackingTarget","expected":0,"value":2}`,
		`{"field":"trackingTarget","expected":0,"value":2,"disable":["sleepDetection","covered"]}`,
		`{"field":"trackingTarget","expected":0,"value":2,"disable":["fenceEnabled","sleepDetection","missing"]}`,
	} {
		if code, _ := testSettingsCall(state, "/settings", invalid, ""); code != 409 || device.writes != 0 {
			t.Fatalf("unconfirmed or stale prerequisites reached the camera: %d", code)
		}
	}
	if code, _ := testSettingsCall(state, "/settings", edit, ""); code != 200 || device.writes != 1 {
		t.Fatalf("confirmed tracking transition did not complete in one request: %d", code)
	}
	points := parsePoints(device.raw)
	if points.values()["trackingTarget"] != float64(2) || string(points.nested("251")["other"]) != "8" ||
		string(points.nested("251")["mode"]) != "0" {
		t.Fatal("combined tracking change lost a sibling or used the wrong mode")
	}
	device.raw = json.RawMessage(initial)
	device.ignorePoint = "239"
	if code, _ := testSettingsCall(state, "/settings", edit, ""); code != 502 || device.writes != 2 {
		t.Fatalf("partial readback was reported as a success or automatically replayed: %d", code)
	}
	v2 := parsePoints(json.RawMessage(`{"dps":{"235":false,"239":true,"241":1,"250":"{\"hfOpen\":false,\"hfMode\":1,\"sen\":2}","251":"{\"faceCover\":0,\"faceMiss\":0}","253":"{\"hfV2\":true}"}}`))
	change, err := v2.confirmedTrackingMutation(0, 2, []string{"sleepDetection"})
	if err != nil || len(change) != 2 || change["239"] != false ||
		change["250"] != `{"hfMode":2,"hfOpen":true,"sen":2}` {
		t.Fatalf("V2 combined change did not preserve cry settings or used the legacy point: %v", err)
	}
}

func TestFencePolygonUsesNormalizedCoordinatesAndIsReadOnly(t *testing.T) {
	points := parsePoints(json.RawMessage(`{"dps":{"237":"[0.12,0.1,0.77,0.3,1,0.92,0.08,0.8]"}}`))
	got, _ := points.values()["fencePolygon"].([]int)
	if !slices.Equal(got, []int{1200, 1000, 7700, 3000, 10000, 9200, 800, 8000}) {
		t.Fatalf("unexpected boundary: %v", got)
	}
	for _, invalid := range []string{"[]", "[0,0,1,0,1]", "[null,0,1,0,1,1]",
		"[-0.01,0,1,0,1,1]", "[0,0,1,0,1.01,1]", "[0,0,0.5,0.5,1,1]"} {
		wire, _ := json.Marshal(invalid)
		if (devicePoints{"237": wire}).fencePolygon() != nil {
			t.Fatalf("accepted invalid boundary: %s", invalid)
		}
	}
	if _, _, err := points.mutation("fencePolygon", got, got); err == nil {
		t.Fatal("accepted a region preview as a settings write")
	}
}

func TestFenceDraftCreatesAndVerifiesAnActiveBoundary(t *testing.T) {
	const raw = `{"dps":{"103":false,"235":false,"236":2,"237":"[]","241":0}}`
	const edit = `{"field":"fenceRegion","expected":{"points":null,"enabled":false,"sensitivity":2,"rotate":false},"value":{"points":[1000,1000,6000,1000,6000,7000,1000,7000],"enabled":true,"sensitivity":2,"rotate":false}}`
	device := &fakeLiveDevice{raw: json.RawMessage(raw)}
	state := &cameraSettings{}
	state.bind(device)
	stale := strings.Replace(edit, `"rotate":false`, `"rotate":true`, 2)
	bad := strings.Replace(edit, "6000,7000,1000,7000", "6000,1000,1000,1000", 1)
	if code, _ := testSettingsCall(state, "/settings", stale, ""); code != 409 {
		t.Fatalf("stale rotation was not rejected: %d", code)
	}
	if code, _ := testSettingsCall(state, "/settings", bad, ""); code != 400 || device.writes != 0 {
		t.Fatalf("degenerate boundary was not rejected: %d", code)
	}
	if code, _ := testSettingsCall(state, "/settings", edit, ""); code != 200 || device.writes != 1 {
		t.Fatalf("boundary creation did not confirm one grouped write: %d", code)
	}
	points := parsePoints(device.raw)
	if string(points["237"]) != `"[0.1,0.1,0.6,0.1,0.6,0.7,0.1,0.7]"` ||
		string(points["235"]) != "true" || string(points["236"]) != "2" || string(points["241"]) != "0" {
		t.Fatal("boundary was not normalized, enabled, or isolated from tracking")
	}
	if code, _ := testSettingsCall(state, "/settings", edit, ""); code != 409 || device.writes != 1 {
		t.Fatal("accepted a stale empty boundary")
	}
	const turnOff = `{"field":"fenceEnabled","expected":true,"value":false}`
	if code, _ := testSettingsCall(state, "/settings", turnOff, ""); code != 200 ||
		string(parsePoints(device.raw)["237"]) != string(points["237"]) {
		t.Fatal("turning the fence off lost its saved boundary")
	}
}

func TestFenceSensitivityOnlyChangesTheReportedLevel(t *testing.T) {
	points := parsePoints(json.RawMessage(`{"dps":{"235":true,"236":2,"237":"[0.1,0.2]","241":0}}`))
	if points.values()["fenceSensitivity"] != float64(2) {
		t.Fatal("did not read reported fence sensitivity")
	}
	id, value, err := points.mutation("fenceSensitivity", float64(2), float64(3))
	if err != nil || id != "236" || value != float64(3) {
		t.Fatalf("expected only integer DP 236, got %s=%v, %v", id, value, err)
	}
	for _, invalid := range []any{float64(0), float64(4), 2.5, true, "3"} {
		if _, _, err := points.mutation("fenceSensitivity", float64(2), invalid); err == nil {
			t.Errorf("accepted invalid sensitivity %v", invalid)
		}
	}
	if _, _, err := points.mutation("fenceSensitivity", float64(1), float64(3)); err == nil {
		t.Fatal("accepted stale sensitivity")
	}
}

func TestReportedPTZPositionIsAtomicAndReadOnly(t *testing.T) {
	p := devicePoints{}
	p["232"], _ = json.Marshal("12.5, -8.75")
	values := p.values()
	if values["cameraPan"] != 12.5 || values["cameraTilt"] != -8.75 {
		t.Fatal("position was not decoded from the pair")
	}
	for _, field := range []string{"cameraPan", "cameraTilt"} {
		if _, _, err := p.mutation(field, 12.5, 13.0); err == nil {
			t.Fatal("reported position accepted as a movement command")
		}
	}
	for _, value := range []string{"5,", "1,2,3", "NaN,0", "0,Inf", "10001,0", "bad"} {
		p["232"], _ = json.Marshal(value)
		if len(p.values()) != 0 {
			t.Fatalf("discard malformed position as a pair: %s", value)
		}
	}
}

func TestPartialSettingsStatusOnlyUpdatesCurrentSession(t *testing.T) {
	s := &cameraSettings{}
	first := &fakeLiveDevice{}
	second := &fakeLiveDevice{}
	s.bind(first)
	s.update(json.RawMessage(`{"dps":{"101":false,"104":true,"250":"{\"sen\":1,\"humOpen\":true}"}}`))
	s.mergeStatus(first, json.RawMessage(`{"dps":{"101":true,"250":"{\"sen\":2}"}}`))
	w := httptest.NewRecorder()
	s.serve(w)
	var snapshot struct{ Values map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Values["indicator"] != true || snapshot.Values["watermark"] != true ||
		snapshot.Values["crySensitivity"] != float64(2) || snapshot.Values["coo"] != true {
		t.Fatalf("status discarded or overwrote sibling values: %v", snapshot.Values)
	}
	s.bind(nil)
	s.bind(second)
	s.mergeStatus(first, json.RawMessage(`{"dps":{"101":true}}`))
	w = httptest.NewRecorder()
	s.serve(w)
	if w.Code != 204 {
		t.Fatal("previous connection repopulated settings after reconnect")
	}
}

func TestScheduleWindowWritesBothTimesAndPreservesSettings(t *testing.T) {
	device := &fakeLiveDevice{raw: json.RawMessage(`{"dps":{"249":"{\"open\":false,\"startTime\":72000,\"endTime\":25259,\"other\":true}","250":"{\"comfortOpen\":false,\"startTime\":\"19:00\",\"endTime\":\"08:30\"}"}}`)}
	s := &cameraSettings{}
	s.bind(device)
	const update = `{"field":"sleepWindow","expected":{"start":"20:00","end":"07:00"},"value":{"start":"21:30","end":"07:00"}}`
	code, reply := testSettingsCall(s, "/settings", update, "")
	if code != 200 || device.writes != 1 || !strings.Contains(reply, `"sleepWindow":{"end":"07:00","start":"21:30"}`) {
		t.Fatalf("window readback failed (%d): %s", code, reply)
	}
	p := parsePoints(device.raw)
	object := p.nested("249")
	if string(object["startTime"]) != "77400" || string(object["endTime"]) != "25259" ||
		string(object["open"]) != "false" || string(object["other"]) != "true" {
		t.Fatalf("schedule write did not preserve seconds, switch or unrelated data: %s", p["249"])
	}
	if code, _ := testSettingsCall(s, "/settings", update, ""); code != 409 || device.writes != 1 {
		t.Fatal("accepted stale window")
	}
	window := map[string]any{"start": "19:00", "end": "08:30"}
	next := map[string]any{"start": "20:00", "end": "08:00"}
	id, wire, err := p.mutation("sootheWindow", window, next)
	if err != nil || id != "250" || wire != `{"comfortOpen":false,"endTime":"08:00","startTime":"20:00"}` {
		t.Fatalf("did not preserve legacy clock strings: %v", err)
	}
}

func TestLiveSettingsReadCompareAndVerify(t *testing.T) {
	s := &cameraSettings{}
	const body = `{"field":"watermark","expected":true,"value":false}`
	if status, _ := testSettingsCall(s, "/settings", body, ""); status != 503 {
		t.Fatal("disconnected control accepted")
	}
	device := &fakeLiveDevice{raw: []byte(`{"dps":{"104":true,"160":50,"101":false,"105":false}}`)}
	s.bind(device)
	for _, bad := range []string{
		`{"field":"privacy","expected":false,"value":true}`,
		`{"field":"volume","expected":50,"value":101}`,
		`{"field":"volume","expected":50,"value":2.2}`,
		`{"field":"104","expected":false,"value":true}`,
		`{"field":"watermark","expected":true,"value":0}`,
		`{"field":"watermark","expected":true,"value":false,"dps":{}}`,
		body + body,
	} {
		if status, _ := testSettingsCall(s, "/settings", bad, ""); status != 400 {
			t.Fatal("invalid edit accepted")
		}
	}
	if status, _ := testSettingsCall(s, "/settings", body, "https://foreign.invalid"); status != 403 {
		t.Fatal("origin accepted")
	}
	if device.queryCount != 0 || device.writes != 0 {
		t.Fatal("invalid call reached the camera")
	}
	status, result := testSettingsCall(s, "/settings", body, "")
	if status != 200 || device.writes != 1 || device.queryCount != 2 || !strings.Contains(result, "\"watermark\":false") {
		t.Fatal("missing readback")
	}
	if status, _ := testSettingsCall(s, "/settings", body, ""); status != 409 || device.writes != 1 {
		t.Fatal("outdated write accepted")
	}
	device.fails = true
	if status, _ := testSettingsCall(s, "/settings", "{}", ""); status != 502 {
		t.Fatal("query failed open")
	}
	s.bind(nil)
	w := httptest.NewRecorder()
	s.serve(w)
	if w.Code != 204 {
		t.Fatal("old settings after disconnect")
	}
}

func TestInfraredModesKeepStatusLightAndOtherSettingsIndependent(t *testing.T) {
	device := &fakeLiveDevice{raw: []byte(`{"dps":{"108":"0","101":false,"105":false,"245":true}}`)}
	s := &cameraSettings{}
	s.bind(device)
	previous := "0"
	for i, mode := range []string{"1", "2", "0"} {
		body, _ := json.Marshal(map[string]any{"field": "night", "expected": previous, "value": mode})
		status, _ := testSettingsCall(s, "/settings", string(body), "")
		if status != 200 || device.writes != i+1 || device.queryCount != 2*(i+1) {
			t.Fatalf("infrared mode %s was not verified: status %d, writes %d, reads %d",
				mode, status, device.writes, device.queryCount)
		}
		points := parsePoints(device.raw).values()
		if points["night"] != mode || points["indicator"] != false || points["privacy"] != false ||
			points["detectionOverlay"] != true {
			t.Fatalf("infrared mode %s changed another setting", mode)
		}
		previous = mode
	}
	s.bind(nil)
	s.bind(device)
	status, reply := testSettingsCall(s, "/settings", "{}", "")
	if status != 200 || !strings.Contains(reply, `"night":"0"`) || device.writes != 3 {
		t.Fatal("restored infrared mode was not read back after rebinding")
	}
}

func TestLiveSettingsAckIsNotReadback(t *testing.T) {
	d := &fakeLiveDevice{raw: []byte(`{"dps":{"160":31}}`), ignore: true}
	s := &cameraSettings{}
	s.bind(d)
	if status, _ := testSettingsCall(s, "/settings", `{"field":"volume","expected":31,"value":32}`, ""); status != 502 || d.writes != 1 || d.queryCount != 4 {
		t.Fatal("unverified change reported as successful")
	}
	if status, _ := testSettingsCall(s, "/nudge", `{"direction":"up"}`, ""); status != 204 || d.dir != "0" {
		t.Fatal("missing nudge")
	}
	if status, _ := testSettingsCall(s, "/nudge", `{"direction":"5"}`, ""); status != 400 || d.dir != "0" {
		t.Fatal("arbitrary control allowed")
	}
}

func TestCameraSpeakerVolumeAcceptsZeroAndRestoresPreviousLevel(t *testing.T) {
	device := &fakeLiveDevice{raw: []byte(`{"dps":{"160":31,"250":"{\"comfortOpen\":false}"}}`)}
	state := &cameraSettings{}
	state.bind(device)
	mute := `{"field":"volume","expected":31,"value":0}`
	restore := `{"field":"volume","expected":0,"value":31}`
	if code, reply := testSettingsCall(state, "/settings", mute, ""); code != 200 ||
		!strings.Contains(reply, `"volume":0`) {
		t.Fatalf("zero speaker volume did not read back: %d", code)
	}
	if code, _ := testSettingsCall(state, "/settings", mute, ""); code != 409 || device.writes != 1 {
		t.Fatal("accepted a stale volume change")
	}
	if code, reply := testSettingsCall(state, "/settings", restore, ""); code != 200 ||
		!strings.Contains(reply, `"volume":31`) || device.writes != 2 {
		t.Fatalf("previous speaker volume was not restored: %d", code)
	}
	if parsePoints(device.raw).values()["soothing"] != false {
		t.Fatal("the speaker-volume changes also changed soothing status")
	}
}

func TestCalibrationRequiresConfirmationAndFreshCameraPosition(t *testing.T) {
	state := &cameraSettings{}
	const confirm = `{"confirmed":true}`
	if status, _ := testSettingsCall(state, "/calibrate", confirm, ""); status != 503 {
		t.Fatal("calibration accepted without a camera session")
	}
	device := &fakeLiveDevice{raw: []byte(`{"dps":{"105":false,"232":"10.5,-2.5"}}`)}
	state.bind(device)
	for _, body := range []string{`{}`, `{"confirmed":false}`, `{"confirmed":true,"point":132}`} {
		if status, _ := testSettingsCall(state, "/calibrate", body, ""); status != 400 {
			t.Fatal("invalid calibration request was accepted")
		}
	}
	if status, _ := testSettingsCall(state, "/calibrate", confirm, "https://foreign.invalid"); status != 403 ||
		device.queryCount != 0 || device.writes != 0 {
		t.Fatal("invalid calibration reached the camera")
	}
	device.raw = []byte(`{"dps":{"105":true,"232":"10.5,-2.5"}}`)
	if status, _ := testSettingsCall(state, "/calibrate", confirm, ""); status != 503 || device.writes != 0 {
		t.Fatal("calibrated with privacy enabled")
	}
	device.raw = []byte(`{"dps":{"105":false,"232":"10.5,-2.5"}}`)
	if status, _ := testSettingsCall(state, "/calibrate", confirm, ""); status != 202 || device.writes != 1 {
		t.Fatalf("confirmed calibration command did not return an acknowledgment: %d", status)
	}
	if points := parsePoints(device.raw); string(points["132"]) != "true" || string(points["232"]) != `"10.5,-2.5"` {
		t.Fatal("calibration sent the wrong data point or altered stored position")
	}
}

type blockedSettingDevice struct {
	fakeLiveDevice
	setStarted chan struct{}
	releaseSet chan struct{}
}

func (d *blockedSettingDevice) SetPoints(ctx context.Context, points map[string]any) error {
	body, _ := points["250"].(string)
	if strings.Contains(body, `"detectionOpen":true`) && strings.Contains(body, `"humOpen":false`) {
		close(d.setStarted)
		select {
		case <-d.releaseSet:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return d.fakeLiveDevice.SetPoints(ctx, points)
}

func TestConcurrentSettingsEditsCannotOverwriteSiblingFields(t *testing.T) {
	d := &blockedSettingDevice{
		fakeLiveDevice: fakeLiveDevice{raw: json.RawMessage(`{"dps":{"250":"{\"detectionOpen\":false,\"humOpen\":false}"}}`)},
		setStarted:     make(chan struct{}),
		releaseSet:     make(chan struct{}),
	}
	s := &cameraSettings{}
	s.bind(d)
	first := make(chan int, 1)
	go func() {
		code, _ := testSettingsCall(s, "/settings", `{"field":"cry","expected":false,"value":true}`, "")
		first <- code
	}()
	select {
	case <-d.setStarted:
	case <-time.After(2 * time.Second):
		close(d.releaseSet)
		t.Fatal("first request never reached the device")
	}
	const secondEdit = `{"field":"coo","expected":false,"value":true}`
	code, _ := testSettingsCall(s, "/settings", secondEdit, "")
	close(d.releaseSet)
	firstCode := <-first
	if code != 409 || firstCode != 200 || d.writes != 1 || d.queryCount != 2 {
		t.Fatalf("overlapping edit reached the camera: first=%d, second=%d, reads=%d, writes=%d",
			firstCode, code, d.queryCount, d.writes)
	}
	code, _ = testSettingsCall(s, "/settings", secondEdit, "")
	values := parsePoints(d.raw).values()
	if code != 200 || d.writes != 2 || values["cry"] != true || values["coo"] != true {
		t.Fatal("explicit retry did not preserve both changes")
	}
}

type soothingPlaybackFixture struct {
	fakeLiveDevice
	lastChange map[string]any
}

func (d *soothingPlaybackFixture) SetPoints(_ context.Context, change map[string]any) error {
	d.writes++
	d.lastChange = change
	if !d.ignore {
		points := parsePoints(d.raw)
		points["248"], _ = json.Marshal(`{"status":0,"closeTime":0,"loop":true}`)
		d.raw, _ = json.Marshal(map[string]any{"dps": points})
	}
	return nil
}

func TestSoothingPlaybackStopRequiresFreshActiveStatusAndReadback(t *testing.T) {
	raw := json.RawMessage(`{"dps":{"248":"{\"status\":1,\"title\":\"private-fixture\",\"loop\":true}","250":"{\"comfortOpen\":true}"}}`)
	device := &soothingPlaybackFixture{fakeLiveDevice: fakeLiveDevice{raw: raw, ignore: true}}
	state := &cameraSettings{}
	state.bind(device)
	const stop = `{"field":"soothingPlayback","expected":1,"value":0}`
	for _, body := range []string{
		`{"field":"soothingPlayback","expected":0,"value":1}`,
		`{"field":"soothingPlayback","expected":1,"value":2}`,
		`{"field":"soothingPlayback","expected":1,"value":false}`,
	} {
		if status, _ := testSettingsCall(state, "/settings", body, ""); status != 400 {
			t.Fatalf("unsupported playback request returned %d", status)
		}
	}
	if status, _ := testSettingsCall(state, "/settings", stop, "https://foreign.invalid"); status != 403 ||
		device.queryCount != 0 || device.writes != 0 {
		t.Fatal("an invalid request reached the device")
	}
	if status, _ := testSettingsCall(state, "/settings", `{"field":"soothingPlayback","expected":2,"value":0}`, ""); status != 409 ||
		device.writes != 0 {
		t.Fatal("a stale pause status allowed a playback command")
	}
	if status, _ := testSettingsCall(state, "/settings", stop, ""); status != 502 || device.writes != 1 {
		t.Fatal("an acknowledged stop without fresh readback reported success")
	}
	if len(device.lastChange) != 1 || device.lastChange["248"] != `{"action":2}` {
		t.Fatal("the bridge sent a different operation than the native stop command")
	}
	device.ignore = false
	if status, body := testSettingsCall(state, "/settings", stop, ""); status != 200 ||
		!strings.Contains(body, `"soothingPlayback":0`) || strings.Contains(body, "private-fixture") {
		t.Fatalf("stop readback returned status %d or leaked catalog fields", status)
	}
	if parsePoints(device.raw).values()["soothing"] != true || device.writes != 2 {
		t.Fatal("stop affected automatic soothing or repeated a command")
	}
	if status, _ := testSettingsCall(state, "/settings", stop, ""); status != 409 || device.writes != 2 {
		t.Fatal("an already stopped device accepted the stale request")
	}
}
