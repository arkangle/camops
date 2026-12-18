package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/db"
	"camera-control/internal/visca"
)

type presetInput struct {
	SlugInput
	N int `path:"n" minimum:"0" maximum:"254" doc:"Preset number" example:"1"`
}

// PresetRecord is a preset camops knows to be set on the camera.
type PresetRecord struct {
	Number     int        `json:"number" example:"1"`
	StoredAt   *time.Time `json:"stored_at" doc:"Last stored through camops; null if only recalled (stored some other way)"`
	RecalledAt *time.Time `json:"recalled_at" doc:"Last recalled through camops"`
}

// presetStore stores preset n on the camera, then records it.
func (s *Server) presetStore(ctx context.Context, cam db.Camera, n int) error {
	return s.presetOp(ctx, cam, visca.PresetSet(n), func() error {
		return s.q.MarkPresetStored(ctx, db.MarkPresetStoredParams{CameraID: cam.ID, Number: int32(n)})
	})
}

// presetRecall recalls preset n, then records it (a recall that the camera
// accepts means the preset exists, even if it was stored outside camops).
func (s *Server) presetRecall(ctx context.Context, cam db.Camera, n int) error {
	return s.presetOp(ctx, cam, visca.PresetRecall(n), func() error {
		return s.q.MarkPresetRecalled(ctx, db.MarkPresetRecalledParams{CameraID: cam.ID, Number: int32(n)})
	})
}

// presetClear clears preset n, then forgets it.
func (s *Server) presetClear(ctx context.Context, cam db.Camera, n int) error {
	return s.presetOp(ctx, cam, visca.PresetReset(n), func() error {
		return s.q.DeleteCameraPreset(ctx, db.DeleteCameraPresetParams{CameraID: cam.ID, Number: int32(n)})
	})
}

// presetOp sends cmd and, once the camera has acknowledged it, runs record.
func (s *Server) presetOp(ctx context.Context, cam db.Camera, cmd visca.Command, record func() error) error {
	if err := cmd.Err(); err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	if err := httpError(s.pool.With(ctx, cam, func(c *visca.Client) error { return c.Do(ctx, cmd) }), ""); err != nil {
		return err
	}
	return record()
}

func toPresetRecord(p db.CameraPreset) PresetRecord {
	r := PresetRecord{Number: int(p.Number)}
	if p.StoredAt.Valid {
		r.StoredAt = &p.StoredAt.Time
	}
	if p.RecalledAt.Valid {
		r.RecalledAt = &p.RecalledAt.Time
	}
	return r
}

func (s *Server) registerPresets(api huma.API) {
	huma.Register(api, op("list-presets", http.MethodGet, "/presets", "Presets", "List known presets",
		"Presets stored, or successfully recalled, through camops. VISCA cannot ask a camera which presets are set, "+
			"so presets saved with the camera's own remote or web page appear only once recalled here."),
		func(ctx context.Context, in *SlugInput) (*struct{ Body []PresetRecord }, error) {
			cam, err := s.camera(ctx, in.Slug)
			if err != nil {
				return nil, err
			}
			rows, err := s.q.ListCameraPresets(ctx, cam.ID)
			if err != nil {
				return nil, err
			}
			out := make([]PresetRecord, 0, len(rows))
			for _, r := range rows {
				out = append(out, toPresetRecord(r))
			}
			return &struct{ Body []PresetRecord }{out}, nil
		})

	presets := []struct {
		id, method, path, summary, desc string
		run                             func(context.Context, db.Camera, int) error
	}{
		{"set-preset", http.MethodPut, "/presets/{n}", "Store a preset",
			"Saves the camera's current position, zoom and focus as preset n, and records it as set. " +
				"VISCA cannot write preset values directly: move the camera first, then store.", s.presetStore},
		{"recall-preset", http.MethodPost, "/presets/{n}/recall", "Recall a preset",
			"Moves the camera to preset n, and records it as set.", s.presetRecall},
		{"delete-preset", http.MethodDelete, "/presets/{n}", "Clear a preset", "Clears preset n and forgets it.", s.presetClear},
	}
	for _, p := range presets {
		run := p.run
		huma.Register(api, op(p.id, p.method, p.path, "Presets", p.summary, p.desc),
			func(ctx context.Context, in *presetInput) (*Empty, error) {
				cam, err := s.camera(ctx, in.Slug)
				if err != nil {
					return nil, err
				}
				return nil, run(ctx, cam, in.N)
			})
	}
}
