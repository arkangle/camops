// Command atememu runs a virtual ATEM switcher: it answers the ATEM control
// protocol on UDP (program, preview, cut, auto) and serves a web page that
// shows program/preview and acts as the switcher's own buttons.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"camera-control/internal/atem"
)

func envOr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func main() {
	port := flag.Int("port", envInt("ATEMEMU_PORT", atem.DefaultPort), "UDP control port [ATEMEMU_PORT]")
	httpAddr := flag.String("http", envOr("ATEMEMU_HTTP", ":8080"), "web page listen address (empty disables) [ATEMEMU_HTTP]")
	name := flag.String("name", envOr("ATEMEMU_NAME", "ATEM Mini Pro (emulator)"), "product name reported to clients [ATEMEMU_NAME]")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	emu := atem.NewEmulator(*name)
	emu.Logger = logger
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: *port})
	if err != nil {
		logger.Error("listen", "udp", *port, "err", err)
		os.Exit(1)
	}
	errc := make(chan error, 2)
	go func() { errc <- emu.Serve(ctx, conn) }()
	logger.Info("listening", "udp", *port, "product", *name)

	if *httpAddr != "" {
		hs := &http.Server{Addr: *httpAddr, Handler: atem.NewEmulatorHandler(emu), ReadHeaderTimeout: 5 * time.Second}
		go func() {
			<-ctx.Done()
			sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			hs.Shutdown(sctx)
		}()
		go func() {
			logger.Info("web page", "addr", *httpAddr)
			if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
	}

	select {
	case <-ctx.Done():
		logger.Info("shutting down")
	case err := <-errc:
		if err != nil && ctx.Err() == nil {
			logger.Error("fatal", "err", err)
			os.Exit(1)
		}
	}
}
