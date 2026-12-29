package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/naitiikjainn/DineQueue/internal/queue"
	"github.com/naitiikjainn/DineQueue/internal/testdb"
)

func TestPublicDemo(t *testing.T) {
	store, err := queue.New(t.Context(), testdb.Pool(t))
	if err != nil {
		t.Fatal(err)
	}
	local, _, err := store.Arrive(t.Context(), queue.Arrival{Name: "Local", Size: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	h := NewDemo(store, true)
	call := func(method, path string, c *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://example.test"+path, nil)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w
	}
	a := call("GET", "/api/board", nil, 200).Result().Cookies()[0]
	if !a.Secure || !a.HttpOnly || a.SameSite != http.SameSiteStrictMode || a.Path != "/" || a.MaxAge != 1800 {
		t.Fatal("missing cookie protections")
	}
	call("GET", fmt.Sprintf("/api/parties/%d", local.ID), a, 404)
	w := call("POST", "/api/demo/sample", a, 200)
	if !strings.Contains(w.Body.String(), "Diya") || w.Header().Get("X-Demo-Expires") == "" {
		t.Fatal("missing samples or expiry")
	}
	b := call("GET", "/api/board", nil, 200)
	if strings.Contains(b.Body.String(), "Diya") || a.Value == b.Result().Cookies()[0].Value {
		t.Fatal("rooms shared")
	}
	call("POST", "/api/demo/reset", a, 200)
	if strings.Contains(call("GET", "/api/board", a, 200).Body.String(), "Diya") {
		t.Fatal("reset failed")
	}
	r := httptest.NewRequest("POST", "https://example.test/api/demo/sample", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	h.ServeHTTP(response, r)
	if response.Code != 403 {
		t.Fatal("cross-origin write allowed")
	}
	for range 86 {
		call("GET", "/api/board", a, 200)
	}
	if call("GET", "/api/board", a, 429).Header().Get("Retry-After") == "" {
		t.Fatal("no cooldown")
	}
	call("GET", "/api/board", b.Result().Cookies()[0], 200)
}

func TestBudgetRotation(t *testing.T) {
	now := time.Now()
	var b budget
	for i := range 600 {
		if ok, clean := b.allow(fmt.Sprint(i), now); !ok || clean != (i == 0) {
			t.Fatal(i)
		}
	}
	if ok, _ := b.allow("extra", now); ok {
		t.Fatal("shared cap exceeded")
	}
	if ok, clean := b.allow("extra", now.Add(time.Minute)); !ok || !clean {
		t.Fatal("failed to reset")
	}
}
