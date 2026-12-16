package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// RawRequest is the body of POST /raw.
type RawRequest struct {
	Hex string `json:"hex" minLength:"6" doc:"Complete VISCA message, header through FF; spaces optional" example:"81 09 04 00 FF"`
}

// RawReply is the response of POST /raw.
type RawReply struct {
	Reply string `json:"reply" doc:"Reply data bytes as hex (empty for plain commands)" example:"02"`
}

func (s *Server) registerRaw(api huma.API) {
	huma.Register(api, op("send-raw", http.MethodPost, "/raw", "Raw", "Send a raw VISCA message",
		"Messages whose second byte is 09 are sent as inquiries. The camera address in the header is used as given."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body RawRequest
		}) (*struct{ Body RawReply }, error) {
			msg, err := visca.ParseHex(in.Body.Hex)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			cmd := visca.Raw(msg)
			if err := cmd.Err(); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			var data []byte
			err = s.with(ctx, in.Slug, "", func(c *visca.Client) (err error) { data, err = c.Inquire(ctx, cmd); return err })
			if err != nil {
				return nil, err
			}
			return &struct{ Body RawReply }{RawReply{fmt.Sprintf("% X", data)}}, nil
		})
}
