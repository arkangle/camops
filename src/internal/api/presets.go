package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

type presetInput struct {
	SlugInput
	N int `path:"n" minimum:"0" maximum:"254" doc:"Preset number" example:"1"`
}

func (s *Server) registerPresets(api huma.API) {
	presets := []struct {
		id, method, path, summary, desc string
		build                           func(int) visca.Command
	}{
		{"set-preset", http.MethodPut, "/presets/{n}", "Store a preset",
			"Saves the camera's current position, zoom and focus as preset n. " +
				"VISCA cannot write preset values directly: move the camera first, then store.", visca.PresetSet},
		{"recall-preset", http.MethodPost, "/presets/{n}/recall", "Recall a preset", "Moves the camera to preset n.", visca.PresetRecall},
		{"delete-preset", http.MethodDelete, "/presets/{n}", "Clear a preset", "", visca.PresetReset},
	}
	for _, p := range presets {
		build := p.build
		huma.Register(api, op(p.id, p.method, p.path, "Presets", p.summary, p.desc),
			func(ctx context.Context, in *presetInput) (*Empty, error) {
				return nil, s.do(ctx, in.Slug, "", build(in.N))
			})
	}
}
