package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// Pan/tilt speed defaults, matching camctl's.
const (
	defaultPanSpeed  = 0x0C
	defaultTiltSpeed = 0x0A
)

// PanTiltPosition is the response of GET /pantilt.
type PanTiltPosition struct {
	Pan  int16 `json:"pan" example:"0"`
	Tilt int16 `json:"tilt" example:"0"`
}

// PanTiltTarget is the body of PUT /pantilt and POST /pantilt/relative.
type PanTiltTarget struct {
	Pan       int16 `json:"pan" doc:"Pan position (absolute) or offset (relative); negative is left" example:"-1200"`
	Tilt      int16 `json:"tilt" doc:"Tilt position (absolute) or offset (relative); negative is down" example:"300"`
	PanSpeed  uint8 `json:"pan_speed,omitempty" minimum:"1" maximum:"24" default:"12" doc:"Pan speed 1-24"`
	TiltSpeed uint8 `json:"tilt_speed,omitempty" minimum:"1" maximum:"20" default:"10" doc:"Tilt speed 1-20"`
}

// PanTiltMove is the body of POST /pantilt/move.
type PanTiltMove struct {
	Direction  string `json:"direction" enum:"up,down,left,right,up-left,up-right,down-left,down-right"`
	PanSpeed   uint8  `json:"pan_speed,omitempty" minimum:"1" maximum:"24" default:"12" doc:"Pan speed 1-24"`
	TiltSpeed  uint8  `json:"tilt_speed,omitempty" minimum:"1" maximum:"20" default:"10" doc:"Tilt speed 1-20"`
	DurationMs int    `json:"duration_ms,omitempty" minimum:"0" maximum:"10000" doc:"Stop automatically after this many milliseconds (max 10000); omit or 0 to keep moving until /stop"`
}

type panTiltTargetInput struct {
	SlugInput
	Body PanTiltTarget
}

func speeds(pan, tilt uint8) (uint8, uint8) {
	if pan == 0 {
		pan = defaultPanSpeed
	}
	if tilt == 0 {
		tilt = defaultTiltSpeed
	}
	return pan, tilt
}

func (s *Server) registerPanTilt(api huma.API) {
	huma.Register(api, op("get-pantilt", http.MethodGet, "/pantilt", "Pan/Tilt", "Get pan/tilt position", ""),
		func(ctx context.Context, in *SlugInput) (*struct{ Body PanTiltPosition }, error) {
			var p, t int16
			err := s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { p, t, err = c.PanTiltPosition(ctx); return err })
			if err != nil {
				return nil, err
			}
			return &struct{ Body PanTiltPosition }{PanTiltPosition{p, t}}, nil
		})
	huma.Register(api, op("set-pantilt", http.MethodPut, "/pantilt", "Pan/Tilt", "Move to an absolute position", ""),
		func(ctx context.Context, in *panTiltTargetInput) (*Empty, error) {
			b := in.Body
			ps, ts := speeds(b.PanSpeed, b.TiltSpeed)
			return nil, s.do(ctx, in.Slug, "", visca.PanTiltAbsolute(ps, ts, b.Pan, b.Tilt))
		})
	huma.Register(api, op("move-pantilt-relative", http.MethodPost, "/pantilt/relative", "Pan/Tilt", "Move by an offset",
		"Moves relative to the current position."),
		func(ctx context.Context, in *panTiltTargetInput) (*Empty, error) {
			b := in.Body
			ps, ts := speeds(b.PanSpeed, b.TiltSpeed)
			return nil, s.do(ctx, in.Slug, "", visca.PanTiltRelative(ps, ts, b.Pan, b.Tilt))
		})
	huma.Register(api, op("move-pantilt", http.MethodPost, "/pantilt/move", "Pan/Tilt", "Start a continuous move",
		"Moves until POST /pantilt/stop, or for duration_ms."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body PanTiltMove
		}) (*Empty, error) {
			b := in.Body
			d, err := parseEnum(b.Direction, visca.Directions[1:]...)
			if err != nil {
				return nil, err
			}
			ps, ts := speeds(b.PanSpeed, b.TiltSpeed)
			return nil, s.drive(ctx, in.Slug, "", visca.PanTiltMove(d, ps, ts), visca.PanTiltStop(),
				time.Duration(b.DurationMs)*time.Millisecond)
		})
	s.action(api, op("stop-pantilt", http.MethodPost, "/pantilt/stop", "Pan/Tilt", "Stop moving", ""), "", visca.PanTiltStop())
	s.action(api, op("home-pantilt", http.MethodPost, "/pantilt/home", "Pan/Tilt", "Go to home position", ""), "", visca.PanTiltHome())
	s.action(api, op("reset-pantilt", http.MethodPost, "/pantilt/reset", "Pan/Tilt", "Recalibrate pan/tilt",
		"Re-initialises the head; it sweeps its full range."), "", visca.PanTiltReset())
}
