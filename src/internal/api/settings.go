package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

var settings = []visca.Setting{visca.SettingIris, visca.SettingShutter, visca.SettingGain, visca.SettingBright,
	visca.SettingExpComp, visca.SettingRGain, visca.SettingBGain}

// SettingInput names a setting of a camera. It must stay exported: Huma
// ignores the parameters of an unexported embedded struct, which left the
// set-setting handler with an empty name.
type SettingInput struct {
	SlugInput
	Name string `path:"name" enum:"iris,shutter,gain,bright,expcomp,rgain,bgain" doc:"Setting name"`
}

// SettingValue is a 0-255 setting value.
type SettingValue struct {
	Value uint8 `json:"value" doc:"Raw value 0-255; the valid range depends on the setting and camera" example:"8"`
}

func (s *Server) registerSettings(api huma.API) {
	huma.Register(api, op("get-setting", http.MethodGet, "/settings/{name}", "Settings", "Get a setting", ""),
		func(ctx context.Context, in *SettingInput) (*struct{ Body SettingValue }, error) {
			st, err := parseEnum(in.Name, settings...)
			if err != nil {
				return nil, err
			}
			var v byte
			err = s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { v, err = c.SettingValue(ctx, st); return err })
			if err != nil {
				return nil, err
			}
			return &struct{ Body SettingValue }{SettingValue{v}}, nil
		})
	huma.Register(api, op("set-setting", http.MethodPut, "/settings/{name}", "Settings", "Set a setting",
		"Sets an absolute value. Iris/shutter/gain/bright need the matching exposure mode; rgain/bgain need manual white balance."),
		func(ctx context.Context, in *struct {
			SettingInput
			Body SettingValue
		}) (*Empty, error) {
			st, err := parseEnum(in.Name, settings...)
			if err != nil {
				return nil, err
			}
			return nil, s.do(ctx, in.Slug, "the current exposure / white balance mode does not use this setting", visca.SettingDirect(st, in.Body.Value))
		})
	steps := []struct {
		op, summary string
		build       func(visca.Setting) visca.Command
	}{
		{"up", "Step a setting up", visca.SettingUp},
		{"down", "Step a setting down", visca.SettingDown},
		{"reset", "Reset a setting to its default", visca.SettingReset},
	}
	for _, st := range steps {
		build := st.build
		huma.Register(api, op(st.op+"-setting", http.MethodPost, "/settings/{name}/"+st.op, "Settings", st.summary, ""),
			func(ctx context.Context, in *SettingInput) (*Empty, error) {
				v, err := parseEnum(in.Name, settings...)
				if err != nil {
					return nil, err
				}
				return nil, s.do(ctx, in.Slug, "the current exposure / white balance mode does not use this setting", build(v))
			})
	}
}
