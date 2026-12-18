package api_test

import (
	"strconv"
	"testing"

	"camera-control/internal/api"
)

func TestPresetRecords(t *testing.T) {
	c := newAPI(t)
	c.addCamera("emu", startEmulator(t))

	var list []api.PresetRecord
	c.call("GET", "/cameras/emu/presets", nil, 200, &list)
	if len(list) != 0 {
		t.Fatalf("presets at start: %+v", list)
	}
	c.call("PUT", "/cameras/emu/presets/3", nil, 204, nil)
	c.call("POST", "/cameras/emu/presets/7/recall", nil, 204, nil) // not stored through camops: not recorded
	c.call("GET", "/cameras/emu/presets", nil, 200, &list)
	if len(list) != 1 || list[0].Number != 3 || list[0].StoredAt.IsZero() || list[0].RecalledAt != nil {
		t.Fatalf("presets after store/recall: %+v", list)
	}
	c.call("POST", "/cameras/emu/presets/3/recall", nil, 204, nil)
	c.call("GET", "/cameras/emu/presets", nil, 200, &list)
	if len(list) != 1 || list[0].RecalledAt == nil {
		t.Fatalf("presets after recalling a stored one: %+v", list)
	}
	c.call("DELETE", "/cameras/emu/presets/3", nil, 204, nil)
	c.call("GET", "/cameras/emu/presets", nil, 200, &list)
	if len(list) != 0 {
		t.Fatalf("presets after clear: %+v", list)
	}
}

func TestBroadcasts(t *testing.T) {
	c := newAPI(t)
	c.addCamera("a", startEmulator(t))
	c.addCamera("b", startEmulator(t))

	var b api.Broadcast
	c.call("POST", "/broadcasts", map[string]any{"name": "Show", "cameras": []string{"b", "a"}}, 201, &b)
	if len(b.Cameras) != 2 || b.Cameras[0].Slug != "b" || b.Cameras[1].Slug != "a" {
		t.Fatalf("cameras: %+v", b.Cameras)
	}
	c.call("POST", "/broadcasts", map[string]any{"name": "Bad", "cameras": []string{"nope"}}, 422, nil)
	id := itoa(b.ID)

	var list []api.BroadcastSummary
	c.call("GET", "/broadcasts", nil, 200, &list)
	if len(list) != 1 || list[0].CameraCount != 2 {
		t.Fatalf("list: %+v", list)
	}

	// A button with a position shot on a and a preset shot on b.
	var bt api.Button
	c.call("POST", "/broadcasts/"+id+"/buttons", map[string]any{"name": "Wide", "shots": []map[string]any{
		{"camera": "a", "pan": 100, "tilt": 50, "zoom": 2000, "focus_mode": "manual", "focus": 1500},
		{"camera": "b", "preset": 4},
	}}, 201, &bt)
	if len(bt.Shots) != 2 {
		t.Fatalf("shots: %+v", bt.Shots)
	}
	bid := itoa(bt.ID)
	c.call("POST", "/broadcasts/"+id+"/buttons", map[string]any{"name": "X", "shots": []map[string]any{{"camera": "a"}}}, 422, nil)
	c.call("POST", "/broadcasts/"+id+"/buttons", map[string]any{"name": "X", "shots": []map[string]any{{"camera": "zz", "preset": 1}}}, 422, nil)

	// Store: b's preset 4 is stored on the camera (and recorded); a's position is read back.
	c.call("PUT", "/cameras/a/pantilt", map[string]any{"pan": -300, "tilt": 120}, 204, nil)
	c.call("PUT", "/cameras/a/zoom", map[string]any{"position": 5000}, 204, nil)
	c.call("PUT", "/cameras/b/pantilt", map[string]any{"pan": 700, "tilt": -40}, 204, nil)
	var run api.ButtonRun
	c.call("POST", "/broadcasts/"+id+"/buttons/"+bid+"/store", nil, 200, &run)
	for _, r := range run.Results {
		if r.Error != "" {
			t.Fatalf("store %s: %s", r.Camera, r.Error)
		}
	}
	var sa api.Shot
	for _, sh := range run.Button.Shots {
		if sh.Camera == "a" {
			sa = sh
		}
	}
	if sa.Pan == nil || *sa.Pan != -300 || *sa.Tilt != 120 || *sa.Zoom != 5000 || sa.FocusMode == nil || *sa.FocusMode != "auto" {
		t.Fatalf("stored shot a: %+v", sa)
	}
	var presets []api.PresetRecord
	c.call("GET", "/cameras/b/presets", nil, 200, &presets)
	if len(presets) != 1 || presets[0].Number != 4 {
		t.Fatalf("b presets: %+v", presets)
	}

	// Move both away, recall: each returns to the stored shot.
	c.call("POST", "/cameras/a/pantilt/home", nil, 204, nil)
	c.call("POST", "/cameras/b/pantilt/home", nil, 204, nil)
	c.call("POST", "/broadcasts/"+id+"/buttons/"+bid+"/recall", nil, 200, &run)
	for _, r := range run.Results {
		if r.Error != "" {
			t.Fatalf("recall %s: %s", r.Camera, r.Error)
		}
	}
	var pt api.PanTiltPosition
	c.call("GET", "/cameras/a/pantilt", nil, 200, &pt)
	if pt.Pan != -300 || pt.Tilt != 120 {
		t.Errorf("a after recall: %+v", pt)
	}
	c.call("GET", "/cameras/b/pantilt", nil, 200, &pt)
	if pt.Pan != 700 || pt.Tilt != -40 {
		t.Errorf("b after recall: %+v", pt)
	}

	// Reorder, rename, then drop camera b: its shot goes.
	var bt2 api.Button
	c.call("POST", "/broadcasts/"+id+"/buttons", map[string]any{"name": "Close", "shots": []map[string]any{{"camera": "a", "preset": 1}}}, 201, &bt2)
	c.call("PUT", "/broadcasts/"+id+"/buttons/order", map[string]any{"ids": []int64{bt2.ID}}, 200, &b)
	if b.Buttons[0].ID != bt2.ID || b.Buttons[1].ID != bt.ID {
		t.Fatalf("order: %+v", b.Buttons)
	}
	c.call("PATCH", "/broadcasts/"+id, map[string]any{"name": "Show 2", "cameras": []string{"a"}}, 200, &b)
	if b.Name != "Show 2" || len(b.Cameras) != 1 || len(b.Buttons[1].Shots) != 1 || b.Buttons[1].Shots[0].Camera != "a" {
		t.Fatalf("after dropping b: %+v", b)
	}

	c.call("DELETE", "/broadcasts/"+id+"/buttons/"+bid, nil, 204, nil)
	c.call("DELETE", "/broadcasts/"+id+"/buttons/"+bid, nil, 404, nil)
	c.call("DELETE", "/broadcasts/"+id, nil, 204, nil)
	c.call("GET", "/broadcasts/"+id, nil, 404, nil)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
