package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"camera-control/internal/db"
)

// PreferencesBody holds every preference: the move speeds every control and
// key uses, and how many preset buttons the preset grids show.
type PreferencesBody struct {
	PanSpeed    int32 `json:"pan_speed" minimum:"1" maximum:"24" doc:"Pan speed 1-24"`
	TiltSpeed   int32 `json:"tilt_speed" minimum:"1" maximum:"20" doc:"Tilt speed 1-20"`
	ZoomSpeed   int32 `json:"zoom_speed" minimum:"0" maximum:"7" doc:"Zoom speed 0 (slow) - 7 (fast)"`
	FocusSpeed  int32 `json:"focus_speed" minimum:"0" maximum:"7" doc:"Focus speed 0 (slow) - 7 (fast)"`
	PresetCount int32 `json:"preset_count" enum:"9,12,16" doc:"Preset buttons in the preset grids: 9 (3x3), 12 (4x3) or 16 (4x4)"`
}

// Preferences are camops-wide settings, shared by every browser. Each is a
// row of app_settings, by name.
type Preferences struct {
	PreferencesBody
	UpdatedAt time.Time `json:"updated_at" doc:"When any preference last changed"`
}

// PreferencesPatch changes some preferences; omitted ones are left alone.
type PreferencesPatch struct {
	PanSpeed    *int32 `json:"pan_speed,omitempty" minimum:"1" maximum:"24" doc:"Pan speed 1-24"`
	TiltSpeed   *int32 `json:"tilt_speed,omitempty" minimum:"1" maximum:"20" doc:"Tilt speed 1-20"`
	ZoomSpeed   *int32 `json:"zoom_speed,omitempty" minimum:"0" maximum:"7" doc:"Zoom speed 0 (slow) - 7 (fast)"`
	FocusSpeed  *int32 `json:"focus_speed,omitempty" minimum:"0" maximum:"7" doc:"Focus speed 0 (slow) - 7 (fast)"`
	PresetCount *int32 `json:"preset_count,omitempty" enum:"9,12,16" doc:"Preset buttons in the preset grids: 9, 12 or 16"`
}

// Preference is one setting.
type Preference struct {
	Name      string    `json:"name" example:"pan_speed"`
	Value     int32     `json:"value" example:"12"`
	UpdatedAt time.Time `json:"updated_at" doc:"When it last changed; zero if it has never been saved"`
}

// PreferenceInput names one preference.
type PreferenceInput struct {
	Name string `path:"name" enum:"pan_speed,tilt_speed,zoom_speed,focus_speed,preset_count" doc:"Preference name"`
}

// prefDef describes one preference: its row name, default and allowed values
// (a range, or a list when allowed is set), and where it sits in the bodies.
type prefDef struct {
	name     string
	def      int32
	min, max int32
	allowed  []int32
	full     func(*PreferencesBody) *int32
	patch    func(*PreferencesPatch) **int32
}

// The allowed values match the database's check on app_settings.
var prefDefs = []prefDef{
	{"pan_speed", 12, 1, 24, nil,
		func(b *PreferencesBody) *int32 { return &b.PanSpeed }, func(p *PreferencesPatch) **int32 { return &p.PanSpeed }},
	{"tilt_speed", 10, 1, 20, nil,
		func(b *PreferencesBody) *int32 { return &b.TiltSpeed }, func(p *PreferencesPatch) **int32 { return &p.TiltSpeed }},
	{"zoom_speed", 3, 0, 7, nil,
		func(b *PreferencesBody) *int32 { return &b.ZoomSpeed }, func(p *PreferencesPatch) **int32 { return &p.ZoomSpeed }},
	{"focus_speed", 3, 0, 7, nil,
		func(b *PreferencesBody) *int32 { return &b.FocusSpeed }, func(p *PreferencesPatch) **int32 { return &p.FocusSpeed }},
	{"preset_count", 16, 0, 0, []int32{9, 12, 16},
		func(b *PreferencesBody) *int32 { return &b.PresetCount }, func(p *PreferencesPatch) **int32 { return &p.PresetCount }},
}

func prefByName(name string) (prefDef, bool) {
	i := slices.IndexFunc(prefDefs, func(d prefDef) bool { return d.name == name })
	if i < 0 {
		return prefDef{}, false
	}
	return prefDefs[i], true
}

