package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedDashboard(t *testing.T) {
	h := New(nil)
	for path, fragment := range map[string]string{"/": "DineQueue", "/host.js": "refresh()", "/style.css": ".tables"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), fragment) {
			t.Errorf("%s missing from app", path)
		}
	}
}
