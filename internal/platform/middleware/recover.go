package middleware

import (
	"log/slog"

	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
)

// Recover returns middleware that catches a panic in any later handler and
// turns it into an error, so the client gets a normal 500 response instead of
// a closed connection. It writes one Error log line with the request ID, the
// panic message and the stack trace.
//
// Register it last, after AccessLog, so the 500 still gets an access log line:
// e.Use(RequestID(), AccessLog(log), Recover(log)).
func Recover(log *slog.Logger) echo.MiddlewareFunc {
	return echoMiddleware.RecoverWithConfig(echoMiddleware.RecoverConfig{
		DisableStackAll:     true,
		DisableErrorHandler: true,
		LogErrorFunc: func(c echo.Context, err error, stack []byte) error {
			log.LogAttrs(c.Request().Context(), slog.LevelError, "panic recovered",
				slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
				slog.String("error", err.Error()),
				slog.String("stack", string(stack)),
			)

			return err
		},
	})
}
