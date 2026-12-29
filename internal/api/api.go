// Package api exposes the restaurant's floor and walk-in lifecycle over HTTP.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/naitiikjainn/DineQueue/internal/queue"
)

type handler struct{ store *queue.Store }

func New(store *queue.Store) http.Handler {
	return routes(store, false)
}

func routes(store *queue.Store, demo bool) http.Handler {
	h := handler{store}
	mux := http.NewServeMux()
	mux.Handle("GET /", dashboard())
	if demo {
		mux.HandleFunc("POST /api/demo/sample", h.reset)
		mux.HandleFunc("POST /api/demo/reset", h.reset)
	}
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/board", h.board)
	mux.HandleFunc("POST /api/parties", h.arrive)
	mux.HandleFunc("GET /api/parties/{id}", h.get)
	mux.HandleFunc("POST /api/parties/{id}/complete", h.close)
	mux.HandleFunc("POST /api/parties/{id}/cancel", h.close)
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r.WithContext(ctx))
	}))
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("response failed: %v", err)
	}
}

func problem(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, queue.ErrInvalid), errors.Is(err, queue.ErrTooLarge):
		problem(w, 422, err.Error())
	case errors.Is(err, queue.ErrMissing):
		problem(w, 404, err.Error())
	case errors.Is(err, queue.ErrState), errors.Is(err, queue.ErrKey):
		problem(w, 409, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		problem(w, 504, "request timed out")
	default:
		log.Printf("store error: %v", err)
		problem(w, 500, "could not process request")
	}
}

func (h handler) health(w http.ResponseWriter, r *http.Request) {
	if h.store.Ping(r.Context()) != nil {
		problem(w, 503, "database unavailable")
		return
	}
	reply(w, 200, map[string]string{"status": "ok"})
}

func (h handler) board(w http.ResponseWriter, r *http.Request) {
	b, err := h.room(r).Board(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, b)
}

func (h handler) arrive(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		problem(w, 415, "expected application/json")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var a queue.Arrival
	if err := decoder.Decode(&a); err != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, 400, "expected one JSON object with name and size (max 4 KiB)")
		return
	}
	p, created, err := h.room(r).Arrive(r.Context(), a, r.Header.Get("Idempotency-Key"))
	if err != nil {
		fail(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	w.Header().Set("Location", fmt.Sprintf("/api/parties/%d", p.ID))
	reply(w, status, p)
}

func partyID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "invalid party id")
		return 0, false
	}
	return id, true
}

func (h handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := partyID(w, r)
	if !ok {
		return
	}
	p, err := h.room(r).Get(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, p)
}

func (h handler) close(w http.ResponseWriter, r *http.Request) {
	id, ok := partyID(w, r)
	if !ok {
		return
	}
	action := "complete"
	if r.Pattern == "POST /api/parties/{id}/cancel" {
		action = "cancel"
	}
	d, err := h.room(r).Close(r.Context(), id, action)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, d)
}
