package lanstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tuya-ipc-terminal/pkg/lanmedia"
)

type calendarReadFixture struct {
	onRead func()
}

func (c calendarReadFixture) Days(context.Context, time.Time) ([]int, error) {
	if c.onRead != nil {
		c.onRead()
	}
	return []int{1}, nil
}

func (c calendarReadFixture) Clips(_ context.Context, day time.Time) ([]lanmedia.RecordingClip, error) {
	if c.onRead != nil {
		c.onRead()
	}
	return []lanmedia.RecordingClip{{Start: day.Unix(), End: day.Add(time.Minute).Unix()}}, nil
}

func TestRecordingCalendarDiscardsReplacedSessionReply(t *testing.T) {
	for _, path := range []string{"/recordings?month=2026-02", "/recordings?day=2026-02-01"} {
		t.Run(path, func(t *testing.T) {
			settings := &cameraSettings{}
			handler := controlHandler(4, make(chan int, 1), settings)
			read := func() *httptest.ResponseRecorder {
				request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:10001"+path, nil)
				request.Header.Set("X-Monai-Control", "desktop")
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				return response
			}
			settings.bindCalendar(calendarReadFixture{onRead: func() {
				settings.bindCalendar(nil)
			}})
			if reply := read(); reply.Code != http.StatusServiceUnavailable {
				t.Fatalf("calendar returned %d for a reply from a disconnected session", reply.Code)
			}

			settings.bindCalendar(calendarReadFixture{onRead: func() {
				settings.bindCalendar(calendarReadFixture{})
			}})
			if reply := read(); reply.Code != http.StatusServiceUnavailable {
				t.Fatalf("calendar returned %d for a reply from a replaced session", reply.Code)
			}
			if reply := read(); reply.Code != http.StatusOK {
				t.Fatalf("calendar did not recover on the new session, returned %d", reply.Code)
			}
		})
	}
}

func TestCameraSettings(t *testing.T) {
	s := &cameraSettings{}
	h := controlHandler(4, make(chan int, 1), s)
	read := func(origin string) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://127.0.0.1:10001/settings", nil)
		r.Header.Set("Origin", origin)
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	s.update([]byte(`{"data":{"dps":{"104":false,"160":71,"250":"{\"detectionOpen\":true,\"comfortOpen\":false}","251":"{\"faceCover\":\"private\"}","other":"private"}}}`))
	code, body := read("")
	if code != 200 || strings.Contains(body, "private") || !strings.Contains(body, `"cry":true`) || !strings.Contains(body, `"volume":71`) || !strings.Contains(body, `"soothing":false`) {
		t.Fatal("snapshot mismatch")
	}
	if code, _ := read("https://example.org"); code != 403 {
		t.Fatal("foreign origin accepted")
	}
	for _, bad := range []string{"", `{"dps":{"160":101,"251":"bad"}}`, `{"dps":{"160":1.5}}`} {
		s.update([]byte(bad))
		if code, _ := read(""); code != 204 {
			t.Fatal("stale or invalid data")
		}
	}
}

type speakerCheckFixture struct {
	calendarReadFixture
	check func() error
}

func (f speakerCheckFixture) CheckSpeaker(context.Context) error {
	return f.check()
}

func TestSpeakerCheckRequiresDesktopConfirmationAndCurrentSession(t *testing.T) {
	settings := &cameraSettings{}
	handler := controlHandler(4, make(chan int, 1), settings)
	run := func(method, host, origin, header, body string) int {
		request := httptest.NewRequest(method, "http://"+host+"/speaker-check", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Monai-Control", header)
		request.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	calls := 0
	settings.bindCalendar(speakerCheckFixture{check: func() error {
		calls++
		return nil
	}})
	const loopback = "127.0.0.1:10001"
	const confirmed = `{"confirmed":true}`
	for _, tc := range []struct {
		method, host, origin, header, body string
		status                             int
	}{
		{"GET", loopback, "", "desktop", confirmed, 405},
		{"POST", "camera.invalid:10001", "", "desktop", confirmed, 403},
		{"POST", loopback, "https://site.invalid", "desktop", confirmed, 403},
		{"POST", loopback, "", "", confirmed, 415},
		{"POST", loopback, "", "desktop", `{"confirmed":false}`, 400},
		{"POST", loopback, "", "desktop", confirmed + " {}", 400},
		{"POST", loopback, "", "desktop", confirmed, 200},
	} {
		if got := run(tc.method, tc.host, tc.origin, tc.header, tc.body); got != tc.status {
			t.Errorf("speaker check returned %d, want %d", got, tc.status)
		}
	}
	if calls != 1 {
		t.Fatalf("speaker invoked %d times, want only the confirmed local request", calls)
	}
	settings.bindCalendar(speakerCheckFixture{check: func() error {
		settings.bindCalendar(nil)
		return nil
	}})
	if got := run("POST", loopback, "", "desktop", confirmed); got != 503 {
		t.Fatalf("speaker acknowledged a replaced session: status %d", got)
	}
}
