package api_test

import (
	"context"
	"fmt"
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

// atemState polls a switcher's state until cond holds.
func (c *client) atemState(id int64, cond func(api.AtemState) bool) api.AtemState {
	c.t.Helper()
	var st api.AtemState
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		c.call("GET", fmt.Sprintf("/atem/switchers/%d/state", id), nil, 200, &st)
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
	_, port2 := startAtem(t)

	var list []api.AtemSwitcher
	c.call("GET", "/atem/switchers", nil, 200, &list)
	if len(list) != 0 {
		t.Fatalf("switchers before any are saved: %+v", list)
	}
	c.call("GET", "/atem/switchers/1/state", nil, 404, nil)
	c.call("POST", "/atem/switchers/1/cut", nil, 404, nil)

	var main, spare api.AtemSwitcher
	c.call("POST", "/atem/switchers", map[string]any{"name": "Main", "host": "127.0.0.1", "port": port}, 201, &main)
	c.call("POST", "/atem/switchers", map[string]any{"name": "Spare", "host": "127.0.0.1", "port": port2}, 201, &spare)
	c.call("POST", "/atem/switchers", map[string]any{"name": "Main", "host": "h"}, 409, nil)
	c.call("POST", "/atem/switchers", map[string]any{"name": "No host", "host": ""}, 422, nil)
	base := fmt.Sprintf("/atem/switchers/%d", main.ID)
	spareBase := fmt.Sprintf("/atem/switchers/%d", spare.ID)

	// Cameras map to inputs per switcher: one camera per input, one input
	// per camera on each switcher, but different inputs on different ones.
	c.call("POST", "/cameras", map[string]any{"slug": "pulpit", "name": "Pulpit", "host": "h", "port": 0}, 201, nil)
	c.call("POST", "/cameras", map[string]any{"slug": "wide", "name": "Wide", "host": "h", "port": 0}, 201, nil)
	var st api.AtemState
	c.call("PUT", base+"/inputs/2", map[string]any{"camera": "pulpit"}, 200, nil)
	c.call("PUT", base+"/inputs/4", map[string]any{"camera": "wide"}, 200, nil)
	c.call("PUT", base+"/inputs/3", map[string]any{"camera": "wide"}, 200, &st) // moves wide off 4
	if len(st.Cameras) != 2 || st.Cameras[0] != (api.AtemCameraInput{Input: 2, Camera: "pulpit"}) ||
		st.Cameras[1] != (api.AtemCameraInput{Input: 3, Camera: "wide"}) {
		t.Fatalf("camera inputs: %+v", st.Cameras)
	}
	c.call("PUT", base+"/inputs/3", map[string]any{"camera": "nope"}, 422, nil)
	c.call("PUT", base+"/inputs/0", map[string]any{"camera": "wide"}, 422, nil)
	c.call("PUT", spareBase+"/inputs/1", map[string]any{"camera": "wide"}, 200, &st)
	if len(st.Cameras) != 1 || st.Cameras[0].Camera != "wide" {
		t.Fatalf("spare camera inputs: %+v", st.Cameras)
	}

	st = c.atemState(main.ID, func(s api.AtemState) bool { return s.Connected })
	if st.Name != "Main" || st.Product != "ATEM Test" || *st.Program != 1 || *st.Preview != 2 || len(st.Inputs) != 6 {
		t.Fatalf("connected state %+v", st)
	}
	for _, in := range st.Inputs {
		want := map[int]string{2: "pulpit", 3: "wide"}[in.Number]
		if (in.Camera == nil) != (want == "") || (in.Camera != nil && *in.Camera != want) {
			t.Errorf("input %d camera %v, want %q", in.Number, in.Camera, want)
		}
	}
	c.call("GET", "/atem/switchers", nil, 200, &list)
	if len(list) != 2 || list[0].Name != "Main" || list[1].Name != "Spare" {
		t.Fatalf("switcher list: %+v", list)
	}

	c.call("POST", base+"/preview/3", nil, 200, &st)
	if *st.Preview != 3 {
		t.Fatalf("preview: %+v", st)
	}
	c.call("POST", base+"/preview/9", nil, 422, nil)
	c.call("POST", base+"/cut", nil, 200, &st)
	if *st.Program != 3 || *st.Preview != 1 {
		t.Fatalf("cut: %+v", st)
	}
	c.call("POST", base+"/program/2", nil, 200, &st)
	if *st.Program != 2 {
		t.Fatalf("program: %+v", st)
	}
	if st.FrameRate != 25 || st.MixRate == 0 {
		t.Fatalf("mix rate / frame rate: %+v", st)
	}
	c.call("PUT", base+"/mix-rate", map[string]any{"frames": 50}, 200, &st)
	if st.MixRate != 50 {
		t.Fatalf("mix rate: %+v", st)
	}
	c.call("PUT", base+"/mix-rate", map[string]any{"frames": 0}, 422, nil)
	c.call("PUT", base+"/mix-rate", map[string]any{"frames": 300}, 422, nil)
	c.call("PUT", base+"/mix-rate", map[string]any{"frames": 5}, 200, &st)
	c.call("POST", base+"/auto", nil, 200, &st)
	if !st.InTransition && *st.Program != 1 {
		t.Fatalf("auto did not start: %+v", st)
	}
	c.atemState(main.ID, func(s api.AtemState) bool {
		return s.Connected && *s.Program == 1 && *s.Preview == 2 && !s.InTransition
	})

	// Switching on the switcher itself shows up.
	emu.PressPreview(atem.SourceBars)
	c.atemState(main.ID, func(s api.AtemState) bool { return s.Connected && *s.Preview == atem.SourceBars })

	// Freeing an input.
	c.call("PUT", base+"/inputs/2", map[string]any{}, 200, &st)
	if len(st.Cameras) != 1 || st.Cameras[0].Camera != "wide" {
		t.Fatalf("after freeing input 2: %+v", st.Cameras)
	}

	// A broadcast uses at most one switcher; deleting it leaves none.
	var b api.Broadcast
	c.call("POST", "/broadcasts", map[string]any{"name": "Show", "atem_switcher_id": 99}, 422, nil)
	c.call("POST", "/broadcasts", map[string]any{"name": "Show", "atem_switcher_id": spare.ID}, 201, &b)
	if b.AtemSwitcher == nil || b.AtemSwitcher.ID != spare.ID || b.AtemSwitcher.Name != "Spare" {
		t.Fatalf("broadcast switcher: %+v", b.AtemSwitcher)
	}
	c.call("PATCH", fmt.Sprintf("/broadcasts/%d", b.ID), map[string]any{"name": "Show 2"}, 200, &b)
	if b.AtemSwitcher == nil || b.AtemSwitcher.ID != spare.ID {
		t.Fatalf("switcher kept by patch: %+v", b.AtemSwitcher)
	}
	c.call("PATCH", fmt.Sprintf("/broadcasts/%d", b.ID), map[string]any{"atem_switcher_id": main.ID}, 200, &b)
	if b.AtemSwitcher == nil || b.AtemSwitcher.ID != main.ID {
		t.Fatalf("switcher changed by patch: %+v", b.AtemSwitcher)
	}
	c.call("DELETE", base, nil, 204, nil)
	c.call("GET", fmt.Sprintf("/broadcasts/%d", b.ID), nil, 200, &b)
	if b.AtemSwitcher != nil {
		t.Fatalf("broadcast kept a deleted switcher: %+v", b.AtemSwitcher)
	}
	c.call("POST", base+"/cut", nil, 404, nil)

	// Renaming and readdressing.
	var upd api.AtemSwitcher
	c.call("PUT", spareBase, map[string]any{"name": "Backup", "host": "127.0.0.1", "port": port2}, 200, &upd)
	if upd.Name != "Backup" {
		t.Fatalf("renamed switcher: %+v", upd)
	}
	c.call("PUT", "/atem/switchers/999", map[string]any{"name": "X", "host": "h"}, 404, nil)
}
