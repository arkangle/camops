package atemcli

import (
	"bytes"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"camera-control/internal/atem"
)

func startEmulator(t *testing.T) (*atem.Emulator, *net.UDPAddr) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	e := atem.NewEmulator("ATEM Test")
	e.Frames, e.FrameDuration = 5, 10*time.Millisecond
	go e.Serve(ctx, conn)
	return e, conn.LocalAddr().(*net.UDPAddr)
}

// run executes atemctl with args against addr and returns stdout.
func run(t *testing.T, addr *net.UDPAddr, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(append([]string{"--host", addr.IP.String(), "--port", strconv.Itoa(addr.Port), "--timeout", "2s"}, args...))
	err := cmd.ExecuteContext(context.Background())
	return out.String(), err
}

func TestAtemctl(t *testing.T) {
	e, addr := startEmulator(t)

	out, err := run(t, addr, "status")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"product: ATEM Test", "program: 1 (Camera 1)", "preview: 2 (Camera 2)", "CAM1  Camera 1  PGM"} {
		if !strings.Contains(out, want) {
			t.Errorf("status missing %q:\n%s", want, out)
		}
	}

	if out, err = run(t, addr, "preview", "cam3"); err != nil || !strings.Contains(out, "preview: 3 (Camera 3)") {
		t.Fatalf("preview by short name: %v\n%s", err, out)
	}
	if out, err = run(t, addr, "cut"); err != nil || !strings.Contains(out, "program: 3 (Camera 3)") {
		t.Fatalf("cut: %v\n%s", err, out)
	}
	if out, err = run(t, addr, "program", "Color Bars"); err != nil || !strings.Contains(out, "program: 1000 (Color Bars)") {
		t.Fatalf("program by long name: %v\n%s", err, out)
	}
	if out, err = run(t, addr, "auto", "--wait"); err != nil || !strings.Contains(out, "program: 1 (Camera 1)") {
		t.Fatalf("auto: %v\n%s", err, out)
	}
	if _, err = run(t, addr, "preview", "9"); err == nil {
		t.Fatal("preview of a missing input succeeded")
	}
	if s := e.Snapshot(); s.Program != 1 || s.Preview != 1000 {
		t.Fatalf("emulator state %+v", s)
	}
	if out, err = run(t, addr, "rate", "12"); err != nil || !strings.Contains(out, "auto: 12 frames (0.48s)") {
		t.Fatalf("rate 12: %v\n%s", err, out)
	}
	if out, err = run(t, addr, "rate"); err != nil || !strings.Contains(out, "auto: 12 frames") {
		t.Fatalf("rate: %v\n%s", err, out)
	}
	if _, err = run(t, addr, "rate", "0"); err == nil {
		t.Fatal("rate 0 accepted")
	}
	if s := e.Snapshot(); s.MixRate != 12 {
		t.Fatalf("emulator mix rate %d", s.MixRate)
	}
	if out, err = run(t, addr, "--json", "status"); err != nil || !strings.Contains(out, `"program":1,`) {
		t.Fatalf("json status: %v\n%s", err, out)
	}
}
