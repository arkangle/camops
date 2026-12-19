package apiclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fake answers like the camops API, recording each request.
type fake struct {
	t    *testing.T
	reqs []string
	body map[string]map[string]any
}

func newFake(t *testing.T, routes map[string]func(w http.ResponseWriter)) (*Client, *fake) {
	f := &fake{t: t, body: map[string]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		f.reqs = append(f.reqs, key)
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Errorf("%s: body is not JSON: %s", key, b)
			}
			f.body[key] = m
		}
		if h, ok := routes[key]; ok {
			h(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL), f
}

func reply(v any) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
}

func TestProblemErrors(t *testing.T) {
	c, _ := newFake(t, map[string]func(http.ResponseWriter){
		"PUT /api/v1/cameras/cam-1/zoom": func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"title":"Unprocessable Entity","detail":"validation failed","errors":[{"message":"expected number <= 65535","location":"body.position"}]}`))
		},
		"GET /api/v1/cameras/cam-1/status": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusGatewayTimeout)
			_, _ = w.Write([]byte(`{"title":"Gateway Timeout","detail":"camera did not reply"}`))
		},
	})
	ctx := context.Background()
	err := c.Cam("cam-1").SetZoom(ctx, 70000)
	var e *Error
	if !errors.As(err, &e) || e.Status != 422 {
		t.Fatalf("err = %v, want a 422 *Error", err)
	}
	if want := "validation failed (position: expected number <= 65535)"; e.Message != want {
		t.Errorf("message = %q, want %q", e.Message, want)
	}
	if _, err := c.Cam("cam-1").Status(ctx); err == nil || err.Error() != "camera did not reply" {
		t.Errorf("status err = %v", err)
	}
}

func TestRequests(t *testing.T) {
	c, f := newFake(t, map[string]func(http.ResponseWriter){
		"POST /api/v1/atem/switchers/3/cut": reply(map[string]any{"connected": true, "program": 2, "preview": 1}),
		"GET /api/v1/cameras/cam-1/pantilt": reply(map[string]any{"pan": -100, "tilt": 20}),
		"GET /api/v1/cameras/cam-1/zoom":    reply(map[string]any{"position": 4096}),
		"GET /api/v1/cameras/cam-1/focus": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"detail":"network"}`))
		},
		"POST /api/v1/cameras/cam-1/raw": reply(map[string]any{"reply": "02"}),
	})
	ctx := context.Background()
	cam := c.Cam("cam-1")
	if err := cam.PanTiltMove(ctx, "up-left", 12, 10); err != nil {
		t.Fatal(err)
	}
	if b := f.body["POST /api/v1/cameras/cam-1/pantilt/move"]; b["direction"] != "up-left" || b["pan_speed"] != 12.0 || b["tilt_speed"] != 10.0 {
		t.Errorf("move body = %v", b)
	}
	if b, ok := f.body["POST /api/v1/cameras/cam-1/pantilt/stop"]; ok {
		t.Errorf("stop sent a body: %v", b)
	}
	if err := cam.PanTiltStop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := cam.PresetStore(ctx, 7); err != nil {
		t.Fatal(err)
	}
	st, err := c.AtemCut(ctx, 3)
	if err != nil || st.Program == nil || *st.Program != 2 {
		t.Fatalf("cut = %+v, %v", st, err)
	}

	// Parts: a failed part is nil and listed, the rest are read.
	s, err := cam.Parts(ctx, PTZFParts...)
	if err != nil {
		t.Fatal(err)
	}
	if s.Pan == nil || *s.Pan != -100 || s.Zoom == nil || *s.Zoom != 4096 || s.Focus != nil {
		t.Errorf("parts = %+v", s)
	}
	if s.Unavailable["focus"] != "network" {
		t.Errorf("unavailable = %v", s.Unavailable)
	}
	if r, err := cam.Raw(ctx, "81 09 04 00 FF"); err != nil || r != "02" {
		t.Errorf("raw = %q, %v", r, err)
	}

	want := []string{
		"POST /api/v1/cameras/cam-1/pantilt/move",
		"POST /api/v1/cameras/cam-1/pantilt/stop",
		"PUT /api/v1/cameras/cam-1/presets/7",
		"POST /api/v1/atem/switchers/3/cut",
		"GET /api/v1/cameras/cam-1/pantilt",
		"GET /api/v1/cameras/cam-1/zoom",
		"GET /api/v1/cameras/cam-1/focus",
		"POST /api/v1/cameras/cam-1/raw",
	}
	if len(f.reqs) != len(want) {
		t.Fatalf("requests = %v", f.reqs)
	}
	for i := range want {
		if f.reqs[i] != want[i] {
			t.Errorf("request %d = %s, want %s", i, f.reqs[i], want[i])
		}
	}
}

func TestTally(t *testing.T) {
	one, two := "cam-1", "cam-2"
	p, v := 1, 2
	s := &AtemState{Connected: true, Program: &p, Preview: &v, Inputs: []AtemInput{
		{Number: 1, Camera: &one}, {Number: 2, Camera: &two}, {Number: 3},
	}}
	if s.Tally("cam-1") != "program" || s.Tally("cam-2") != "preview" || s.Tally("cam-3") != "" {
		t.Error("wrong tally")
	}
	s.Connected = false
	if s.Tally("cam-1") != "" {
		t.Error("tally while disconnected")
	}
	var none *AtemState
	if none.Tally("cam-1") != "" {
		t.Error("tally of nil state")
	}
}
