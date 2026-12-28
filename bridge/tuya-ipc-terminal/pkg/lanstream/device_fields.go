package lanstream

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Map only typed, understood device fields. The browser never supplies a DP
// number, a JSON path, a protocol command, or a complete settings object.
type settingSpec struct {
	id, member, kind string
	writable         bool
}

var deviceFields = map[string]settingSpec{
	"indicator":        {"101", "", "bool", true},
	"rotate":           {"103", "", "bool", true},
	"watermark":        {"104", "", "bool", true},
	"privacy":          {"105", "", "bool", false},
	"night":            {"108", "", "night", true},
	"volume":           {"160", "", "volume", true},
	"motionTracking":   {"161", "", "bool", true},
	"cardStatus":       {"110", "", "card", false},
	"cardRecording":    {"150", "", "bool", true},
	"cardMode":         {"151", "", "recording", true},
	"fenceEnabled":     {"235", "", "bool", true},
	"fenceRegion":      {"237", "", "fenceRegion", true},
	"fenceSensitivity": {"236", "", "fenceSensitivity", true},
	"sleepDetection":   {"239", "", "bool", true},
	"trackingActive":   {"241", "", "flag", false},
	"trackingTarget":   {"241", "", "tracking", true},
	"detectionOverlay": {"245", "", "bool", true},
	"soothingPlayback": {"248", "status", "soothingPlayback", true},
	"crySensitivity":   {"250", "sen", "sensitivity", true},
	"faceMode":         {"251", "mode", "binary", true},
	"sleepSchedule":    {"249", "open", "bool", true},
	"sleepStart":       {"249", "startTime", "clock", true},
	"sleepEnd":         {"249", "endTime", "clock", true},
	"sleepWindow":      {"249", "", "window", true},
	"cry":              {"250", "detectionOpen", "bool", true},
	"coo":              {"250", "humOpen", "bool", true},
	"soothing":         {"250", "comfortOpen", "bool", true},
	"sootheStart":      {"250", "startTime", "clock", true},
	"sootheEnd":        {"250", "endTime", "clock", true},
	"sootheWindow":     {"250", "", "window", true},
	"covered":          {"251", "faceCover", "faceFlag", true},
	"missing":          {"251", "faceMiss", "faceFlag", true},
}

var clockValue = regexp.MustCompile("^([01][0-9]|2[0-3]):[0-5][0-9]$")
var storageSize = regexp.MustCompile("^[0-9]{1,11}/[0-9]{1,11}/[0-9]{1,11}$")
var pointNumber = regexp.MustCompile("^[0-9]{1,3}$")
var propertyName = regexp.MustCompile("^[a-zA-Z][a-zA-Z_]{0,27}$")

type devicePoints map[string]json.RawMessage

func parsePoints(raw json.RawMessage) devicePoints {
	var reply struct {
		DPS  devicePoints
		Data struct{ DPS devicePoints }
	}
	if len(raw) > 65536 || json.Unmarshal(raw, &reply) != nil {
		return nil
	}
	if reply.DPS != nil {
		return reply.DPS
	}
	return reply.Data.DPS
}

func (p devicePoints) nested(id string) devicePoints {
	var text string
	var data devicePoints
	if json.Unmarshal(p[id], &text) != nil || len(text) > 8192 || json.Unmarshal([]byte(text), &data) != nil {
		return nil
	}
	return data
}

