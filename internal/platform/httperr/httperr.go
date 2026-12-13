package httperr

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"
)

// Codes the app can check. Never change a code once the app depends on it.
const (
	CodeBadRequest       = "bad_request"
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeRequestError     = "request_error"
	CodeInternal         = "internal_error"
)

// errInternal is what the client gets for any error it must not see.
var errInternal = New(http.StatusInternalServerError, CodeInternal, "Something went wrong. Please try again.")

// Error is an error that is safe to show to the client. Return one from a
// handler or service when the client should see a specific status and code;
// any other error becomes a generic 500.
type Error struct {
	Status  int    // HTTP status, for example 404
	Code    string // stable snake_case code the app can check, for example "account_not_found"
	Message string // short text the app can show to the user
}

// Error returns "code: message". It is used in logs, never in the response.
func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// New returns an Error with the given HTTP status, code and message.
func New(status int, code, message string) *Error {
	return &Error{
		Status:  status,
		Code:    code,
		Message: message,
	}
}

// response is the JSON body sent for every error:
// {"error": {"code": "...", "message": "..."}}.
type response struct {
	Error body `json:"error"`
}

// body is the inner object of response, the part inside "error".
type body struct {
	Code    string `json:"code"`    // stable code the app checks, for example "not_found"
	Message string `json:"message"` // short text the app shows to the user
}

// codeForStatus returns the error code for an Echo error that has no code of
// its own, such as a 404 from the router. 5xx statuses become
// "internal_error"; any other status without its own case becomes "request_error".
func codeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeBadRequest
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusMethodNotAllowed:
		return CodeMethodNotAllowed
	default:
		if status >= http.StatusInternalServerError {
			return CodeInternal
		}

		return CodeRequestError
	}
}

// Handler returns Echo's error handler. It turns every error a handler returns
// into one JSON response: {"error": {"code": "...", "message": "..."}}.
// An *Error is sent as it is; an *echo.HTTPError (such as 404 or 405) gets a
// code from its status; any other error becomes a generic 500, so internal
// details never reach the client.
func Handler(log *slog.Logger) echo.HTTPErrorHandler {
	return func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}

		status := errInternal.Status
		code := errInternal.Code
		message := errInternal.Message

		var appErr *Error
		var echoErr *echo.HTTPError

		switch {
		case errors.As(err, &appErr):
			status = appErr.Status
			code = appErr.Code
			message = appErr.Message
		case errors.As(err, &echoErr):
			status = echoErr.Code // in Echo, "Code" is the HTTP status number, e.g. 404
			code = codeForStatus(status)
			if status < http.StatusInternalServerError {
				message = http.StatusText(status) // e.g. "Not Found"
			}
		}

		var sendErr error

		if c.Request().Method == http.MethodHead {
			sendErr = c.NoContent(status)
		} else {
			sendErr = c.JSON(status, response{Error: body{Code: code, Message: message}})
		}
		if sendErr != nil {
			log.Error("send error response", "error", sendErr)
		}
	}
}
