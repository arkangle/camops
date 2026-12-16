package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"camera-control/internal/db"
	"camera-control/internal/emulator"
	"camera-control/internal/visca"
)

// startEmulator runs an in-process VISCA-over-IP emulator and returns its port.
func startEmulator(t *testing.T) int32 {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	cam := emulator.NewCamera("test")
	go cam.Run(ctx, 10*time.Millisecond)
	srv := &emulator.Server{Camera: cam, Address: 1, Log: emulator.NewEventLog(10, slog.New(slog.NewTextHandler(io.Discard, nil)))}
	go srv.ServeUDP(ctx, conn, visca.FramingIP)
	return int32(conn.LocalAddr().(*net.UDPAddr).Port)
}

func testCamera(port int32) db.Camera {
	return db.Camera{ID: 1, Slug: "cam-x", Host: "127.0.0.1", Port: port, Framing: "ip", Address: 1, TimeoutMs: 1000}
}

func TestPoolTraces(t *testing.T) {
	var buf bytes.Buffer
	pool := NewPool(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: LevelTrace, ReplaceAttr: ReplaceLevel})))
	t.Cleanup(pool.Close)
	if err := pool.Do(context.Background(), testCamera(startEmulator(t)), visca.ZoomStop()); err != nil {
		t.Fatal(err)
	}

	var lines []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line %q is not JSON: %v", l, err)
		}
		lines = append(lines, m)
	}
	if len(lines) < 2 || lines[0]["msg"] != "visca send" || lines[len(lines)-1]["msg"] != "visca recv" {
		t.Fatalf("log = %s, want a send then replies", buf.String())
	}
	for _, m := range lines {
		if m["level"] != "TRACE" {
			t.Errorf("level = %v, want TRACE", m["level"])
		}
		if m["camera"] != "cam-x" || m["desc"] == "" || m["hex"] == "" {
			t.Errorf("log line missing camera/desc/hex: %v", m)
		}
	}
	if hex := lines[0]["hex"].(string); !strings.HasPrefix(hex, "81 01 04 07 00") || !strings.HasSuffix(hex, "FF") {
		t.Errorf("send hex = %q, want the zoom stop message 81 01 04 07 00 FF", hex)
	}
	if desc := lines[len(lines)-1]["desc"].(string); !strings.Contains(desc, "completion") {
		t.Errorf("last reply desc = %q, want completion", desc)
	}
}

func TestPoolQuietAtDebug(t *testing.T) {
	var buf bytes.Buffer
	pool := NewPool(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(pool.Close)
	if err := pool.Do(context.Background(), testCamera(startEmulator(t)), visca.ZoomStop()); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("logged packets at debug level: %s", buf.String())
	}
}