func (spec settingSpec) valid(value any) bool {
	switch spec.kind {
	case "bool", "faceFlag":
		_, ok := value.(bool)
		return ok
	case "volume", "card":
		n, ok := value.(float64)
		if !ok || n != float64(int(n)) {
			return false
		}
		if spec.kind == "card" {
			return (n >= 1 && n <= 5) || n == 7
		}
		return n >= 0 && n <= 100
	case "flag":
		if _, ok := value.(bool); ok {
			return true
		}
		fallthrough
	case "binary", "sensitivity":
		n, ok := value.(float64)
		return ok && (n == 0 || n == 1 || (n == 2 && spec.kind == "sensitivity"))
	case "fenceSensitivity":
		n, ok := value.(float64)
		return ok && (n == 1 || n == 2 || n == 3)
	case "tracking", "soothingPlayback":
		n, ok := value.(float64)
		return ok && (n == 0 || n == 1 || n == 2)
	case "fenceRegion":
		state, ok := value.(map[string]any)
		if !ok || len(state) != 4 {
			return false
		}
		_, hasPoints := state["points"]
		_, hasEnabled := state["enabled"].(bool)
		_, hasRotation := state["rotate"].(bool)
		return hasPoints && hasEnabled && hasRotation && deviceFields["fenceSensitivity"].valid(state["sensitivity"]) &&
			(state["points"] == nil || fencePoints(state["points"]) != nil)
	case "clock":
		text, ok := value.(string)
		return ok && clockValue.MatchString(text)
	case "window":
		window, ok := value.(map[string]any)
		start, startOK := window["start"].(string)
		end, endOK := window["end"].(string)
		return ok && len(window) == 2 && startOK && endOK &&
			clockValue.MatchString(start) && clockValue.MatchString(end)
	case "night":
		return value == "0" || value == "1" || value == "2"
	case "recording":
		return value == "1" || value == "2"
	}
	return false
}

func clockLabel(raw json.RawMessage) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		if clockValue.MatchString(v) {
			return v
		}
	case float64:
		if v >= 0 && v < 86400 && v == math.Trunc(v) {
			n := int(v)
			return fmt.Sprintf("%02d:%02d", n/3600, n%3600/60)
		}
	}
	return ""
}

func encodeClock(current json.RawMessage, next string) json.RawMessage {
	if clockLabel(current) == next {
		return current
	}
	var text string
	if json.Unmarshal(current, &text) == nil {
		return json.RawMessage(strconv.Quote(next))
	}
	hour, _ := strconv.Atoi(next[:2])
	minute, _ := strconv.Atoi(next[3:])
	return json.RawMessage(strconv.Itoa(hour*3600 + minute*60))
}

