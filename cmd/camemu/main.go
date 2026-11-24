// Command camemu runs a virtual VISCA camera that logs decoded requests to
// stdout and to a live web page.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"camera-control/internal/emulator"
	"camera-control/internal/visca"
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

func envDuration(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func main() {
	ipPort := flag.Int("ip-port", envInt("CAMEMU_IP_PORT", visca.DefaultPortIP), "UDP port for VISCA-over-IP (0 disables) [CAMEMU_IP_PORT]")
	rawPort := flag.Int("raw-port", envInt("CAMEMU_RAW_PORT", visca.DefaultPortRaw), "UDP port for raw VISCA (0 disables) [CAMEMU_RAW_PORT]")
	httpAddr := flag.String("http", envOr("CAMEMU_HTTP", ":8080"), "web UI listen address (empty disables) [CAMEMU_HTTP]")
	addr := flag.Int("addr", envInt("CAMEMU_ADDR", 1), "VISCA camera address 1-7 [CAMEMU_ADDR]")
	name := flag.String("name", envOr("CAMEMU_NAME", "Virtual Camera"), "camera name shown in the UI [CAMEMU_NAME]")
	latency := flag.Duration("latency", envDuration("CAMEMU_LATENCY", 0), "delay before command completion replies [CAMEMU_LATENCY]")
	history := flag.Int("history", envInt("CAMEMU_HISTORY", 500), "events kept for the web UI [CAMEMU_HISTORY]")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if *addr < 1 || *addr > visca.MaxAddress {
		logger.Error("invalid -addr", "addr", *addr)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cam := emulator.NewCamera(*name)
	events := emulator.NewEventLog(*history, logger)
	srv := &emulator.Server{Camera: cam, Address: byte(*addr), Log: events, Latency: *latency}
	go cam.Run(ctx, 50*time.Millisecond)

	errc := make(chan error, 3)
	listen := func(port int, framing visca.Framing) {
		if port == 0 {
			return
		}
		conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
		if err != nil {
			errc <- fmt.Errorf("listen %s udp/%d: %w", framing, port, err)
			return
		}
		logger.Info("listening", "framing", framing.String(), "udp", port)
		go func() { errc <- srv.ServeUDP(ctx, conn, framing) }()
	}
	listen(*ipPort, visca.FramingIP)
	listen(*rawPort, visca.FramingRaw)

	if *httpAddr != "" {
		hs := &http.Server{Addr: *httpAddr, Handler: emulator.NewHandler(cam, events), ReadHeaderTimeout: 5 * time.Second}
		go func() {
			<-ctx.Done()
			sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			hs.Shutdown(sctx)
		}()
		go func() {
			logger.Info("web UI", "addr", *httpAddr)
			if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
	}

	logger.Info("virtual camera ready", "name", *name, "address", *addr)
	select {
	case <-ctx.Done():
		logger.Info("shutting down")
	case err := <-errc:
		if err != nil {
			logger.Error("fatal", "err", err)
			os.Exit(1)
		}
		<-ctx.Done()
	}
}
