package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthz(t *testing.T) {
	e := newServer(slog.New(slog.DiscardHandler))
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, expected %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, expected application/json", ct)
	}

	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body is not valid JSON: %v\nbody: %s", err, rec.Body.String())
	}
	if got["status"] != "ok" {
		t.Errorf("status field = %q, expected %q", got["status"], "ok")
	}
	if got["version"] != version {
		t.Errorf("version field = %q, expected %q", got["version"], version)
	}
	// Proves the middleware is registered on the real server.
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("response has no X-Request-Id header")
	}
}

func TestHealthzWrongRequests(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
	}{
		{name: "unknown path", method: http.MethodGet, path: "/health", expectedStatus: http.StatusNotFound},
		{name: "wrong method", method: http.MethodPost, path: "/healthz", expectedStatus: http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newServer(slog.New(slog.DiscardHandler))
			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()

			e.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("%s %s: status = %d, expected %d", tt.method, tt.path, rec.Code, tt.expectedStatus)
			}
		})
	}
}

// setEnv sets every config variable for one test: the values in env, and blank
// (the default) for the rest. This hides values from your shell or .env
// (make test exports .env), so the test gives the same result everywhere.
func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, key := range []string{"APP_ENV", "HTTP_ADDR", "LOG_LEVEL", "SHUTDOWN_TIMEOUT"} {
		t.Setenv(key, env[key])
	}
}

func TestRunConfigError(t *testing.T) {
	// The bad address is a safety net: if run ignored the config error, it would
	// fail on the address instead of serving forever and hanging the test.
	setEnv(t, map[string]string{"APP_ENV": "producktion", "HTTP_ADDR": "bad-address"})

	err := run()

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "invalid APP_ENV") {
		t.Errorf("error = %q, expected it to contain %q", err, "invalid APP_ENV")
	}
}

func TestRunBadAddress(t *testing.T) {
	setEnv(t, map[string]string{"HTTP_ADDR": "bad-address"})

	err := run()

	// errors.As only finds the listen error if run wrapped it with %w.
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("error = %v, expected a *net.OpError from listening", err)
	}
}
