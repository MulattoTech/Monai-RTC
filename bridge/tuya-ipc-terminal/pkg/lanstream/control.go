// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: GPT-6
// Date: 2026-10-07
// Task / Issue: #6
// Objective: Apply validated local quality requests with orderly session restart.
package lanstream

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"
)

// The desktop uses loopback JSON only. Browser controls select derived viewing
// paths and do not change the camera quality for every other viewer.
func qualityHandler(initial int, updates chan int) http.Handler {
	return controlHandler(initial, updates, &cameraSettings{})
}

func controlHandler(initial int, updates chan int, settings *cameraSettings) http.Handler {
	var mu sync.Mutex
	requested := initial
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || !net.ParseIP(host).IsLoopback() || r.Header.Get("Origin") != "" {
			http.Error(w, "local desktop access only", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/settings" && r.Method == "GET" {
			settings.serve(w)
			return
		}
		if r.URL.Path == "/capabilities" && r.Method == http.MethodGet && r.Header.Get("X-Monai-Control") == "desktop" {
			settings.inspect(w)
			return
		}
		switch r.URL.Path {
		case "/quality", "/settings", "/nudge", "/recordings", "/calibrate", "/speaker-check":
		default:
			http.NotFound(w, r)
			return
		}
		if !mu.TryLock() {
			http.Error(w, "another camera command is active", http.StatusConflict)
			return
		}
		defer mu.Unlock()
		if r.Method == "GET" && r.URL.Path == "/quality" {
			json.NewEncoder(w).Encode(map[string]any{"requestedClarity": requested})
			return
		}
		if r.URL.Path == "/recordings" {
			if r.Method != http.MethodGet || r.Header.Get("X-Monai-Control") != "desktop" {
				http.Error(w, "calendar access requires local viewer authorization", http.StatusForbidden)
				return
			}
			settings.serveCalendar(w, r)
			return
		}
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		contentType, _, typeErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if typeErr != nil || contentType != "application/json" || r.Header.Get("X-Monai-Control") != "desktop" {
			http.Error(w, "JSON required", 415)
			return
		}
		if r.URL.Path == "/speaker-check" {
			settings.serveSpeakerCheck(w, r)
			return
		}
		if r.URL.Path != "/quality" {
			settings.handle(w, r)
			return
		}
		var body struct {
			Clarity int `json:"clarity"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || (body.Clarity != 2 && body.Clarity != 4 && body.Clarity != 8) {
			http.Error(w, "clarity must be 2, 4 or 8", 400)
			return
		}
		// Keep only the most recent selection; the supervisor owns cancellation.
		select {
		case <-updates:
		default:
		}
		updates <- body.Clarity
		requested = body.Clarity
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]any{"requestedClarity": requested, "state": "reconnecting"})
	})
}

func RunControlled(ctx context.Context, config Config, address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("control address must be a loopback IP and port")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	updates := make(chan int, 1)
	config.settings = &cameraSettings{}
	server := &http.Server{Handler: controlHandler(config.Clarity, updates, config.settings), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 9 * time.Second, IdleTimeout: 10 * time.Second}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()
	defer server.Close()
	for {
		sessionCtx, cancel := context.WithCancel(ctx)
		result := make(chan error, 1)
		go func() { result <- runWithReconnect(sessionCtx, &config, run) }()
		select {
		case <-ctx.Done():
			cancel()
			return waitControlledSession(result)
		case err := <-serverErr:
			cancel()
			return errors.Join(err, waitControlledSession(result))
		case err := <-result:
			cancel()
			return err
		case clarity := <-updates:
			cancel()
			if err := waitControlledSession(result); err != nil {
				return err
			}
			config.Clarity = clarity
			log.Printf("Restarting native camera session for clarity %d", clarity)
		}
	}
}

func waitControlledSession(result <-chan error) error {
	select {
	case <-result:
		return nil
	case <-time.After(8 * time.Second):
		return errors.New("native session did not stop within eight seconds")
	}
}
