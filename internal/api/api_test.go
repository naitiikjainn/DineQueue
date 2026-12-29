package api

import (
	"encoding/json"

	"net/http/httptest"
	"strings"
	"testing"

	"github.com/naitiikjainn/DineQueue/internal/queue"
	"github.com/naitiikjainn/DineQueue/internal/testdb"
)

func TestRejectInvalidRequestsBeforeDB(t *testing.T) {
	h := New(nil)
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/api/parties", "", 415},
		{"/api/parties", "{", 400},
		{"/api/parties", `{"name":"A","size":2,"status":"seated"}`, 400},
		{"/api/parties", `{"name":"A","size":2}{}`, 400},
		{"/api/parties", strings.Repeat(" ", 4097) + "{}", 400},
		{"/api/parties/0/cancel", "", 400},
		{"/api/parties/oops/complete", "", 400},
	} {
		req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.path, w.Code, tc.status)
		}
	}
}

func TestHostWorkflow(t *testing.T) {
	store, err := queue.New(t.Context(), testdb.Pool(t))
	if err != nil {
		t.Fatal(err)
	}
	h := New(store)
	call := func(method, path, body, key string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || !json.Valid(w.Body.Bytes()) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	call("GET", "/healthz", "", "", 200)
	call("GET", "/api/parties/10", "", "", 404)
	call("POST", "/api/parties", `{"name":"Z","size":9}`, "", 422)
	const arrival = `{"name":"Dev","size":8}`
	first := call("POST", "/api/parties", arrival, "one", 201).Header().Get("Location")
	call("POST", "/api/parties", arrival, "one", 200)
	call("POST", "/api/parties", `{"name":"Z","size":2}`, "one", 409)
	next := call("POST", "/api/parties", arrival, "two", 201).Header().Get("Location")
	last := call("POST", "/api/parties", arrival, "three", 201).Header().Get("Location")
	call("POST", last+"/cancel", "", "", 200)
	call("POST", next+"/complete", "", "", 409)
	call("POST", first+"/complete", "", "", 200)
	call("POST", first+"/complete", "", "", 409)
	call("POST", next+"/cancel", "", "", 409)
	var p queue.Party
	res := call("GET", next, "", "", 200)
	if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil || p.Status != "seated" || p.TableID == nil || *p.TableID != 6 {
		t.Fatal(p, err)
	}
	var b queue.Board
	res = call("GET", "/api/board", "", "", 200)
	if err := json.Unmarshal(res.Body.Bytes(), &b); err != nil || len(b.Waiting) != 0 || len(b.Tables) != 6 {
		t.Fatal(b, err)
	}
}
