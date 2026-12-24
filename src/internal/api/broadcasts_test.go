package api_test

import (
	"fmt"
	"strconv"
	"testing"

	"camops/internal/api"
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
		// The position shot (a) returns its tile state; the preset shot (b) doesn't.
		switch st := r.Status; r.Camera {
		case "a":
			if st == nil || st.Pan == nil || *st.Pan != -300 || *st.Tilt != 120 || *st.Zoom != 5000 ||
				st.AEMode == nil || st.WBMode == nil || st.FocusMode == nil || st.Power != nil || st.Mirror != nil {
				t.Errorf("a recall status: %+v", st)
			}
		case "b":
			if st != nil {
				t.Errorf("b (preset) recall status: %+v", st)
			}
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

	// Recall only some cameras: b alone moves back.
	c.call("POST", "/cameras/a/pantilt/home", nil, 204, nil)
	c.call("POST", "/cameras/b/pantilt/home", nil, 204, nil)
	c.call("POST", "/broadcasts/"+id+"/buttons/"+bid+"/recall?camera=b", nil, 200, &run)
	if len(run.Results) != 1 || run.Results[0].Camera != "b" || run.Results[0].Error != "" {
		t.Fatalf("recall b only: %+v", run.Results)
	}
	c.call("GET", "/cameras/a/pantilt", nil, 200, &pt)
	if pt.Pan != 0 || pt.Tilt != 0 {
		t.Errorf("a moved on a b-only recall: %+v", pt)
	}
	c.call("GET", "/cameras/b/pantilt", nil, 200, &pt)
	if pt.Pan != 700 || pt.Tilt != -40 {
		t.Errorf("b after b-only recall: %+v", pt)
	}
	c.call("POST", "/broadcasts/"+id+"/buttons/"+bid+"/recall?camera=zz", nil, 422, nil)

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

func TestBroadcastCameraKeys(t *testing.T) {
	c := newAPI(t)
	for _, slug := range []string{"a", "b", "c"} {
		c.addCamera(slug, 1) // never contacted
	}
	keysOf := func(b api.Broadcast) map[string]string {
		out := map[string]string{}
		for _, cam := range b.Cameras {
			if cam.Key != nil {
				out[cam.Slug] = *cam.Key
			}
		}
		return out
	}
	expect := func(b api.Broadcast, want map[string]string) {
		t.Helper()
		if got := keysOf(b); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("keys %v, want %v", got, want)
		}
	}

	// Create: upper case is kept as lower case, function keys as F1-F12; b has none.
	var b api.Broadcast
	c.call("POST", "/broadcasts", map[string]any{"name": "Show", "cameras": []string{"a", "b", "c"},
		"camera_keys": map[string]string{"a": "Q", "c": "f5"}}, 201, &b)
	expect(b, map[string]string{"a": "q", "c": "F5"})
	id := itoa(b.ID)
	c.call("GET", "/broadcasts/"+id, nil, 200, &b)
	expect(b, map[string]string{"a": "q", "c": "F5"})

	// Reordering or dropping cameras keeps the remaining cameras' keys.
	c.call("PATCH", "/broadcasts/"+id, map[string]any{"cameras": []string{"c", "a"}}, 200, &b)
	if b.Cameras[0].Slug != "c" {
		t.Fatalf("order: %+v", b.Cameras)
	}
	expect(b, map[string]string{"a": "q", "c": "F5"})

	// Keys alone replace every key; a camera left out has none.
	c.call("PATCH", "/broadcasts/"+id, map[string]any{"camera_keys": map[string]string{"a": "1"}}, 200, &b)
	expect(b, map[string]string{"a": "1"})
	c.call("PATCH", "/broadcasts/"+id, map[string]any{"cameras": []string{"a", "b", "c"},
		"camera_keys": map[string]string{"a": "1", "b": "F12", "c": "x"}}, 200, &b)
	expect(b, map[string]string{"a": "1", "b": "F12", "c": "x"})

	// Bad keys change nothing.
	for _, bad := range []map[string]string{
		{"a": "1", "b": "1"}, // used twice
		{"a": "X", "b": "x"}, // same key, any case
		{"a": "f"},           // focus
		{"a": "c"},           // switcher cut
		{"a": "e"},           // exposure mode
		{"a": "w"},           // white balance
		{"a": "p"},           // switcher preview
		{"a": "v"},           // show/hide controls
		{"a": "-"},           // zoom
		{"a": " "},           // space
		{"a": "ab"},          // two characters
		{"a": "F13"},         // no such function key
		{"zz": "1"},          // not in the broadcast
	} {
		c.call("PATCH", "/broadcasts/"+id, map[string]any{"camera_keys": bad}, 422, nil)
	}
	c.call("GET", "/broadcasts/"+id, nil, 200, &b)
	expect(b, map[string]string{"a": "1", "b": "F12", "c": "x"})
}

// Storing a button saves each camera's exposure and white balance; recall
// sets them again after the move, for preset and position shots alike.
func TestButtonImage(t *testing.T) {
	c := newAPI(t)
	c.addCamera("a", startEmulator(t))
	c.addCamera("b", startEmulator(t))
	var b api.Broadcast
	c.call("POST", "/broadcasts", map[string]any{"name": "Img", "cameras": []string{"a", "b"}}, 201, &b)
	id := itoa(b.ID)

	// A shot from before images (none given) leaves exposure alone on recall.
	var legacy api.Button
	c.call("POST", "/broadcasts/"+id+"/buttons", map[string]any{"name": "Old", "shots": []map[string]any{
		{"camera": "a", "pan": 0, "tilt": 0, "zoom": 0}}}, 201, &legacy)
	c.call("PUT", "/cameras/a/exposure/mode", map[string]any{"mode": "iris"}, 204, nil)
	var run api.ButtonRun
	c.call("POST", "/broadcasts/"+id+"/buttons/"+itoa(legacy.ID)+"/recall", nil, 200, &run)
	var mode struct{ Mode string }
	c.call("GET", "/cameras/a/exposure/mode", nil, 200, &mode)
	if mode.Mode != "iris" {
		t.Fatalf("legacy recall changed exposure to %q", mode.Mode)
	}

	// a: manual exposure with iris 5, shutter 9, gain 3; b: manual WB, rgain 40.
	var bt api.Button
	c.call("POST", "/broadcasts/"+id+"/buttons", map[string]any{"name": "Look", "shots": []map[string]any{
		{"camera": "a", "pan": 0, "tilt": 0, "zoom": 0}, {"camera": "b", "preset": 2}}}, 201, &bt)
	bid := itoa(bt.ID)
	c.call("PUT", "/cameras/a/exposure/mode", map[string]any{"mode": "manual"}, 204, nil)
	for k, v := range map[string]int{"iris": 5, "shutter": 9, "gain": 3} {
		c.call("PUT", "/cameras/a/settings/"+k, map[string]any{"value": v}, 204, nil)
	}
	c.call("PUT", "/cameras/b/white-balance/mode", map[string]any{"mode": "manual"}, 204, nil)
	c.call("PUT", "/cameras/b/settings/rgain", map[string]any{"value": 40}, 204, nil)
	c.call("POST", "/broadcasts/"+id+"/buttons/"+bid+"/store", nil, 200, &run)
	for _, r := range run.Results {
		if r.Error != "" {
			t.Fatalf("store %s: %s", r.Camera, r.Error)
		}
	}
	img := map[string]*api.ShotImage{}
	for _, sh := range run.Button.Shots {
		img[sh.Camera] = sh.Image
	}
	if ia := img["a"]; ia == nil || *ia.AEMode != "manual" || *ia.Iris != 5 || *ia.Shutter != 9 || *ia.Gain != 3 ||
		ia.Bright != nil || ia.ExpComp != nil || ia.RGain != nil {
		t.Fatalf("stored image a: %+v", ia)
	}
	if ib := img["b"]; ib == nil || *ib.WBMode != "manual" || *ib.RGain != 40 || *ib.AEMode != "auto" || ib.Iris != nil {
		t.Fatalf("stored image b: %+v", ib)
	}

	// Change both, recall: the saved image comes back.
	c.call("PUT", "/cameras/a/settings/iris", map[string]any{"value": 12}, 204, nil)
	c.call("PUT", "/cameras/a/exposure/mode", map[string]any{"mode": "auto"}, 204, nil)
	c.call("PUT", "/cameras/b/white-balance/mode", map[string]any{"mode": "indoor"}, 204, nil)
	c.call("POST", "/broadcasts/"+id+"/buttons/"+bid+"/recall", nil, 200, &run)
	for _, r := range run.Results {
		if r.Error != "" {
			t.Fatalf("recall %s: %s", r.Camera, r.Error)
		}
	}
	c.call("GET", "/cameras/a/exposure/mode", nil, 200, &mode)
	var sv api.SettingValue
	c.call("GET", "/cameras/a/settings/iris", nil, 200, &sv)
	if mode.Mode != "manual" || sv.Value != 5 {
		t.Errorf("a after recall: mode %q iris %d", mode.Mode, sv.Value)
	}
	c.call("GET", "/cameras/b/white-balance/mode", nil, 200, &mode)
	c.call("GET", "/cameras/b/settings/rgain", nil, 200, &sv)
	if mode.Mode != "manual" || sv.Value != 40 {
		t.Errorf("b after recall: wb %q rgain %d", mode.Mode, sv.Value)
	}

	// Values without their mode are dropped when saved.
	c.call("PATCH", "/broadcasts/"+id+"/buttons/"+bid, map[string]any{"name": "Look", "shots": []map[string]any{
		{"camera": "a", "pan": 0, "tilt": 0, "zoom": 0, "image": map[string]any{"ae_mode": "iris", "iris": 4, "gain": 7}}}}, 200, &bt)
	if ia := bt.Shots[0].Image; ia == nil || *ia.Iris != 4 || ia.Gain != nil {
		t.Errorf("trimmed image: %+v", ia)
	}
}
