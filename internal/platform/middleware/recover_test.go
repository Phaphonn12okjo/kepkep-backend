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

	"github.com/Phaphonn12okjo/kepkep-backend/internal/platform/httperr"
	"github.com/labstack/echo/v4"
)

// serveWithRecover sends one request through the same chain as the real
// server (RequestID, AccessLog, Recover + httperr.Handler) to a handler, and
// returns the response and every log line, parsed from JSON.
func serveWithRecover(t *testing.T, handler echo.HandlerFunc) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	e := echo.New()
	e.HTTPErrorHandler = httperr.Handler(log)
	e.Use(RequestID(), AccessLog(log), Recover(log))
	e.GET("/", handler)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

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

// panicNilMap panics the way real code does: writing to a nil map.
func panicNilMap(c echo.Context) error {
	var m map[string]int
	m["x"] = 1 //nolint:staticcheck // panicking here is the point of this test
	return nil
}

func TestRecover(t *testing.T) {
	tests := []struct {
		name            string
		handler         echo.HandlerFunc
		expectedMessage string // the panic message in the logs
	}{
		{name: "runtime panic", handler: panicNilMap, expectedMessage: "assignment to entry in nil map"},
		{name: "panic with a string", handler: func(c echo.Context) error { panic("boom") }, expectedMessage: "boom"},
		{name: "panic with an error", handler: func(c echo.Context) error { panic(errors.New("bad state")) }, expectedMessage: "bad state"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, lines := serveWithRecover(t, tt.handler)

			// The client gets a normal, safe 500 in our shape.
			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status = %d, expected %d", rec.Code, http.StatusInternalServerError)
			}
			var body struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not valid JSON: %v\nbody: %s", err, rec.Body.String())
			}
			if body.Error.Code != httperr.CodeInternal {
				t.Errorf("code = %q, expected %q", body.Error.Code, httperr.CodeInternal)
			}
			if strings.Contains(rec.Body.String(), tt.expectedMessage) {
				t.Errorf("response body leaks the panic message: %s", rec.Body.String())
			}

			// Exactly two log lines: the panic line, then the access line.
			if len(lines) != 2 {
				t.Fatalf("got %d log lines, expected 2 (panic + access): %v", len(lines), lines)
			}
			panicLine, accessLine := lines[0], lines[1]
			requestID := rec.Header().Get(echo.HeaderXRequestID)

			if panicLine["msg"] != "panic recovered" {
				t.Errorf("first line msg = %v, expected %q", panicLine["msg"], "panic recovered")
			}
			if panicLine["level"] != "ERROR" {
				t.Errorf("panic line level = %v, expected ERROR", panicLine["level"])
			}
			if panicLine["request_id"] != requestID {
				t.Errorf("panic line request_id = %v, response header = %q; they must match", panicLine["request_id"], requestID)
			}
			if panicLine["error"] != tt.expectedMessage {
				t.Errorf("panic line error = %v, expected %q", panicLine["error"], tt.expectedMessage)
			}
			// The stack must point at the code that panicked: this test file.
			stack, _ := panicLine["stack"].(string)
			if !strings.Contains(stack, "recover_test.go") {
				t.Errorf("stack does not show where the panic happened:\n%s", stack)
			}

			if accessLine["msg"] != "request" {
				t.Errorf("second line msg = %v, expected %q", accessLine["msg"], "request")
			}
			if accessLine["status"] != float64(http.StatusInternalServerError) {
				t.Errorf("access line status = %v, expected 500", accessLine["status"])
			}
			if accessLine["error"] != tt.expectedMessage {
				t.Errorf("access line error = %v, expected %q (Recover must return the error to AccessLog)", accessLine["error"], tt.expectedMessage)
			}
			if accessLine["request_id"] != requestID {
				t.Errorf("access line request_id = %v, response header = %q; they must match", accessLine["request_id"], requestID)
			}
		})
	}
}

func TestRecoverNoPanic(t *testing.T) {
	rec, lines := serveWithRecover(t, func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, expected %d", rec.Code, http.StatusOK)
	}
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, expected only the access line: %v", len(lines), lines)
	}
	if lines[0]["msg"] != "request" {
		t.Errorf("msg = %v, expected %q", lines[0]["msg"], "request")
	}
}
