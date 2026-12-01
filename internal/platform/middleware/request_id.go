package middleware

import (
	"crypto/rand"

	"github.com/labstack/echo/v4"
)

// validRequestID reports whether s is safe to use as a request ID: 1 to 64
// characters, using only letters, digits, '-' and '_'.
func validRequestID(s string) bool {
	if len(s) <= 1 || len(s) >= 64 {
		return false
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		isAllowedSymbol := c == '-' || c == '_'

		if !isLetter && !isDigit && !isAllowedSymbol {
			return false
		}
	}

	return true
}

// RequestID gives every request an ID, so all log lines for one request can be
// found together. It keeps the client's X-Request-Id header if the value is
// safe, and creates a random one otherwise. The ID is set on both the request
// header (so later middleware and handlers read the same value) and the
// response header (so the client can report it).
//
// Register it before AccessLog, so the ID exists when the log line is written:
// e.Use(middleware.RequestID(), middleware.AccessLog(log)).
func RequestID() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			reqID := c.Request().Header.Get(echo.HeaderXRequestID)

			if ok := validRequestID(reqID); !ok {
				reqID = rand.Text()
			}

			c.Request().Header.Set(echo.HeaderXRequestID, reqID)
			c.Response().Header().Set(echo.HeaderXRequestID, reqID)

			return next(c)
		}
	}
}
