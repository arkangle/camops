package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/atem"
	"camera-control/internal/db"
)

// AtemSettings says where the ATEM switcher is.
type AtemSettings struct {
	Host string `json:"host" maxLength:"253" doc:"Switcher hostname or IP; empty when there is no switcher" example:"192.168.1.240"`
	Port int    `json:"port,omitempty" minimum:"0" maximum:"65535" doc:"UDP control port; 0 for the default 9910" example:"9910"`
}

// AtemInput is one switcher source.
type AtemInput struct {
	Number    int     `json:"number" doc:"Source number: 0 Black, 1-4 HDMI on an ATEM Mini, 1000 Color Bars" example:"1"`
	Name      string  `json:"name" doc:"The switcher's long name for the input" example:"Camera 1"`
	ShortName string  `json:"short_name" doc:"The switcher's short name" example:"CAM1"`
	Camera    *string `json:"camera" doc:"Slug of the camera on this input, if any"`
}

// AtemState is the switcher's program and preview as camops last heard them.
type AtemState struct {
	Configured   bool        `json:"configured" doc:"A switcher host is set"`
	Connected    bool        `json:"connected" doc:"camops has a session with the switcher; the fields below are only set while it does"`
	Address      string      `json:"address" doc:"host:port camops connects to"`
	Product      string      `json:"product" doc:"Switcher model" example:"ATEM Mini Pro"`
	Inputs       []AtemInput `json:"inputs"`
	Program      *int        `json:"program" doc:"Input on program (live)"`
	Preview      *int        `json:"preview" doc:"Input on preview"`
	InTransition bool        `json:"in_transition" doc:"An auto transition is running"`
	Position     int         `json:"position" doc:"Transition progress 0-10000 while in_transition"`
	MixRate      int         `json:"mix_rate" doc:"Mix transition (Auto) length in frames"`
	FrameRate    float64     `json:"frame_rate" doc:"Frames per second of the switcher's video mode; 0 if unknown"`
}

// AtemMixRate sets the mix transition length.
type AtemMixRate struct {
	Frames int `json:"frames" minimum:"1" maximum:"250" doc:"Mix transition (Auto) length in frames" example:"25"`
}

// AtemInputPath addresses a switcher input.
type AtemInputPath struct {
	Input int `path:"input" minimum:"0" maximum:"65535" doc:"Source number" example:"2"`
}

type atemOutput struct{ Body AtemState }

