package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// PositionBody is an absolute zoom or focus position.
type PositionBody struct {
	Position uint16 `json:"position" maximum:"65535" example:"8192"`
}

type positionOutput struct{ Body PositionBody }

// ZoomDrive is the body of POST /zoom/drive.
type ZoomDrive struct {
	Direction  string `json:"direction" enum:"tele,wide" doc:"tele zooms in, wide zooms out"`
	Speed      *int   `json:"speed,omitempty" minimum:"0" maximum:"7" doc:"Speed 0 (slow) - 7 (fast); omit for the camera's standard speed"`
	DurationMs int    `json:"duration_ms,omitempty" minimum:"0" maximum:"10000" doc:"Stop automatically after this many milliseconds (max 10000); omit or 0 to keep moving until /stop"`
}

func speedOrStandard(p *int) int {
	if p == nil {
		return visca.StandardSpeed
	}
	return *p
}

func (s *Server) registerZoom(api huma.API) {
	huma.Register(api, op("get-zoom", http.MethodGet, "/zoom", "Zoom", "Get zoom position", "0 is full wide; 16384 (0x4000) is optical tele."),
		func(ctx context.Context, in *SlugInput) (*positionOutput, error) {
			var v uint16
			err := s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { v, err = c.ZoomPosition(ctx); return err })
			if err != nil {
				return nil, err
			}
			return &positionOutput{PositionBody{v}}, nil
		})
	huma.Register(api, op("set-zoom", http.MethodPut, "/zoom", "Zoom", "Zoom to a position",
		"0 is full wide; 16384 (0x4000) is optical tele. Values above that use digital zoom where supported."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body PositionBody
		}) (*Empty, error) {
			return nil, s.do(ctx, in.Slug, "", visca.ZoomDirect(in.Body.Position))
		})
	huma.Register(api, op("drive-zoom", http.MethodPost, "/zoom/drive", "Zoom", "Start zooming",
		"Zooms continuously until POST /zoom/stop, or for duration_ms."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body ZoomDrive
		}) (*Empty, error) {
			d, err := parseEnum(in.Body.Direction, visca.ZoomTeleDir, visca.ZoomWideDir)
			if err != nil {
				return nil, err
			}
			return nil, s.drive(ctx, in.Slug, "", visca.Zoom(d, speedOrStandard(in.Body.Speed)), visca.ZoomStop(),
				time.Duration(in.Body.DurationMs)*time.Millisecond)
		})
	s.action(api, op("stop-zoom", http.MethodPost, "/zoom/stop", "Zoom", "Stop zooming", ""), "", visca.ZoomStop())
}
