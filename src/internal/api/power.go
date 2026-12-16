package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

func (s *Server) registerPower(api huma.API) {
	huma.Register(api, op("get-power", http.MethodGet, "/power", "Power", "Get power state", "`off` means standby."),
		func(ctx context.Context, in *SlugInput) (*onOffOutput, error) {
			var p visca.Power
			err := s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { p, err = c.PowerStatus(ctx); return err })
			if err != nil {
				return nil, err
			}
			return &onOffOutput{OnOffBody{p.String()}}, nil
		})
	huma.Register(api, op("set-power", http.MethodPut, "/power", "Power", "Power on or standby", "`off` puts the camera in standby."),
		func(ctx context.Context, in *onOffInput) (*Empty, error) {
			p, err := parseEnum(in.Body.State, visca.PowerOn, visca.PowerOff)
			if err != nil {
				return nil, err
			}
			return nil, s.do(ctx, in.Slug, "", visca.PowerCmd(p))
		})
}
