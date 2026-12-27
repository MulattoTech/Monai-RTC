package lanstream

import (
	"net/http/httptest"
	"strings"
	"testing"
)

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