func (s *Server) registerAtem(api huma.API) {
	o := func(id, method, path, summary, desc string, errs ...int) huma.Operation {
		return huma.Operation{
			OperationID: id, Method: method, Path: Prefix + "/atem" + path,
			Tags: []string{"ATEM"}, Summary: summary, Description: desc, Errors: errs,
		}
	}

	huma.Register(api, o("get-atem-settings", http.MethodGet, "/settings", "Get the switcher settings", ""),
		func(ctx context.Context, _ *struct{}) (*struct{ Body AtemSettings }, error) {
			st, err := s.q.GetAtemSettings(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body AtemSettings }{AtemSettings{st.Host, int(st.Port)}}, nil
		})

	huma.Register(api, o("set-atem-settings", http.MethodPut, "/settings", "Set the switcher settings",
		"Saves where the switcher is and reconnects to it. An empty host disconnects.", http.StatusUnprocessableEntity),
		func(ctx context.Context, in *struct{ Body AtemSettings }) (*struct{ Body AtemSettings }, error) {
			port := in.Body.Port
			if port == 0 {
				port = atem.DefaultPort
			}
			st, err := s.q.SetAtemSettings(ctx, db.SetAtemSettingsParams{Host: in.Body.Host, Port: int32(port)})
			if err != nil {
				return nil, err
			}
			s.atem.Configure(st.Host, int(st.Port))
			return &struct{ Body AtemSettings }{AtemSettings{st.Host, int(st.Port)}}, nil
		})

	huma.Register(api, o("get-atem", http.MethodGet, "", "Get program and preview",
		"The switcher's inputs, program, preview and transition, as camops last heard them. "+
			"camops keeps a session open and the switcher reports every change, so this reads no device and is cheap to poll."),
		func(ctx context.Context, _ *struct{}) (*atemOutput, error) {
			st, err := s.atemState(ctx)
			if err != nil {
				return nil, err
			}
			return &atemOutput{st}, nil
		})

	type inputIn struct{ AtemInputPath }
	huma.Register(api, o("set-atem-preview", http.MethodPost, "/preview/{input}", "Select the preview input", "",
		http.StatusConflict, http.StatusUnprocessableEntity, http.StatusServiceUnavailable, http.StatusGatewayTimeout),
		func(ctx context.Context, in *inputIn) (*atemOutput, error) {
			return s.atemDo(ctx, in.Input, func(c *atem.Client) error { return c.SetPreview(ctx, in.Input) },
				func(st atem.State) bool { return st.Preview == in.Input })
		})
	huma.Register(api, o("set-atem-program", http.MethodPost, "/program/{input}", "Put an input on program",
		"Takes the input live at once, without a transition; preview is unchanged.",
		http.StatusConflict, http.StatusUnprocessableEntity, http.StatusServiceUnavailable, http.StatusGatewayTimeout),
		func(ctx context.Context, in *inputIn) (*atemOutput, error) {
			return s.atemDo(ctx, in.Input, func(c *atem.Client) error { return c.SetProgram(ctx, in.Input) },
				func(st atem.State) bool { return st.Program == in.Input })
		})
	huma.Register(api, o("atem-cut", http.MethodPost, "/cut", "Cut", "Swaps program and preview at once.",
		http.StatusConflict, http.StatusServiceUnavailable, http.StatusGatewayTimeout),
		func(ctx context.Context, _ *struct{}) (*atemOutput, error) {
			var want int
			return s.atemDo(ctx, -1, func(c *atem.Client) error {
				want = c.State().Preview
				return c.Cut(ctx)
			}, func(st atem.State) bool { return st.Program == want })
		})
	huma.Register(api, o("set-atem-mix-rate", http.MethodPut, "/mix-rate", "Set the Auto transition length",
		"Sets how many frames the mix transition (Auto) takes, as Rate does on the switcher.",
		http.StatusConflict, http.StatusUnprocessableEntity, http.StatusServiceUnavailable, http.StatusGatewayTimeout),
		func(ctx context.Context, in *struct{ Body AtemMixRate }) (*atemOutput, error) {
			n := in.Body.Frames
			return s.atemDo(ctx, -1, func(c *atem.Client) error { return c.SetMixRate(ctx, n) },
				func(st atem.State) bool { return st.MixRate == n })
		})
	huma.Register(api, o("atem-auto", http.MethodPost, "/auto", "Auto transition",
		"Runs the switcher's selected transition (a mix unless changed on the switcher) from preview to program. "+
			"Returns once it has started; follow it with GET /atem.",
		http.StatusConflict, http.StatusServiceUnavailable, http.StatusGatewayTimeout),
		func(ctx context.Context, _ *struct{}) (*atemOutput, error) {
			var want int
			return s.atemDo(ctx, -1, func(c *atem.Client) error {
				want = c.State().Preview
				return c.Auto(ctx)
			}, func(st atem.State) bool { return st.InTransition || st.Program == want })
		})
}

// atemDo checks the switcher is usable (and, unless input is -1, that it has
// the input), runs fn, then waits briefly for the switcher to report the
// change, and returns the state.
func (s *Server) atemDo(ctx context.Context, input int, fn func(*atem.Client) error, done func(atem.State) bool) (*atemOutput, error) {
	c := s.atem.Client()
	if c == nil {
		return nil, huma.Error409Conflict("no ATEM switcher is set up: set its host in the ATEM settings")
	}
	st := c.State()
	if !st.Connected {
		return nil, huma.Error503ServiceUnavailable("not connected to the ATEM switcher at " + c.Addr())
	}
	if input >= 0 {
		if _, ok := st.Input(input); !ok {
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
	out, err := s.atemState(ctx)
	if err != nil {
		return nil, err
	}
	return &atemOutput{out}, nil
}

// atemState reports the switcher state with each input's camera.
func (s *Server) atemState(ctx context.Context) (AtemState, error) {
	out := AtemState{Inputs: []AtemInput{}}
	c := s.atem.Client()
	if c == nil {
		return out, nil
	}
	out.Configured, out.Address = true, c.Addr()
	st := c.State()
	if !st.Connected {
		return out, nil
	}
	cams, err := s.q.ListCameras(ctx)
	if err != nil {
		return out, err
	}
	bySource := map[int]string{}
	for _, cam := range cams {
		if cam.AtemInput != nil {
			bySource[int(*cam.AtemInput)] = cam.Slug
		}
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
