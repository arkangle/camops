package api

import (
	"camera-control/internal/db"
	"camera-control/internal/visca"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

// Camera is a registered camera.
type Camera struct {
	Slug        string    `json:"slug" doc:"Unique URL-friendly identifier" example:"stage-left"`
	Name        string    `json:"name" doc:"Display name" example:"Stage left"`
	Host        string    `json:"host" doc:"Camera hostname or IP address" example:"192.168.1.50"`
	Port        int32     `json:"port" doc:"UDP port"`
	Framing     string    `json:"framing" enum:"ip,raw" doc:"ip = Sony VISCA-over-IP, raw = plain VISCA over UDP"`
	Address     int       `json:"address" doc:"VISCA camera address 1-7" example:"1"`
	TimeoutMs   int       `json:"timeout_ms" doc:"Reply timeout per attempt, in milliseconds" example:"2000"`
	Retries     int       `json:"retries" doc:"Resends after a timeout" example:"0"`
	Description string    `json:"description" doc:"Free-form notes"`
	AtemInput   int       `json:"atem_input" doc:"ATEM switcher input the camera feeds; 0 for none" example:"1"`
	CreatedAt   time.Time `json:"created_at" doc:"Creation time"`
	UpdatedAt   time.Time `json:"updated_at" doc:"Last update time"`
}

func toCamera(c db.Camera) Camera {
	out := Camera{
		Slug: c.Slug, Name: c.Name, Host: c.Host, Framing: c.Framing, Port: c.Port,
		Address: int(c.Address), TimeoutMs: int(c.TimeoutMs), Retries: int(c.Retries),
		Description: c.Description, CreatedAt: c.CreatedAt.Time, UpdatedAt: c.UpdatedAt.Time,
	}
	if c.AtemInput != nil {
		out.AtemInput = int(*c.AtemInput)
	}
	return out
}

// CameraCreate is the body of POST /cameras.
type CameraCreate struct {
	Slug        string `json:"slug" pattern:"^[a-z0-9][a-z0-9-]{0,62}$" doc:"Unique identifier used in URLs: lowercase letters, digits and dashes" example:"stage-left"`
	Name        string `json:"name" minLength:"1" maxLength:"200" doc:"Display name" example:"Stage left"`
	Host        string `json:"host" minLength:"1" maxLength:"253" doc:"Camera hostname or IP address" example:"192.168.1.50"`
	Port        int32  `json:"port" minimum:"0" maximum:"65535" doc:"UDP port; 0 for the framing default (52381 ip, 1259 raw)"`
	Framing     string `json:"framing,omitempty" enum:"ip,raw" default:"ip" doc:"ip = Sony VISCA-over-IP, raw = plain VISCA over UDP"`
	Address     int    `json:"address,omitempty" minimum:"1" maximum:"7" default:"1" doc:"VISCA camera address"`
	TimeoutMs   int    `json:"timeout_ms,omitempty" minimum:"50" maximum:"60000" default:"2000" doc:"Reply timeout per attempt, in milliseconds"`
	Retries     int    `json:"retries,omitempty" minimum:"0" maximum:"10" default:"0" doc:"Resends after a timeout"`
	Description string `json:"description,omitempty" maxLength:"2000" doc:"Free-form notes"`
	AtemInput   int    `json:"atem_input,omitempty" minimum:"0" maximum:"40" doc:"ATEM switcher input the camera feeds; 0 for none"`
}

// CameraPatch is the body of PATCH /cameras/{slug}; omitted fields are kept.
type CameraPatch struct {
	Slug        *string `json:"slug,omitempty" pattern:"^[a-z0-9][a-z0-9-]{0,62}$" doc:"New slug (renames the camera's URLs)"`
	Name        *string `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Host        *string `json:"host,omitempty" minLength:"1" maxLength:"253"`
	Port        *int32  `json:"port,omitempty" minimum:"0" maximum:"65535" doc:"UDP port; 0 resets to the framing default"`
	Framing     *string `json:"framing,omitempty" enum:"ip,raw"`
	Address     *int    `json:"address,omitempty" minimum:"1" maximum:"7"`
	TimeoutMs   *int    `json:"timeout_ms,omitempty" minimum:"50" maximum:"60000"`
	Retries     *int    `json:"retries,omitempty" minimum:"0" maximum:"10"`
	Description *string `json:"description,omitempty" maxLength:"2000"`
	AtemInput   *int    `json:"atem_input,omitempty" minimum:"0" maximum:"40" doc:"ATEM switcher input; 0 removes it"`
}

// atemInput maps the API's 0-for-none input to the nullable column.
func atemInput(n int) *int32 {
	if n == 0 {
		return nil
	}
	v := int32(n)
	return &v
}

// portOrDefault returns port, or the framing's default UDP port when port is 0.
func portOrDefault(port int32, framing string) int32 {
	if port != 0 {
		return port
	}
	if framing == visca.FramingRaw.String() {
		return visca.DefaultPortRaw
	}
	return visca.DefaultPortIP
}

// dbError maps database errors (duplicate slug or ATEM input) to HTTP errors.
func dbError(err error, slug string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" { // unique_violation
		if pe.ConstraintName == "cameras_atem_input_key" {
			return huma.Error409Conflict("another camera already uses that ATEM input")
		}
		return huma.Error409Conflict("a camera with slug " + slug + " already exists")
	}
	return err
}

type cameraOutput struct{ Body Camera }

func (s *Server) registerCameras(api huma.API) {
	registry := func(id, method, path, summary, desc string, errs ...int) huma.Operation {
		return huma.Operation{
			OperationID: id, Method: method, Path: Prefix + "/cameras" + path,
			Tags: []string{"Cameras"}, Summary: summary, Description: desc, Errors: errs,
		}
	}

	huma.Register(api, registry("list-cameras", http.MethodGet, "", "List cameras", "All registered cameras, ordered by slug."),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []Camera }, error) {
			rows, err := s.q.ListCameras(ctx)
			if err != nil {
				return nil, err
			}
			out := &struct{ Body []Camera }{Body: make([]Camera, 0, len(rows))}
			for _, r := range rows {
				out.Body = append(out.Body, toCamera(r))
			}
			return out, nil
		})

	o := registry("create-camera", http.MethodPost, "", "Register a camera",
		"Adds a camera. Only slug, name, port, and host are required; port 0 means the framing default.", http.StatusConflict, http.StatusUnprocessableEntity)
	o.DefaultStatus = http.StatusCreated
	huma.Register(api, o, func(ctx context.Context, in *struct{ Body CameraCreate }) (*cameraOutput, error) {
		b := in.Body
		row, err := s.q.CreateCamera(ctx, db.CreateCameraParams{
			Slug: b.Slug, Name: b.Name, Host: b.Host, Port: portOrDefault(b.Port, b.Framing), Framing: b.Framing,
			Address: int32(b.Address), TimeoutMs: int32(b.TimeoutMs), Retries: int32(b.Retries),
			Description: b.Description, AtemInput: atemInput(b.AtemInput),
		})
		if err != nil {
			return nil, dbError(err, b.Slug)
		}
		return &cameraOutput{toCamera(row)}, nil
	})

	huma.Register(api, registry("get-camera", http.MethodGet, "/{slug}", "Get a camera", "", http.StatusNotFound),
		func(ctx context.Context, in *SlugInput) (*cameraOutput, error) {
			row, err := s.camera(ctx, in.Slug)
			if err != nil {
				return nil, err
			}
			return &cameraOutput{toCamera(row)}, nil
		})

	huma.Register(api, registry("update-camera", http.MethodPatch, "/{slug}", "Update a camera",
		"Changes only the fields given. The camera's connection is reopened with the new settings.",
		http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity),
		func(ctx context.Context, in *struct {
			SlugInput
			Body CameraPatch
		},
		) (*cameraOutput, error) {
			row, err := s.camera(ctx, in.Slug)
			if err != nil {
				return nil, err
			}
			b := in.Body
			p := db.UpdateCameraParams{
				ID: row.ID, Slug: row.Slug, Name: row.Name, Host: row.Host, Port: row.Port, Framing: row.Framing,
				Address: row.Address, TimeoutMs: row.TimeoutMs, Retries: row.Retries, Description: row.Description,
				AtemInput: row.AtemInput,
			}
			if b.AtemInput != nil {
				p.AtemInput = atemInput(*b.AtemInput)
			}
			set(&p.Slug, b.Slug)
			set(&p.Name, b.Name)
			set(&p.Host, b.Host)
			set(&p.Port, b.Port)
			set(&p.Framing, b.Framing)
			set(&p.Description, b.Description)
			setInt(&p.Address, b.Address)
			setInt(&p.TimeoutMs, b.TimeoutMs)
			setInt(&p.Retries, b.Retries)
			p.Port = portOrDefault(p.Port, p.Framing)
			updated, err := s.q.UpdateCamera(ctx, p)
			if err != nil {
				return nil, dbError(err, p.Slug)
			}
			s.pool.Invalidate(row.ID)
			return &cameraOutput{toCamera(updated)}, nil
		})

	huma.Register(api, registry("delete-camera", http.MethodDelete, "/{slug}", "Delete a camera", "", http.StatusNotFound),
		func(ctx context.Context, in *SlugInput) (*Empty, error) {
			row, err := s.camera(ctx, in.Slug)
			if err != nil {
				return nil, err
			}
			if _, err := s.q.DeleteCamera(ctx, row.Slug); err != nil {
				return nil, err
			}
			s.pool.Invalidate(row.ID)
			return nil, nil
		})

	huma.Register(api, op("get-status", http.MethodGet, "/status", "Cameras", "Get live camera state",
		"Reads power, zoom, focus, pan/tilt, white balance, exposure and image orientation in one call. "+
			"Values the camera refuses to report are null and listed in `unavailable`."),
		s.status)
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func setInt(dst *int32, v *int) {
	if v != nil {
		*dst = int32(*v)
	}
}

// Status is the combined live state of a camera.
type Status struct {
	Power       *string           `json:"power" enum:"on,off" doc:"on, or off (standby)"`
	Zoom        *uint16           `json:"zoom" doc:"Zoom position"`
	FocusMode   *string           `json:"focus_mode" enum:"auto,manual"`
	Focus       *uint16           `json:"focus" doc:"Focus position"`
	Pan         *int16            `json:"pan"`
	Tilt        *int16            `json:"tilt"`
	WBMode      *string           `json:"wb_mode" enum:"auto,indoor,outdoor,one-push,atw,manual"`
	AEMode      *string           `json:"ae_mode" enum:"auto,manual,shutter,iris,bright"`
	Mirror      *string           `json:"mirror" enum:"on,off"`
	Flip        *string           `json:"flip" enum:"on,off"`
	Unavailable map[string]string `json:"unavailable,omitempty" doc:"Values the camera refused to report, with the reason"`
}

func (s *Server) status(ctx context.Context, in *SlugInput) (*struct{ Body Status }, error) {
	var st Status
	err := s.with(ctx, in.Slug, "", func(c *visca.Client) error {
		// A VISCA error reply means the camera doesn't support that inquiry:
		// note it and carry on. Anything else (timeout, network) aborts.
		try := func(name string, fn func() error) error {
			err := fn()
			var ve *visca.Error
			if errors.As(err, &ve) {
				if st.Unavailable == nil {
					st.Unavailable = map[string]string{}
				}
				st.Unavailable[name] = ve.Code.String()
				return nil
			}
			return err
		}
		// Each step assigns its field only when the read succeeds, so refused
		// values stay null.
		str := func(v interface{ String() string }) *string { s := v.String(); return &s }
		steps := []struct {
			name string
			fn   func() error
		}{
			{"power", func() error {
				v, err := c.PowerStatus(ctx)
				if err == nil {
					st.Power = str(v)
				}
				return err
			}},
			{"zoom", func() error {
				v, err := c.ZoomPosition(ctx)
				if err == nil {
					st.Zoom = &v
				}
				return err
			}},
			{"focus_mode", func() error {
				v, err := c.FocusMode(ctx)
				if err == nil {
					st.FocusMode = str(v)
				}
				return err
			}},
			{"focus", func() error {
				v, err := c.FocusPosition(ctx)
				if err == nil {
					st.Focus = &v
				}
				return err
			}},
			{"pantilt", func() error {
				p, t, err := c.PanTiltPosition(ctx)
				if err == nil {
					st.Pan, st.Tilt = &p, &t
				}
				return err
			}},
			{"wb_mode", func() error {
				v, err := c.WBMode(ctx)
				if err == nil {
					st.WBMode = str(v)
				}
				return err
			}},
			{"ae_mode", func() error {
				v, err := c.AEMode(ctx)
				if err == nil {
					st.AEMode = str(v)
				}
				return err
			}},
			{"mirror", func() error {
				v, err := c.Mirror(ctx)
				if err == nil {
					st.Mirror = str(v)
				}
				return err
			}},
			{"flip", func() error {
				v, err := c.Flip(ctx)
				if err == nil {
					st.Flip = str(v)
				}
				return err
			}},
		}
		for _, step := range steps {
			if err := try(step.name, step.fn); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &struct{ Body Status }{st}, nil
}
