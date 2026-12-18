package api_test

import (
	"context"
	"net"
	"testing"
	"time"

	"camera-control/internal/api"
	"camera-control/internal/atem"
)

func startAtem(t *testing.T) (*atem.Emulator, int) {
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
	return e, conn.LocalAddr().(*net.UDPAddr).Port
}

// atemState polls GET /atem until cond holds.
func (c *client) atemState(cond func(api.AtemState) bool) api.AtemState {
	c.t.Helper()
	var st api.AtemState
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		c.call("GET", "/atem", nil, 200, &st)
		if cond(st) {
			return st
		}
	}
	c.t.Fatalf("atem state never matched: %+v", st)
	return st
}

func TestAtem(t *testing.T) {
	c := newAPI(t)
	emu, port := startAtem(t)

	// Nothing configured yet.
	var st api.AtemState
	c.call("GET", "/atem", nil, 200, &st)
	if st.Configured || st.Connected {
		t.Fatalf("unconfigured state %+v", st)
	}
	c.call("POST", "/atem/cut", nil, 409, nil)

	var set api.AtemSettings
	c.call("GET", "/atem/settings", nil, 200, &set)
	if set.Host != "" || set.Port != 9910 {
		t.Fatalf("default settings %+v", set)
	}
	c.call("PUT", "/atem/settings", map[string]any{"host": "127.0.0.1", "port": port}, 200, &set)

	// Cameras map to switcher inputs; an input can only be used once.
	c.call("POST", "/cameras", map[string]any{"slug": "pulpit", "name": "Pulpit", "host": "h", "port": 0, "atem_input": 2}, 201, nil)
	c.call("POST", "/cameras", map[string]any{"slug": "wide", "name": "Wide", "host": "h", "port": 0, "atem_input": 2}, 409, nil)
	var cam api.Camera
	c.call("POST", "/cameras", map[string]any{"slug": "wide", "name": "Wide", "host": "h", "port": 0}, 201, &cam)
	if cam.AtemInput != 0 {
		t.Fatalf("camera without input: %+v", cam)
	}
	c.call("PATCH", "/cameras/wide", map[string]any{"atem_input": 3}, 200, &cam)
	if cam.AtemInput != 3 {
		t.Fatalf("patched input: %+v", cam)
	}

	st = c.atemState(func(s api.AtemState) bool { return s.Connected })
	if st.Product != "ATEM Test" || *st.Program != 1 || *st.Preview != 2 || len(st.Inputs) != 6 {
		t.Fatalf("connected state %+v", st)
	}
	for _, in := range st.Inputs {
		want := map[int]string{2: "pulpit", 3: "wide"}[in.Number]
		if (in.Camera == nil) != (want == "") || (in.Camera != nil && *in.Camera != want) {
			t.Errorf("input %d camera %v, want %q", in.Number, in.Camera, want)
		}
	}

	c.call("POST", "/atem/preview/3", nil, 200, &st)
	if *st.Preview != 3 {
		t.Fatalf("preview: %+v", st)
	}
	c.call("POST", "/atem/preview/9", nil, 422, nil)
	c.call("POST", "/atem/cut", nil, 200, &st)
	if *st.Program != 3 || *st.Preview != 1 {
		t.Fatalf("cut: %+v", st)
	}
	c.call("POST", "/atem/program/2", nil, 200, &st)
	if *st.Program != 2 {
		t.Fatalf("program: %+v", st)
	}
	if st.FrameRate != 25 || st.MixRate == 0 {
		t.Fatalf("mix rate / frame rate: %+v", st)
	}
	c.call("PUT", "/atem/mix-rate", map[string]any{"frames": 50}, 200, &st)
	if st.MixRate != 50 {
		t.Fatalf("mix rate: %+v", st)
	}
	c.call("PUT", "/atem/mix-rate", map[string]any{"frames": 0}, 422, nil)
	c.call("PUT", "/atem/mix-rate", map[string]any{"frames": 300}, 422, nil)
	c.call("PUT", "/atem/mix-rate", map[string]any{"frames": 5}, 200, &st)
	c.call("POST", "/atem/auto", nil, 200, &st)
	if !st.InTransition && *st.Program != 1 {
		t.Fatalf("auto did not start: %+v", st)
	}
	c.atemState(func(s api.AtemState) bool {
		return s.Connected && *s.Program == 1 && *s.Preview == 2 && !s.InTransition
	})

	// Switching on the switcher itself shows up.
	emu.PressPreview(atem.SourceBars)
	c.atemState(func(s api.AtemState) bool { return s.Connected && *s.Preview == atem.SourceBars })

	// Clearing the host disconnects.
	c.call("PUT", "/atem/settings", map[string]any{"host": ""}, 200, nil)
	c.call("GET", "/atem", nil, 200, &st)
	if st.Configured || st.Connected {
		t.Fatalf("after clearing the host: %+v", st)
	}
	c.call("POST", "/atem/cut", nil, 409, nil)
}
