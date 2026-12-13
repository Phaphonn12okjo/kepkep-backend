package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/Phaphonn12okjo/kepkep-backend/internal/config"
	"github.com/Phaphonn12okjo/kepkep-backend/internal/platform/httperr"
	"github.com/Phaphonn12okjo/kepkep-backend/internal/platform/logger"
	"github.com/Phaphonn12okjo/kepkep-backend/internal/platform/middleware"
	"github.com/labstack/echo/v4"
)

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := logger.New(os.Stdout, cfg.LogLevel)
	slog.SetDefault(log)

	e := newServer(log)

	slog.Info("server starting", "addr", cfg.HTTPAddr)

	if err := e.Start(cfg.HTTPAddr); err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	return nil
}

// newServer creates the Echo server and registers every route. Tests call it
// to send requests straight to the router, without opening a port.
func newServer(log *slog.Logger) *echo.Echo {
	e := echo.New()
	e.HideBanner = true // the startup banner is not JSON and would break JSON logs
	e.HidePort = true
	e.HTTPErrorHandler = httperr.Handler(log)

	e.Use(middleware.RequestID(), middleware.AccessLog(log), middleware.Recover(log))

	e.GET("/healthz", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok", "version": version})
	})

	return e
}