// The app consumes DP 232 as two signed decimal coordinates. Read the pair
// together and do not infer physical units or an absolute movement command.
func (p devicePoints) position() (float64, float64, bool) {
	var wire string
	if json.Unmarshal(p["232"], &wire) != nil || len(wire) > 64 {
		return 0, 0, false
	}
	parts := strings.Split(wire, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	pan, panErr := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	tilt, tiltErr := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if panErr != nil || tiltErr != nil || math.IsNaN(pan) || math.IsNaN(tilt) ||
		math.Abs(pan) > 10000 || math.Abs(tilt) > 10000 {
		return 0, 0, false
	}
	return pan, tilt, true
}

// DP 237 stores alternating normalized x and y values in a JSON-array string.
func (p devicePoints) fencePolygon() []int {
	var wire string
	var coords []*float64
	if json.Unmarshal(p["237"], &wire) != nil || len(wire) > 512 ||
		json.Unmarshal([]byte(wire), &coords) != nil || len(coords) < 6 ||
		len(coords) > 16 || len(coords)%2 != 0 {
		return nil
	}
	points := make([]int, len(coords))
	for i, value := range coords {
		if value == nil || *value < 0 || *value > 1 {
			return nil
		}
		points[i] = int(math.Round(*value * 10000))
	}
	if !validFencePolygon(points) {
		return nil
	}
	return points
}

func validFencePolygon(points []int) bool {
	area := 0
	for i := 0; i < len(points); i += 2 {
		j := (i + 2) % len(points)
		area += points[i]*points[j+1] - points[j]*points[i+1]
	}
	return area != 0
}

func fencePoints(value any) []int {
	coords, ok := value.([]any)
	if !ok || len(coords) < 6 || len(coords) > 16 || len(coords)%2 != 0 {
		return nil
	}
	points := make([]int, len(coords))
	for i, coord := range coords {
		n, ok := coord.(float64)
		if !ok || n < 0 || n > 10000 || n != math.Trunc(n) {
			return nil
		}
		points[i] = int(n)
	}
	if !validFencePolygon(points) {
		return nil
	}
	type vertex struct{ x, y int }
	vertices := make([]vertex, 0, len(points)/2)
	for i := 0; i < len(points); i += 2 {
		point := vertex{points[i], points[i+1]}
		if slices.Contains(vertices, point) {
			return nil
		}
		vertices = append(vertices, point)
	}
	orientation := func(a, b, c vertex) int {
		return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	}
	onSegment := func(a, b, c vertex) bool {
		return min(a.x, b.x) <= c.x && c.x <= max(a.x, b.x) &&
			min(a.y, b.y) <= c.y && c.y <= max(a.y, b.y)
	}
	for i, a := range vertices {
		b := vertices[(i+1)%len(vertices)]
		for j := i + 2; j < len(vertices); j++ {
			if i == 0 && j == len(vertices)-1 {
				continue
			}
			c, d := vertices[j], vertices[(j+1)%len(vertices)]
			ac, ad := orientation(a, b, c), orientation(a, b, d)
			ca, cb := orientation(c, d, a), orientation(c, d, b)
			if (ac != 0 && ad != 0 && (ac < 0) != (ad < 0) && ca != 0 && cb != 0 && (ca < 0) != (cb < 0)) ||
				(ac == 0 && onSegment(a, b, c)) || (ad == 0 && onSegment(a, b, d)) ||
				(ca == 0 && onSegment(c, d, a)) || (cb == 0 && onSegment(c, d, b)) {
				return nil
			}
		}
	}
	return points
}

func (p devicePoints) fenceRegion(values map[string]any, polygon []int) map[string]any {
	var wire *string
	if json.Unmarshal(p["237"], &wire) != nil || wire == nil {
		return nil
	}
	var points any
	if polygon != nil {
		coords := make([]any, len(polygon))
		for i, coord := range polygon {
			coords[i] = float64(coord)
		}
		points = coords
	} else if text := strings.TrimSpace(*wire); text != "" && text != "[]" {
		// Unknown geometry must never be treated as a blank fence.
		return nil
	}
	region := map[string]any{
		"points": points, "enabled": values["fenceEnabled"], "sensitivity": values["fenceSensitivity"], "rotate": values["rotate"],
	}
	if !deviceFields["fenceRegion"].valid(region) {
		return nil
	}
	return region
}

func (p devicePoints) fenceMutation(expected, next map[string]any) (map[string]any, error) {
	values := p.values()
	points := fencePoints(next["points"])
	if values["trackingActive"] != false || !reflect.DeepEqual(values["fenceRegion"], expected) ||
		points == nil || next["enabled"] != true || next["rotate"] != expected["rotate"] ||
		next["sensitivity"] != expected["sensitivity"] {
		return nil, errors.New("fence settings changed or unavailable")
	}
	coords := make([]float64, len(points))
	for i, point := range points {
		coords[i] = float64(point) / 10000
	}
	body, err := json.Marshal(coords)
	if err != nil {
		return nil, err
	}
	return map[string]any{"235": true, "236": next["sensitivity"], "237": string(body)}, nil
}

func (p devicePoints) followV2() bool {
	capabilities := p.nested("253")
	if capabilities == nil {
		_ = json.Unmarshal(p["253"], &capabilities)
	}
	var enabled bool
	return json.Unmarshal(capabilities["hfV2"], &enabled) == nil && enabled
}

func (p devicePoints) trackingTarget(v2 bool) (float64, bool) {
	raw := p["241"]
	if v2 {
		object := p.nested("250")
		var open any
		if json.Unmarshal(object["hfOpen"], &open) != nil {
			return 0, false
		}
		enabled, ok := open.(bool)
		if !ok {
			return 0, false
		}
		if !enabled {
			return 0, true
		}
		raw = object["hfMode"]
	}
	var mode any
	if json.Unmarshal(raw, &mode) != nil || !deviceFields["trackingTarget"].valid(mode) {
		return 0, false
	}
	target := mode.(float64)
	return target, !v2 || target > 0
}

func (p devicePoints) values() map[string]any {
	return p.valuesForTracking(p.followV2())
}

func (p devicePoints) valuesForTracking(v2 bool) map[string]any {
	values := map[string]any{}
	for name, spec := range deviceFields {
		if spec.kind == "tracking" || spec.kind == "fenceRegion" || (v2 && name == "trackingActive") {
			continue
		}
		if spec.kind == "window" {
			object := p.nested(spec.id)
			start, end := clockLabel(object["startTime"]), clockLabel(object["endTime"])
			if start != "" && end != "" {
				values[name] = map[string]any{"start": start, "end": end}
			}
			continue
		}
		data := p[spec.id]
		if spec.member != "" {
			data = p.nested(spec.id)[spec.member]
		}
		if spec.kind == "clock" {
			if label := clockLabel(data); label != "" {
				values[name] = label
			}
			continue
		}
		var value any
		if json.Unmarshal(data, &value) == nil {
			if n, ok := value.(float64); ok && (n == 0 || n == 1) && (spec.kind == "flag" || spec.kind == "faceFlag") {
				value = n == 1
			}
			if spec.valid(value) {
				values[name] = value
			}
		}
	}
	if mode, ok := p.trackingTarget(v2); ok {
		values["trackingActive"] = mode > 0
		values["trackingTarget"] = mode
	}
	if pan, tilt, ok := p.position(); ok {
		values["cameraPan"] = pan
		values["cameraTilt"] = tilt
	}
	polygon := p.fencePolygon()
	if polygon != nil {
		values["fencePolygon"] = polygon
	}
	if region := p.fenceRegion(values, polygon); region != nil {
		values["fenceRegion"] = region
	}
	var size string
	if json.Unmarshal(p["109"], &size) == nil {
		delimiter := "/"
		if strings.Contains(size, "|") {
			delimiter = "|"
		}
		parts := strings.SplitN(size, delimiter, 4)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) != 3 || !storageSize.MatchString(strings.Join(parts, "/")) {
			return values
		}
		total, _ := strconv.ParseInt(parts[0], 10, 64)
		used, _ := strconv.ParseInt(parts[1], 10, 64)
		free, _ := strconv.ParseInt(parts[2], 10, 64)
		if total > 0 && used <= total && free <= total && used+free <= total+1024 {
			values["totalKB"] = total
			values["usedKB"] = used
			values["freeKB"] = free
		}
	}
	return values
}

