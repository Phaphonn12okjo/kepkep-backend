package httperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// Compile-time check: *Error must be usable as an error.
var _ error = (*Error)(nil)

func TestErrorMessage(t *testing.T) {
	err := New(http.StatusNotFound, "account_not_found", "Account not found")

	expected := "account_not_found: Account not found"
	if err.Error() != expected {
		t.Errorf("Error() = %q, expected %q", err.Error(), expected)
	}
}

func TestCodeForStatus(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		expected string
	}{
		{name: "400 has its own code", status: http.StatusBadRequest, expected: CodeBadRequest},
		{name: "404 has its own code", status: http.StatusNotFound, expected: CodeNotFound},
		{name: "405 has its own code", status: http.StatusMethodNotAllowed, expected: CodeMethodNotAllowed},
		{name: "other 4xx is a request error", status: http.StatusTooManyRequests, expected: CodeRequestError},
		{name: "413 is a request error", status: http.StatusRequestEntityTooLarge, expected: CodeRequestError},
		{name: "500 is internal", status: http.StatusInternalServerError, expected: CodeInternal},
		{name: "503 is internal", status: http.StatusServiceUnavailable, expected: CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := codeForStatus(tt.status)
			if got != tt.expected {
				t.Errorf("codeForStatus(%d) = %q, expected %q", tt.status, got, tt.expected)
			}
		})
	}
}

// handle runs Handler for err on a fresh request and returns the recorder.
func handle(t *testing.T, method string, err error) *httptest.ResponseRecorder {
	t.Helper()

	e := echo.New()
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequestWithContext(t.Context(), method, "/", nil), rec)

	Handler(slog.New(slog.DiscardHandler))(err, c)

	return rec
}

func TestHandler(t *testing.T) {
	safeMessage := errInternal.Message

	tests := []struct {
		name            string
		err             error
		expectedStatus  int
		expectedCode    string
		expectedMessage string
	}{
		{
			name:            "our Error is sent as it is",
			err:             New(http.StatusNotFound, "account_not_found", "Account not found"),
			expectedStatus:  http.StatusNotFound,
			expectedCode:    "account_not_found",
			expectedMessage: "Account not found",
		},
		{
			name:            "our Error wrapped twice with %w is still found",
			err:             fmt.Errorf("handler: %w", fmt.Errorf("service: %w", New(http.StatusConflict, "duplicate_slip", "This slip was already saved"))),
			expectedStatus:  http.StatusConflict,
			expectedCode:    "duplicate_slip",
			expectedMessage: "This slip was already saved",
		},
		{
			name:            "echo 404 gets a code from its status",
			err:             echo.ErrNotFound,
			expectedStatus:  http.StatusNotFound,
			expectedCode:    CodeNotFound,
			expectedMessage: "Not Found",
		},
		{
			name:            "echo 405 gets a code from its status",
			err:             echo.ErrMethodNotAllowed,
			expectedStatus:  http.StatusMethodNotAllowed,
			expectedCode:    CodeMethodNotAllowed,
			expectedMessage: "Method Not Allowed",
		},
		{
			name:            "echo 429 is a request error",
			err:             echo.NewHTTPError(http.StatusTooManyRequests),
			expectedStatus:  http.StatusTooManyRequests,
			expectedCode:    CodeRequestError,
			expectedMessage: "Too Many Requests",
		},
		{
			name:            "echo 503 keeps the safe message",
			err:             echo.NewHTTPError(http.StatusServiceUnavailable, "redis at 10.0.0.5 is down"),
			expectedStatus:  http.StatusServiceUnavailable,
			expectedCode:    CodeInternal,
			expectedMessage: safeMessage,
		},
		{
			name:            "plain error becomes a safe 500",
			err:             errors.New("db password=hunter2 wrong"),
			expectedStatus:  http.StatusInternalServerError,
			expectedCode:    CodeInternal,
			expectedMessage: safeMessage,
		},
		{
			name:            "wrapped plain error becomes a safe 500",
			err:             fmt.Errorf("save: %w", errors.New("disk full")),
			expectedStatus:  http.StatusInternalServerError,
			expectedCode:    CodeInternal,
			expectedMessage: safeMessage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := handle(t, http.MethodGet, tt.err)

			if rec.Code != tt.expectedStatus {
				t.Errorf("status = %d, expected %d", rec.Code, tt.expectedStatus)
			}

			var got response
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("body is not valid JSON: %v\nbody: %s", err, rec.Body.String())
			}
			if got.Error.Code != tt.expectedCode {
				t.Errorf("code = %q, expected %q", got.Error.Code, tt.expectedCode)
			}
			if got.Error.Message != tt.expectedMessage {
				t.Errorf("message = %q, expected %q", got.Error.Message, tt.expectedMessage)
			}
		})
	}
}

func TestHandlerHidesInternalDetails(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		secret string
	}{
		{name: "plain error", err: errors.New("db password=hunter2 wrong"), secret: "hunter2"},
		{name: "echo 5xx with a detailed message", err: echo.NewHTTPError(http.StatusBadGateway, "upstream 10.0.0.5 refused"), secret: "10.0.0.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := handle(t, http.MethodGet, tt.err)

			if strings.Contains(rec.Body.String(), tt.secret) {
				t.Errorf("response body leaks %q: %s", tt.secret, rec.Body.String())
			}
		})
	}
}

func TestHandlerHEADHasNoBody(t *testing.T) {
	rec := handle(t, http.MethodHead, echo.ErrNotFound)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, expected %d", rec.Code, http.StatusNotFound)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("HEAD response has a body: %q", rec.Body.String())
	}
}

func TestHandlerSkipsCommittedResponse(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil), rec)

	// A response was already sent, e.g. by the first of the two handler calls.
	if err := c.String(http.StatusOK, "already sent"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	Handler(slog.New(slog.DiscardHandler))(errors.New("late error"), c)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, expected the first status %d to stay", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "already sent" {
		t.Errorf("body = %q, expected only the first response; nothing must be written twice", rec.Body.String())
	}
}
