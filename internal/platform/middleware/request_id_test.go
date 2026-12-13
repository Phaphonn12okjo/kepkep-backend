package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestValidRequestID(t *testing.T) {
	tests := []struct {
		name     string
		id       string
		expected bool
	}{
		// Length: test both sides of each limit, because off-by-one bugs live there.
		{name: "empty", id: "", expected: false},
		{name: "1 character (shortest allowed)", id: "a", expected: true},
		{name: "64 characters (longest allowed)", id: strings.Repeat("a", 64), expected: true},
		{name: "65 characters (one too long)", id: strings.Repeat("a", 65), expected: false},
		{name: "very long", id: strings.Repeat("a", 10_000), expected: false},

		// Allowed characters.
		{name: "lowercase letters", id: "abcxyz", expected: true},
		{name: "uppercase letters", id: "ABCXYZ", expected: true},
		{name: "digits", id: "0123456789", expected: true},
		{name: "dash and underscore", id: "req-123_abc", expected: true},
		{name: "UUID", id: "550e8400-e29b-41d4-a716-446655440000", expected: true},

		// Not allowed characters.
		{name: "space inside", id: "abc 123", expected: false},
		{name: "space at the edges", id: " abc ", expected: false},
		{name: "dot", id: "abc.123", expected: false},
		{name: "slash", id: "abc/123", expected: false},
		{name: "newline (could fake a second log line)", id: "abc\n123", expected: false},
		{name: "quote (could break JSON)", id: `abc"123`, expected: false},
		{name: "HTML", id: "<script>", expected: false},
		{name: "Lao letter (not ASCII)", id: "ກຂຄ", expected: false},
		{name: "emoji", id: "abc🦆", expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validRequestID(tt.id)
			if got != tt.expected {
				t.Errorf("validRequestID(%q) = %t, expected %t", tt.id, got, tt.expected)
			}
		})
	}
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name       string
		header     string // incoming X-Request-Id; "" means no header
		expectKept bool   // should the incoming ID be kept as it is
	}{
		{name: "no header creates a new ID", header: "", expectKept: false},
		{name: "valid header is kept", header: "client-id-123", expectKept: true},
		{name: "invalid characters are replaced", header: "bad id!", expectKept: false},
		{name: "too long is replaced", header: strings.Repeat("a", 65), expectKept: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set(echo.HeaderXRequestID, tt.header)
			}
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			// The fake next handler records that it ran and which ID it saw.
			handlerRan := false
			var idSeenByHandler string
			next := func(c echo.Context) error {
				handlerRan = true
				idSeenByHandler = c.Request().Header.Get(echo.HeaderXRequestID)
				return nil
			}

			if err := RequestID()(next)(c); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !handlerRan {
				t.Fatal("next handler did not run; the middleware must call next(c)")
			}

			responseID := rec.Header().Get(echo.HeaderXRequestID)
			if responseID == "" {
				t.Fatal("response has no X-Request-Id header")
			}
			if !validRequestID(responseID) {
				t.Errorf("response ID %q is not a valid request ID", responseID)
			}
			if idSeenByHandler != responseID {
				t.Errorf("handler saw ID %q, response has %q; they must be the same", idSeenByHandler, responseID)
			}

			if tt.expectKept && responseID != tt.header {
				t.Errorf("response ID = %q, expected the incoming %q to be kept", responseID, tt.header)
			}
			if !tt.expectKept && responseID == tt.header {
				t.Errorf("response ID = %q, expected the incoming value to be replaced", responseID)
			}
		})
	}
}

func TestRequestIDIsUnique(t *testing.T) {
	e := echo.New()
	seen := make(map[string]bool)

	for range 100 {
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil), rec)
		next := func(c echo.Context) error { return nil }

		if err := RequestID()(next)(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		id := rec.Header().Get(echo.HeaderXRequestID)
		if seen[id] {
			t.Fatalf("ID %q was created twice", id)
		}
		seen[id] = true
	}
}