func writableDeviceField(field string, values map[string]any) bool {
	if !deviceFields[field].writable {
		return false
	}
	if field == "cardRecording" || field == "cardMode" {
		status := values["cardStatus"]
		return status == float64(1) || status == float64(3)
	}
	switch field {
	case "soothingPlayback":
		return values[field] == float64(1) || values[field] == float64(2)
	case "fenceRegion":
		return values["trackingActive"] == false
	case "fenceEnabled":
		return values[field] == true || (values["trackingActive"] == false && values["fencePolygon"] != nil)
	case "sleepDetection":
		// The app asks to turn tracking off when enabling sleep detection.
		return values["sleepDetection"] == true || values["trackingActive"] == false
	case "covered", "missing":
		if values[field] == true {
			return true
		}
		mode := values["faceMode"]
		if mode != float64(1) && (mode != float64(0) || values["sleepDetection"] != true) {
			return false
		}
		// Enabling the first face alert can disable tracking in the native app.
		other := "missing"
		if field == "missing" {
			other = "covered"
		}
		return values[other] == true || (values[other] == false && values["trackingActive"] == false)
	case "faceMode":
		// After-sleep mode can enable the separate sleep detector in the app.
		return values["faceMode"] == float64(0) || values["sleepDetection"] == true ||
			(values["covered"] == false && values["missing"] == false)
	}
	return true
}

var trackingDependencies = [...]string{"fenceEnabled", "sleepDetection", "covered", "missing"}

func trackingConflicts(values map[string]any) ([]string, bool) {
	var conflicts []string
	for _, field := range trackingDependencies {
		enabled, reported := values[field].(bool)
		if !reported {
			return nil, false
		}
		if enabled {
			conflicts = append(conflicts, field)
		}
	}
	return conflicts, true
}

func (p devicePoints) trackingPoint(mode float64) (string, any, error) {
	if !p.followV2() {
		return "241", mode, nil
	}
	object := p.nested("250")
	object["hfOpen"] = json.RawMessage(strconv.FormatBool(mode > 0))
	object["hfMode"] = json.RawMessage(strconv.Itoa(max(1, int(mode))))
	body, err := json.Marshal(object)
	return "250", string(body), err
}

