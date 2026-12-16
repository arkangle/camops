package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// WBModeBody is the white balance mode.
type WBModeBody struct {
	Mode string `json:"mode" enum:"auto,indoor,outdoor,one-push,atw,manual" doc:"manual uses the rgain/bgain settings"`
}

var wbModes = []visca.WBMode{visca.WBAuto, visca.WBIndoor, visca.WBOutdoor, visca.WBOnePush, visca.WBATW, visca.WBManual}

func (s *Server) registerWhiteBalance(api huma.API) {
	huma.Register(api, op("get-wb-mode", http.MethodGet, "/white-balance/mode", "White balance", "Get white balance mode", ""),
		func(ctx context.Context, in *SlugInput) (*struct{ Body WBModeBody }, error) {
			var m visca.WBMode
			err := s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { m, err = c.WBMode(ctx); return err })
			if err != nil {
				return nil, err
			}
			return &struct{ Body WBModeBody }{WBModeBody{m.String()}}, nil
		})
	huma.Register(api, op("set-wb-mode", http.MethodPut, "/white-balance/mode", "White balance", "Set white balance mode", ""),
		func(ctx context.Context, in *struct {
			SlugInput
			Body WBModeBody
		}) (*Empty, error) {
			m, err := parseEnum(in.Body.Mode, wbModes...)
			if err != nil {
				return nil, err
			}
			return nil, s.do(ctx, in.Slug, "", visca.WBModeCmd(m))
		})
	s.action(api, op("wb-one-push", http.MethodPost, "/white-balance/one-push", "White balance", "Run one-push calibration",
		"Point the camera at a white target first. Needs mode one-push."),
		"white balance mode must be one-push (PUT /white-balance/mode)", visca.WBOnePushTrigger())
}
