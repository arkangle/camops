// Command server serves a REST API for controlling VISCA cameras, with the
// camera registry stored in Postgres. Interactive API docs are served at /docs.
//
// Configuration (environment):
//
//	PORT          HTTP port (default 8080)
//	DATABASE_URL  Postgres URL; the literal DB_HOST in it is replaced by $DB_HOST
//	DB_HOST       database host substituted into DATABASE_URL
//	DEBUG         true for debug logging
//	TRACE         true for trace logging: debug plus every VISCA packet sent
//	              to and received from cameras
//
// Migrations are not applied here: run them with goose (task migrate).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"camera-control/internal/api"
	"camera-control/internal/camera"
)

func main() {
	level := slog.LevelInfo
	if debug, _ := strconv.ParseBool(os.Getenv("DEBUG")); debug {
		level = slog.LevelDebug
	}
	if trace, _ := strconv.ParseBool(os.Getenv("TRACE")); trace {
		level = camera.LevelTrace
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: camera.ReplaceLevel,
	}))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// databaseURL returns DATABASE_URL with its DB_HOST placeholder replaced by
// the DB_HOST environment variable, as in the other apps' config.
func databaseURL() (string, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return "", errors.New("DATABASE_URL is not set")
	}
	return strings.ReplaceAll(url, "DB_HOST", os.Getenv("DB_HOST")), nil
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	url, err := databaseURL()
	if err != nil {
		return err
	}
	dbpool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer dbpool.Close()
	if err := dbpool.Ping(ctx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	logger.Info("database connected")

	cams := camera.NewPool(logger)
	defer cams.Close()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	hs := &http.Server{Addr: ":" + port, Handler: logRequests(logger, api.New(dbpool, cams)), ReadHeaderTimeout: 5 * time.Second}
	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "port", port, "docs", "/docs")
		if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
		close(errc)
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return hs.Shutdown(sctx)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// logRequests logs each request's method, path, status and duration.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "dur", time.Since(start).Round(time.Millisecond))
	})
}
