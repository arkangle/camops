package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"camera-control/internal/atem"
	"camera-control/internal/db"
)

// AtemSwitcher is a saved ATEM switcher.
type AtemSwitcher struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name" example:"Main"`
	Host      string    `json:"host" doc:"Switcher hostname or IP" example:"192.168.1.240"`
	Port      int       `json:"port" example:"9910"`
	Connected bool      `json:"connected" doc:"camops has a session with the switcher"`
	Product   string    `json:"product" doc:"Switcher model, while connected" example:"ATEM Mini Pro"`
	MixFrames int       `json:"mix_frames" doc:"Saved Auto (mix) length in frames; camops sets it on the switcher before each Auto" example:"25"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AtemSwitcherBody is the body of POST and PUT on switchers.
type AtemSwitcherBody struct {
	Name string `json:"name" minLength:"1" maxLength:"100" example:"Main"`
	Host string `json:"host" minLength:"1" maxLength:"253" doc:"Switcher hostname or IP" example:"192.168.1.240"`
	Port int    `json:"port,omitempty" minimum:"0" maximum:"65535" doc:"UDP control port; 0 for the default 9910" example:"9910"`
}

// AtemInput is one switcher source.
type AtemInput struct {
	Number    int     `json:"number" doc:"Source number: 0 Black, 1-4 HDMI on an ATEM Mini, 1000 Color Bars" example:"1"`
	Name      string  `json:"name" doc:"The switcher's long name for the input" example:"Camera 1"`
	ShortName string  `json:"short_name" doc:"The switcher's short name" example:"CAM1"`
	Camera    *string `json:"camera" doc:"Slug of the camera on this input, if any"`
}

// AtemCameraInput is a camera assigned to a switcher input.
type AtemCameraInput struct {
	Input  int    `json:"input" example:"1"`
	Camera string `json:"camera" doc:"Camera slug" example:"cam-1"`
}

// AtemState is a switcher's program and preview as camops last heard them.
type AtemState struct {
	ID           int64             `json:"id" doc:"Switcher id"`
	Name         string            `json:"name" doc:"Switcher name"`
	Address      string            `json:"address" doc:"host:port camops connects to"`
	MixFrames    int               `json:"mix_frames" doc:"Saved Auto (mix) length in frames; set even while not connected"`
	Cameras      []AtemCameraInput `json:"cameras" doc:"Which camera is on which input; set even while not connected"`
	Connected    bool              `json:"connected" doc:"camops has a session with the switcher; the fields below are only set while it does"`
	Product      string            `json:"product" doc:"Switcher model" example:"ATEM Mini Pro"`
	Inputs       []AtemInput       `json:"inputs"`
	Program      *int              `json:"program" doc:"Input on program (live)"`
	Preview      *int              `json:"preview" doc:"Input on preview"`
	InTransition bool              `json:"in_transition" doc:"An auto transition is running"`
	Position     int               `json:"position" doc:"Transition progress 0-10000 while in_transition"`
	MixRate      int               `json:"mix_rate" doc:"The switcher's own mix transition (Auto) length in frames"`
	FrameRate    float64           `json:"frame_rate" doc:"Frames per second of the switcher's video mode; 0 if unknown"`
}

// AtemMixRate sets the mix transition length.
type AtemMixRate struct {
	Frames int `json:"frames" minimum:"1" maximum:"250" doc:"Mix transition (Auto) length in frames" example:"25"`
}

// AtemCameraBody sets which camera is on a switcher input.
type AtemCameraBody struct {
	Camera string `json:"camera,omitempty" doc:"Camera slug; empty or omitted frees the input" example:"cam-1"`
}

// SwitcherPath addresses a switcher.
type SwitcherPath struct {
	ID int64 `path:"id" doc:"Switcher id"`
}

// AtemInputPath addresses a switcher input.
type AtemInputPath struct {
	ID    int64 `path:"id" doc:"Switcher id"`
	Input int   `path:"input" minimum:"0" maximum:"65535" doc:"Source number" example:"2"`
}

type atemOutput struct{ Body AtemState }

// switcher loads a switcher row, mapping a miss to 404.
func (s *Server) switcher(ctx context.Context, id int64) (db.AtemSwitcher, error) {
	sw, err := s.q.GetAtemSwitcher(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sw, huma.Error404NotFound(fmt.Sprintf("switcher %d not found", id))
	}
	return sw, err
}

// switcherError maps a duplicate switcher name to 409.
func switcherError(err error, name string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return huma.Error409Conflict("a switcher named " + name + " already exists")
	}
	return err
}

func (s *Server) toSwitcher(sw db.AtemSwitcher) AtemSwitcher {
	out := AtemSwitcher{ID: sw.ID, Name: sw.Name, Host: sw.Host, Port: int(sw.Port), MixFrames: int(sw.MixFrames),
		CreatedAt: sw.CreatedAt.Time, UpdatedAt: sw.UpdatedAt.Time}
	if c := s.atem.Client(sw.ID); c != nil {
		if st := c.State(); st.Connected {
			out.Connected, out.Product = true, st.Product
		}
	}
	return out
}

func switcherPort(p int) int32 {
	if p == 0 {
		return atem.DefaultPort
	}
	return int32(p)
}

func (s *Server) registerAtem(api huma.API) {
	o := func(id, method, path, summary, desc string, errs ...int) huma.Operation {
		return huma.Operation{
			OperationID: id, Method: method, Path: Prefix + "/atem/switchers" + path,
			Tags: []string{"ATEM"}, Summary: summary, Description: desc, Errors: errs,
		}
	}
	nf, cf, ue := http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity
	cmdErrs := []int{nf, cf, ue, http.StatusServiceUnavailable, http.StatusGatewayTimeout}
	type switcherOutput struct{ Body AtemSwitcher }

	huma.Register(api, o("list-atem-switchers", http.MethodGet, "", "List switchers", "Every saved switcher, by name, with whether camops is connected to it."),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []AtemSwitcher }, error) {
			rows, err := s.q.ListAtemSwitchers(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]AtemSwitcher, 0, len(rows))
			for _, r := range rows {
				out = append(out, s.toSwitcher(r))
			}
			return &struct{ Body []AtemSwitcher }{out}, nil
		})

	create := o("create-atem-switcher", http.MethodPost, "", "Add a switcher", "Saves a switcher and connects to it.", cf, ue)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *struct{ Body AtemSwitcherBody }) (*switcherOutput, error) {
		b := in.Body
		sw, err := s.q.CreateAtemSwitcher(ctx, db.CreateAtemSwitcherParams{Name: b.Name, Host: b.Host, Port: switcherPort(b.Port)})
		if err != nil {
			return nil, switcherError(err, b.Name)
		}
		s.atem.Configure(sw.ID, sw.Host, int(sw.Port))
		return &switcherOutput{s.toSwitcher(sw)}, nil
	})

	huma.Register(api, o("get-atem-switcher", http.MethodGet, "/{id}", "Get a switcher", "", nf),
		func(ctx context.Context, in *SwitcherPath) (*switcherOutput, error) {
			sw, err := s.switcher(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &switcherOutput{s.toSwitcher(sw)}, nil
		})

	huma.Register(api, o("update-atem-switcher", http.MethodPut, "/{id}", "Update a switcher",
		"Replaces the switcher's name and address; a new address reconnects.", nf, cf, ue),
		func(ctx context.Context, in *struct {
			SwitcherPath
			Body AtemSwitcherBody
		}) (*switcherOutput, error) {
			b := in.Body
			sw, err := s.q.UpdateAtemSwitcher(ctx, db.UpdateAtemSwitcherParams{ID: in.ID, Name: b.Name, Host: b.Host, Port: switcherPort(b.Port)})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, huma.Error404NotFound(fmt.Sprintf("switcher %d not found", in.ID))
			} else if err != nil {
				return nil, switcherError(err, b.Name)
			}
			s.atem.Configure(sw.ID, sw.Host, int(sw.Port))
			return &switcherOutput{s.toSwitcher(sw)}, nil
		})

	huma.Register(api, o("delete-atem-switcher", http.MethodDelete, "/{id}", "Delete a switcher",
		"Disconnects and forgets it. Broadcasts that used it are left without a switcher.", nf),
		func(ctx context.Context, in *SwitcherPath) (*Empty, error) {
			n, err := s.q.DeleteAtemSwitcher(ctx, in.ID)
			if err == nil && n == 0 {
				err = huma.Error404NotFound(fmt.Sprintf("switcher %d not found", in.ID))
			}
			if err == nil {
				s.atem.Remove(in.ID)
			}
			return nil, err
		})

	huma.Register(api, o("get-atem", http.MethodGet, "/{id}/state", "Get program and preview",
		"The switcher's inputs, program, preview and transition, as camops last heard them. "+
			"camops keeps a session open and the switcher reports every change, so this reads no device and is cheap to poll.", nf),
		func(ctx context.Context, in *SwitcherPath) (*atemOutput, error) {
			sw, err := s.switcher(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			st, err := s.atemState(ctx, sw)
			if err != nil {
				return nil, err
			}
			return &atemOutput{st}, nil
		})

	huma.Register(api, o("set-atem-camera", http.MethodPut, "/{id}/inputs/{input}", "Set the camera on an input",
		"Says which camera feeds a switcher input (1-40). A camera is on at most one input of a switcher, so this frees "+
			"the camera's previous input. An empty camera frees the input.", nf, ue),
		func(ctx context.Context, in *struct {
			AtemInputPath
			Body AtemCameraBody
		}) (*atemOutput, error) {
			sw, err := s.switcher(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if in.Input < 1 || in.Input > 40 {
				return nil, huma.Error422UnprocessableEntity("cameras can only be on inputs 1-40")
			}
			err = s.inTx(ctx, func(q *db.Queries) error {
				p := db.ClearAtemSwitcherInputParams{SwitcherID: sw.ID, Input: int32(in.Input)}
				var cam db.Camera
				if in.Body.Camera != "" {
					cam, err = q.GetCameraBySlug(ctx, in.Body.Camera)
					if errors.Is(err, pgx.ErrNoRows) {
						return huma.Error422UnprocessableEntity("camera " + in.Body.Camera + " not found")
					} else if err != nil {
						return err
					}
					p.CameraID = pgtype.Int8{Int64: cam.ID, Valid: true}
				}
				if err := q.ClearAtemSwitcherInput(ctx, p); err != nil || in.Body.Camera == "" {
					return err
				}
				return q.SetAtemSwitcherInput(ctx, db.SetAtemSwitcherInputParams{SwitcherID: sw.ID, Input: int32(in.Input), CameraID: cam.ID})
			})
			if err != nil {
				return nil, err
			}
			st, err := s.atemState(ctx, sw)
			if err != nil {
				return nil, err
			}
			return &atemOutput{st}, nil
		})

	type inputIn struct{ AtemInputPath }
	huma.Register(api, o("set-atem-preview", http.MethodPost, "/{id}/preview/{input}", "Select the preview input", "", cmdErrs...),
		func(ctx context.Context, in *inputIn) (*atemOutput, error) {
			return s.atemDo(ctx, in.ID, in.Input, func(c *atem.Client) error { return c.SetPreview(ctx, in.Input) },
				func(st atem.State) bool { return st.Preview == in.Input })
		})
	huma.Register(api, o("set-atem-program", http.MethodPost, "/{id}/program/{input}", "Put an input on program",
		"Takes the input live at once, without a transition; preview is unchanged.", cmdErrs...),
		func(ctx context.Context, in *inputIn) (*atemOutput, error) {
			return s.atemDo(ctx, in.ID, in.Input, func(c *atem.Client) error { return c.SetProgram(ctx, in.Input) },
				func(st atem.State) bool { return st.Program == in.Input })
		})
	huma.Register(api, o("atem-cut", http.MethodPost, "/{id}/cut", "Cut", "Swaps program and preview at once.", cmdErrs...),
		func(ctx context.Context, in *SwitcherPath) (*atemOutput, error) {
			var want int
			return s.atemDo(ctx, in.ID, -1, func(c *atem.Client) error {
				want = c.State().Preview
				return c.Cut(ctx)
			}, func(st atem.State) bool { return st.Program == want })
		})
	huma.Register(api, o("set-atem-mix-rate", http.MethodPut, "/{id}/mix-rate", "Set the Auto transition length",
		"Saves how many frames the mix transition (Auto) takes for this switcher, and sets it on the switcher "+
			"while connected, as Rate does there. Saved while not connected too; camops sets it before each Auto.",
		http.StatusNotFound, http.StatusBadGateway, http.StatusGatewayTimeout),
		func(ctx context.Context, in *struct {
			SwitcherPath
			Body AtemMixRate
		}) (*atemOutput, error) {
			n := in.Body.Frames
			sw, err := s.q.SetAtemSwitcherMixFrames(ctx, db.SetAtemSwitcherMixFramesParams{ID: in.ID, MixFrames: int32(n)})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, huma.Error404NotFound(fmt.Sprintf("switcher %d not found", in.ID))
			} else if err != nil {
				return nil, err
			}
			if c := s.atem.Client(sw.ID); c == nil || !c.State().Connected {
				st, err := s.atemState(ctx, sw)
				if err != nil {
					return nil, err
				}
				return &atemOutput{st}, nil
			}
			return s.atemDo(ctx, in.ID, -1, func(c *atem.Client) error { return c.SetMixRate(ctx, n) },
				func(st atem.State) bool { return st.MixRate == n })
		})
	huma.Register(api, o("atem-auto", http.MethodPost, "/{id}/auto", "Auto transition",
		"Runs the switcher's selected transition (a mix unless changed on the switcher) from preview to program, "+
			"first setting its length to the switcher's saved mix_frames if the switcher has another. "+
			"Returns once it has started; follow it with GET /atem/switchers/{id}/state.", cmdErrs...),
		func(ctx context.Context, in *SwitcherPath) (*atemOutput, error) {
			sw, err := s.switcher(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			n := int(sw.MixFrames)
			var want int
			return s.atemDo(ctx, in.ID, -1, func(c *atem.Client) error {
				if c.State().MixRate != n {
					if err := c.SetMixRate(ctx, n); err != nil {
						return err
					}
					wctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
					c.Wait(wctx, func(st atem.State) bool { return st.MixRate == n })
					cancel()
				}
				want = c.State().Preview
				return c.Auto(ctx)
			}, func(st atem.State) bool { return st.InTransition || st.Program == want })
		})
}

// atemDo checks the switcher is connected (and, unless input is -1, that it
// has the input), runs fn, then waits briefly for the switcher to report the
// change, and returns the state.
func (s *Server) atemDo(ctx context.Context, id int64, input int, fn func(*atem.Client) error, done func(atem.State) bool) (*atemOutput, error) {
	sw, err := s.switcher(ctx, id)
	if err != nil {
		return nil, err
	}
	c := s.atem.Client(id)
	if c == nil || !c.State().Connected {
		return nil, huma.Error503ServiceUnavailable("not connected to the ATEM switcher " + sw.Name)
	}
	if input >= 0 {
		if _, ok := c.State().Input(input); !ok {
			return nil, huma.Error422UnprocessableEntity("the switcher has no input " + strconv.Itoa(input))
		}
	}
	if err := fn(c); err != nil {
		switch {
		case errors.Is(err, atem.ErrNotConnected):
			return nil, huma.Error503ServiceUnavailable("lost the connection to the ATEM switcher")
		case errors.Is(err, atem.ErrTimeout):
			return nil, huma.Error504GatewayTimeout("the ATEM switcher did not acknowledge the command")
		}
		return nil, huma.Error502BadGateway(err.Error())
	}
	wctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	c.Wait(wctx, done) // on timeout, report whatever the switcher says now
	out, err := s.atemState(ctx, sw)
	if err != nil {
		return nil, err
	}
	return &atemOutput{out}, nil
}

// atemState reports a switcher's state with each input's camera.
func (s *Server) atemState(ctx context.Context, sw db.AtemSwitcher) (AtemState, error) {
	out := AtemState{ID: sw.ID, Name: sw.Name, Address: fmt.Sprintf("%s:%d", sw.Host, sw.Port), MixFrames: int(sw.MixFrames),
		Inputs: []AtemInput{}, Cameras: []AtemCameraInput{}}
	rows, err := s.q.ListAtemSwitcherInputs(ctx, sw.ID)
	if err != nil {
		return out, err
	}
	bySource := map[int]string{}
	for _, r := range rows {
		bySource[int(r.Input)] = r.CameraSlug
		out.Cameras = append(out.Cameras, AtemCameraInput{Input: int(r.Input), Camera: r.CameraSlug})
	}
	c := s.atem.Client(sw.ID)
	if c == nil {
		return out, nil
	}
	out.Address = c.Addr()
	st := c.State()
	if !st.Connected {
		return out, nil
	}
	out.Connected, out.Product = true, st.Product
	out.Program, out.Preview = &st.Program, &st.Preview
	out.InTransition, out.Position = st.InTransition, st.Position
	out.MixRate, out.FrameRate = st.MixRate, st.FrameRate
	for _, in := range st.Inputs {
		ai := AtemInput{Number: in.Number, Name: in.Name, ShortName: in.ShortName}
		if slug, ok := bySource[in.Number]; ok {
			ai.Camera = &slug
		}
		out.Inputs = append(out.Inputs, ai)
	}
	return out, nil
}