func (p devicePoints) confirmedTrackingMutation(expected, next float64, disable []string) (map[string]any, error) {
	values := p.values()
	conflicts, known := trackingConflicts(values)
	if values["trackingTarget"] != expected || !known || len(conflicts) != len(disable) {
		return nil, errors.New("tracking prerequisites changed")
	}
	for _, field := range conflicts {
		if !slices.Contains(disable, field) {
			return nil, errors.New("tracking prerequisites changed")
		}
	}
	id, value, err := p.trackingPoint(next)
	if err != nil {
		return nil, err
	}
	change := map[string]any{id: value}
	for _, field := range []string{"fenceEnabled", "sleepDetection"} {
		if values[field] == true {
			change[deviceFields[field].id] = false
		}
	}
	if values["covered"] == true || values["missing"] == true {
		face := p.nested("251")
		face["faceCover"] = json.RawMessage("0")
		face["faceMiss"] = json.RawMessage("0")
		body, err := json.Marshal(face)
		if err != nil {
			return nil, err
		}
		change["251"] = string(body)
	}
	return change, nil
}

func (p devicePoints) mutation(field string, expected, next any) (string, any, error) {
	spec, ok := deviceFields[field]
	if !ok || !spec.writable || !spec.valid(expected) || !spec.valid(next) || reflect.DeepEqual(next, expected) {
		return "", nil, errors.New("unsupported change")
	}
	values := p.values()
	current, exists := values[field]
	if !exists || !writableDeviceField(field, values) || !reflect.DeepEqual(current, expected) {
		return "", nil, errors.New("setting changed or unavailable")
	}
	if field == "trackingTarget" {
		conflicts, known := trackingConflicts(values)
		if next != float64(0) && (!known || len(conflicts) > 0) {
			return "", nil, errors.New("tracking conflicts with active or unreported camera features")
		}
		return p.trackingPoint(next.(float64))
	}
	if field == "soothingPlayback" {
		if next != float64(0) {
			return "", nil, errors.New("only soothing playback stop is supported")
		}
		return spec.id, `{"action":2}`, nil
	}
	if spec.member == "" && spec.kind != "window" {
		return spec.id, next, nil
	}
	object := p.nested(spec.id)
	if object == nil {
		return "", nil, errors.New("missing settings object")
	}
	switch spec.kind {
	case "window":
		window := next.(map[string]any)
		object["startTime"] = encodeClock(object["startTime"], window["start"].(string))
		object["endTime"] = encodeClock(object["endTime"], window["end"].(string))
	case "clock":
		object[spec.member] = encodeClock(object[spec.member], next.(string))
	case "faceFlag":
		object[spec.member] = json.RawMessage("0")
		if next == true {
			object[spec.member] = json.RawMessage("1")
		}
	default:
		encoded, err := json.Marshal(next)
		if err != nil {
			return "", nil, err
		}
		object[spec.member] = encoded
	}
	body, err := json.Marshal(object)
	if err != nil {
		return "", nil, err
	}
	return spec.id, string(body), nil
}

// Capability diagnostics stay on the bridge. Return structure, not raw
// messages, identifiers, free text, locations, filenames or media.
func (p devicePoints) shape() map[string]any {
	fields := map[string]any{}
	for id, v := range p {
		if !pointNumber.MatchString(id) {
			continue
		}
		shape := func(value json.RawMessage) string {
			if len(value) == 0 {
				return "absent"
			}
			switch value[0] {
			case '"':
				var code string
				if json.Unmarshal(value, &code) == nil && len(code) == 1 && code[0] >= '0' && code[0] <= '9' {
					return "enum " + code
				}
				return "text"
			case 't', 'f':
				return "boolean"
			case '{':
				return "object"
			case '[':
				return "array"
			default:
				if len(value) == 1 && value[0] >= '0' && value[0] <= '9' {
					return "integer " + string(value)
				}
				return "other"
			}
		}
		if properties := p.nested(id); len(properties) > 0 {
			public := map[string]string{}
			for k, property := range properties {
				if propertyName.MatchString(k) && len(public) < 24 {
					public[k] = shape(property)
				}
			}
			fields[id] = public
		} else {
			fields[id] = shape(v)
		}
	}
	return fields
}
