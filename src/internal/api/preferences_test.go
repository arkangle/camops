package api_test

import (
	"net/http"
	"testing"
)

func TestPreferences(t *testing.T) {
	c := newAPI(t)
	type prefs struct {
		PanSpeed    int `json:"pan_speed"`
		TiltSpeed   int `json:"tilt_speed"`
		ZoomSpeed   int `json:"zoom_speed"`
		FocusSpeed  int `json:"focus_speed"`
		PresetCount int `json:"preset_count"`
	}
	type pref struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	all := func(want prefs) {
		t.Helper()
		var got prefs
		c.call(http.MethodGet, "/preferences", nil, http.StatusOK, &got)
		if got != want {
			t.Fatalf("preferences %+v, want %+v", got, want)
		}
	}
	one := func(name string, want int) {
		t.Helper()
		var got pref
		c.call(http.MethodGet, "/preferences/"+name, nil, http.StatusOK, &got)
		if got != (pref{name, want}) {
			t.Fatalf("%s: %+v, want %d", name, got, want)
		}
	}

	// No rows yet: the defaults, as a whole and one at a time.
	all(prefs{12, 10, 3, 3, 16})
	one("pan_speed", 12)
	one("preset_count", 16)

	// One setting.
	var got pref
	c.call(http.MethodPut, "/preferences/preset_count", map[string]int{"value": 9}, http.StatusOK, &got)
	if got != (pref{"preset_count", 9}) {
		t.Fatalf("put one: %+v", got)
	}
	one("preset_count", 9)
	all(prefs{12, 10, 3, 3, 9})

	// Some settings; the others are left alone.
	var gotAll prefs
	c.call(http.MethodPatch, "/preferences", map[string]int{"pan_speed": 20, "zoom_speed": 0}, http.StatusOK, &gotAll)
	if want := (prefs{20, 10, 0, 3, 9}); gotAll != want {
		t.Fatalf("patch: %+v, want %+v", gotAll, want)
	}
	all(prefs{20, 10, 0, 3, 9})

	// Bad values and names change nothing.
	c.call(http.MethodPut, "/preferences/preset_count", map[string]int{"value": 10}, http.StatusUnprocessableEntity, nil)
	c.call(http.MethodPut, "/preferences/pan_speed", map[string]int{"value": 25}, http.StatusUnprocessableEntity, nil)
	c.call(http.MethodPut, "/preferences/zoom_speed", map[string]int{"value": -1}, http.StatusUnprocessableEntity, nil)
	c.call(http.MethodPut, "/preferences/bogus", map[string]int{"value": 1}, http.StatusUnprocessableEntity, nil)
	c.call(http.MethodGet, "/preferences/bogus", nil, http.StatusUnprocessableEntity, nil)
	// A bad value in a patch refuses the whole patch.
	c.call(http.MethodPatch, "/preferences", map[string]int{"tilt_speed": 5, "focus_speed": 8}, http.StatusUnprocessableEntity, nil)
	all(prefs{20, 10, 0, 3, 9})
}
