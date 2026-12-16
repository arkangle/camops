package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// AEModeBody is the exposure mode.
type AEModeBody struct {
	Mode string `json:"mode" enum:"auto,manual,shutter,iris,bright" doc:"auto = full auto; shutter / iris = priority modes"`
}

var aeModes = []visca.AEMode{visca.AEFullAuto, visca.AEManual, visca.AEShutterPriority, visca.AEIrisPriority, visca.AEBright}

func (s *Server) registerExposure(api huma.API) {
	huma.Register(api, op("get-exposure-mode", http.MethodGet, "/exposure/mode", "Exposure", "Get exposure mode", ""),
		func(ctx context.Context, in *SlugInput) (*struct{ Body AEModeBody }, error) {
			var m visca.AEMode
			err := s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { m, err = c.AEMode(ctx); return err })
			if err != nil {
				return nil, err
			}
			return &struct{ Body AEModeBody }{AEModeBody{m.String()}}, nil
		})
	huma.Register(api, op("set-exposure-mode", http.MethodPut, "/exposure/mode", "Exposure", "Set exposure mode", ""),
		func(ctx context.Context, in *struct {
			SlugInput
			Body AEModeBody
		}) (*Empty, error) {
			m, err := parseEnum(in.Body.Mode, aeModes...)
			if err != nil {
				return nil, err
			}
			return nil, s.do(ctx, in.Slug, "", visca.AEModeCmd(m))
		})
	s.registerOnOff(api, "backlight", "/exposure/backlight", "Exposure", "backlight compensation",
		visca.BacklightCmd, (*visca.Client).Backlight)
	s.registerOnOff(api, "exposure-compensation", "/exposure/compensation", "Exposure",
		"exposure compensation (on/off; set the amount with the expcomp setting)", visca.ExpCompCmd, nil)
}