// check returns a 422 if v isn't allowed for d.
func (d prefDef) check(v int32) error {
	if d.allowed != nil {
		if !slices.Contains(d.allowed, v) {
			return huma.Error422UnprocessableEntity(fmt.Sprintf("%s must be one of %v", d.name, d.allowed))
		}
	} else if v < d.min || v > d.max {
		return huma.Error422UnprocessableEntity(fmt.Sprintf("%s must be %d-%d", d.name, d.min, d.max))
	}
	return nil
}

// readPreferences reads the settings rows, using defaults for missing ones;
// updated_at is the latest change.
func readPreferences(ctx context.Context, q *db.Queries) (Preferences, error) {
	rows, err := q.ListAppSettings(ctx)
	if err != nil {
		return Preferences{}, err
	}
	var p Preferences
	for _, d := range prefDefs {
		*d.full(&p.PreferencesBody) = d.def
	}
	for _, r := range rows {
		if d, ok := prefByName(r.Name); ok {
			*d.full(&p.PreferencesBody) = r.Value
		}
		if r.UpdatedAt.Time.After(p.UpdatedAt) {
			p.UpdatedAt = r.UpdatedAt.Time
		}
	}
	return p, nil
}

// readPreference reads one setting, or its default if it has no row.
func readPreference(ctx context.Context, q *db.Queries, d prefDef) (Preference, error) {
	r, err := q.GetAppSetting(ctx, d.name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preference{Name: d.name, Value: d.def}, nil
	} else if err != nil {
		return Preference{}, err
	}
	return Preference{Name: r.Name, Value: r.Value, UpdatedAt: r.UpdatedAt.Time}, nil
}

func (s *Server) registerPreferences(api huma.API) {
	o := func(id, method, path, summary, desc string, errs ...int) huma.Operation {
		return huma.Operation{
			OperationID: id, Method: method, Path: Prefix + "/preferences" + path,
			Tags: []string{"Preferences"}, Summary: summary, Description: desc, Errors: errs,
		}
	}
	ue := http.StatusUnprocessableEntity
	type allOutput struct{ Body Preferences }
	type oneOutput struct{ Body Preference }

	huma.Register(api, o("get-preferences", http.MethodGet, "", "Get all preferences", "Every preference, as one object."),
		func(ctx context.Context, _ *struct{}) (*allOutput, error) {
			p, err := readPreferences(ctx, s.q)
			if err != nil {
				return nil, err
			}
			return &allOutput{p}, nil
		})

	huma.Register(api, o("update-preferences", http.MethodPatch, "", "Update some preferences",
		"Saves the preferences given, together; omitted ones are left alone. Only changed ones get a new updated_at. "+
			"Returns every preference.", ue),
		func(ctx context.Context, in *struct{ Body PreferencesPatch }) (*allOutput, error) {
			var p Preferences
			err := s.inTx(ctx, func(q *db.Queries) error {
				for _, d := range prefDefs {
					v := *d.patch(&in.Body)
					if v == nil {
						continue
					}
					if err := d.check(*v); err != nil {
						return err
					}
					if err := q.SetAppSetting(ctx, db.SetAppSettingParams{Name: d.name, Value: *v}); err != nil {
						return err
					}
				}
				var err error
				p, err = readPreferences(ctx, q)
				return err
			})
			if err != nil {
				return nil, err
			}
			return &allOutput{p}, nil
		})

	huma.Register(api, o("get-preference", http.MethodGet, "/{name}", "Get one preference", "", ue),
		func(ctx context.Context, in *PreferenceInput) (*oneOutput, error) {
			d, _ := prefByName(in.Name) // the enum already refused unknown names
			p, err := readPreference(ctx, s.q, d)
			if err != nil {
				return nil, err
			}
			return &oneOutput{p}, nil
		})

	huma.Register(api, o("set-preference", http.MethodPut, "/{name}", "Set one preference",
		"Allowed values: pan_speed 1-24, tilt_speed 1-20, zoom_speed and focus_speed 0-7, preset_count 9, 12 or 16.", ue),
		func(ctx context.Context, in *struct {
			PreferenceInput
			Body struct {
				Value int32 `json:"value" example:"12"`
			}
		}) (*oneOutput, error) {
			d, _ := prefByName(in.Name)
			if err := d.check(in.Body.Value); err != nil {
				return nil, err
			}
			if err := s.q.SetAppSetting(ctx, db.SetAppSettingParams{Name: d.name, Value: in.Body.Value}); err != nil {
				return nil, err
			}
			p, err := readPreference(ctx, s.q, d)
			if err != nil {
				return nil, err
			}
			return &oneOutput{p}, nil
		})
}
