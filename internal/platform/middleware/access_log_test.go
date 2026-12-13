package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// serveLogged sends one request through RequestID + AccessLog and returns the
// response and every log line, parsed from JSON.
func serveLogged(t *testing.T, method, target string) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	e := echo.New()
	e.Use(RequestID(), AccessLog(log))
	e.GET("/ok", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})
	e.GET("/fail", func(c echo.Context) error {
		return errors.New("db is down")
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, target, nil))

	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not valid JSON: %v\nline: %s", err, line)
		}
		lines = append(lines, entry)
	}

	return rec, lines
}

func TestAccessLog(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		target         string
		expectedStatus int
		expectedLevel  string
		expectError    bool // should the line have an "error" field
	}{
		{name: "success", method: http.MethodGet, target: "/ok", expectedStatus: 200, expectedLevel: "INFO", expectError: false},
		{name: "unknown path", method: http.MethodGet, target: "/nope", expectedStatus: 404, expectedLevel: "INFO", expectError: true},
		{name: "wrong method", method: http.MethodPost, target: "/ok", expectedStatus: 405, expectedLevel: "INFO", expectError: true},
		{name: "handler error", method: http.MethodGet, target: "/fail", expectedStatus: 500, expectedLevel: "ERROR", expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, lines := serveLogged(t, tt.method, tt.target)

			if rec.Code != tt.expectedStatus {
				t.Errorf("response status = %d, expected %d", rec.Code, tt.expectedStatus)
			}
			if len(lines) != 1 {
				t.Fatalf("got %d log lines, expected exactly 1", len(lines))
			}
			line := lines[0]

			if line["msg"] != "request" {
				t.Errorf("msg = %v, expected %q", line["msg"], "request")
			}
			if line["level"] != tt.expectedLevel {
				t.Errorf("level = %v, expected %q", line["level"], tt.expectedLevel)
			}
			// JSON numbers decode as float64.
			if line["status"] != float64(tt.expectedStatus) {
				t.Errorf("logged status = %v, expected %d", line["status"], tt.expectedStatus)
			}
			if line["method"] != tt.method {
				t.Errorf("method = %v, expected %q", line["method"], tt.method)
			}
			if line["uri_path"] != tt.target {
				t.Errorf("uri_path = %v, expected %q", line["uri_path"], tt.target)
			}
			if _, ok := line["latency"]; !ok {
				t.Error("expected a latency field, got none")
			}

			responseID := rec.Header().Get(echo.HeaderXRequestID)
			if line["request_id"] != responseID {
				t.Errorf("logged request_id = %v, response header = %q; they must match", line["request_id"], responseID)
			}

			_, hasError := line["error"]
			if hasError != tt.expectError {
				t.Errorf("has error field = %t, expected %t (line: %v)", hasError, tt.expectError, line)
			}
		})
	}
}

func TestAccessLogHidesQueryString(t *testing.T) {
	_, lines := serveLogged(t, http.MethodGet, "/ok?token=secret123&phone=02055551234")

	if len(lines) != 1 {
		t.Fatalf("got %d log lines, expected exactly 1", len(lines))
	}
	if lines[0]["uri_path"] != "/ok" {
		t.Errorf("uri_path = %v, expected %q", lines[0]["uri_path"], "/ok")
	}

	raw, _ := json.Marshal(lines[0])
	for _, secret := range []string{"secret123", "02055551234"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("log line contains %q from the query string: %s", secret, raw)
		}
	}
}
