package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// parseEnum maps an API string (a visca enum's String() name) back to its
// value. Huma validates enum fields first, so a miss is a programming error
// surfaced as 422.
func parseEnum[T fmt.Stringer](s string, vals ...T) (T, error) {
	for _, v := range vals {
		if v.String() == s {
			return v, nil
		}
	}
	var zero T
	return zero, huma.Error422UnprocessableEntity(fmt.Sprintf("invalid value %q", s))
}

// drive sends start and, if d > 0, waits d then sends stop. The stop is sent
// even if the client disconnects meanwhile.
func (s *Server) drive(ctx context.Context, slug, hint string, start, stop visca.Command, d time.Duration) error {
	if err := start.Err(); err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	return s.with(ctx, slug, hint, func(c *visca.Client) error {
		if err := c.Do(ctx, start); err != nil {
			return err
		}
		if d <= 0 {
			return nil
		}
		select {
		case <-time.After(d):
		case <-ctx.Done():
		}
		return c.Do(context.WithoutCancel(ctx), stop)
	})
}

// OnOffBody is the body of an on/off state.
type OnOffBody struct {
	State string `json:"state" enum:"on,off" example:"on"`
}

type onOffInput struct {
	SlugInput
	Body OnOffBody
}

type onOffOutput struct{ Body OnOffBody }

// registerOnOff registers GET (if get is set) and PUT for an on/off toggle.
func (s *Server) registerOnOff(api huma.API, id, path, tag, what string, build func(visca.OnOff) visca.Command,
	get func(*visca.Client, context.Context) (visca.OnOff, error)) {
	if get != nil {
		huma.Register(api, op("get-"+id, http.MethodGet, path, tag, "Get "+what, ""),
			func(ctx context.Context, in *SlugInput) (*onOffOutput, error) {
				var v visca.OnOff
				err := s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { v, err = get(c, ctx); return err })
				if err != nil {
					return nil, err
				}
				return &onOffOutput{OnOffBody{v.String()}}, nil
			})
	}
	huma.Register(api, op("set-"+id, http.MethodPut, path, tag, "Set "+what, ""),
		func(ctx context.Context, in *onOffInput) (*Empty, error) {
			v, err := parseEnum(in.Body.State, visca.On, visca.Off)
			if err != nil {
				return nil, err
			}
			return nil, s.do(ctx, in.Slug, "", build(v))
		})
}
