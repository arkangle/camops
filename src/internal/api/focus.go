package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

const manualFocusHint = "focus moves need manual focus mode (PUT /focus/mode {\"mode\":\"manual\"})"

// FocusState is the response of GET /focus.
type FocusState struct {
	Mode     string `json:"mode" enum:"auto,manual"`
	Position uint16 `json:"position" example:"4096"`
}

// FocusModeBody is the body of PUT /focus/mode.
type FocusModeBody struct {
	Mode string `json:"mode" enum:"auto,manual,toggle" doc:"toggle switches between auto and manual"`
}

// FocusDrive is the body of POST /focus/drive.
type FocusDrive struct {
	Direction  string `json:"direction" enum:"far,near"`
	Speed      *int   `json:"speed,omitempty" minimum:"0" maximum:"7" doc:"Speed 0 (slow) - 7 (fast); omit for the camera's standard speed"`
	DurationMs int    `json:"duration_ms,omitempty" minimum:"0" maximum:"10000" doc:"Stop automatically after this many milliseconds (max 10000); omit or 0 to keep moving until /stop"`
}

func (s *Server) registerFocus(api huma.API) {
	huma.Register(api, op("get-focus", http.MethodGet, "/focus", "Focus", "Get focus mode and position", ""),
		func(ctx context.Context, in *SlugInput) (*struct{ Body FocusState }, error) {
			var st FocusState
			err := s.with(ctx, in.Slug, "", func(c *visca.Client) error {
				m, err := c.FocusMode(ctx)
				if err != nil {
					return err
				}
				p, err := c.FocusPosition(ctx)
				st = FocusState{m.String(), p}
				return err
			})
			if err != nil {
				return nil, err
			}
			return &struct{ Body FocusState }{st}, nil
		})
	huma.Register(api, op("set-focus-mode", http.MethodPut, "/focus/mode", "Focus", "Set focus mode", ""),
		func(ctx context.Context, in *struct {
			SlugInput
			Body FocusModeBody
		}) (*Empty, error) {
			m, err := parseEnum(in.Body.Mode, visca.FocusAuto, visca.FocusManual, visca.FocusToggle)
			if err != nil {
				return nil, err
			}
			return nil, s.do(ctx, in.Slug, "", visca.FocusModeCmd(m))
		})
	huma.Register(api, op("set-focus-position", http.MethodPut, "/focus/position", "Focus", "Focus to a position",
		"Needs manual focus mode."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body PositionBody
		}) (*Empty, error) {
			return nil, s.do(ctx, in.Slug, manualFocusHint, visca.FocusDirect(in.Body.Position))
		})
	huma.Register(api, op("drive-focus", http.MethodPost, "/focus/drive", "Focus", "Start a focus move",
		"Moves focus continuously until POST /focus/stop, or for duration_ms. Needs manual focus mode."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body FocusDrive
		}) (*Empty, error) {
			d, err := parseEnum(in.Body.Direction, visca.FocusFarDir, visca.FocusNearDir)
			if err != nil {
				return nil, err
			}
			return nil, s.drive(ctx, in.Slug, manualFocusHint, visca.Focus(d, speedOrStandard(in.Body.Speed)), visca.FocusStop(),
				time.Duration(in.Body.DurationMs)*time.Millisecond)
		})
	s.action(api, op("stop-focus", http.MethodPost, "/focus/stop", "Focus", "Stop a focus move", ""), "", visca.FocusStop())
	s.action(api, op("focus-one-push", http.MethodPost, "/focus/one-push", "Focus", "One-Push auto focus",
		"Focuses once automatically, then holds."), "", visca.FocusOnePush())
	s.action(api, op("focus-infinity", http.MethodPost, "/focus/infinity", "Focus", "Focus to infinity",
		"Needs manual focus mode."), manualFocusHint, visca.FocusInfinity())
}
