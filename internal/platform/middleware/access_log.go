package middleware

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
)

// AccessLog returns middleware that writes one log line to log for every
// request, with its request ID, method, path, status and latency, plus the
// error if the handler returned one. Requests that end in a 5xx status are
// logged at Error level; all others at Info.
//
// It logs the path only, never the query string, because query strings can
// carry tokens or phone numbers. Register it after RequestID so the ID is set.
func AccessLog(log *slog.Logger) echo.MiddlewareFunc {
	return echoMiddleware.RequestLoggerWithConfig(echoMiddleware.RequestLoggerConfig{
		LogRequestID: true,
		LogMethod:    true,
		LogURIPath:   true,
		LogStatus:    true,
		LogLatency:   true,
		LogError:     true,
		HandleError:  true,
		LogValuesFunc: func(c echo.Context, v echoMiddleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			if v.Status >= http.StatusInternalServerError {
				level = slog.LevelError
			}

			attrs := []slog.Attr{
				slog.String("request_id", v.RequestID),
				slog.String("method", v.Method),
				slog.String("uri_path", v.URIPath),
				slog.Int("status", v.Status),
				slog.String("latency", v.Latency.String()),
			}

			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
			}

			log.LogAttrs(c.Request().Context(), level, "request", attrs...)

			return nil
		},
	})
}
