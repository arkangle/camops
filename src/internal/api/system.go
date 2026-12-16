package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

func (s *Server) registerSystem(api huma.API) {
	s.action(api, op("if-clear", http.MethodPost, "/system/if-clear", "System", "Clear command buffers",
		"Broadcast IF_Clear: cancels pending commands on the camera."), "", visca.IFClear())
	s.action(api, op("address-set", http.MethodPost, "/system/address-set", "System", "Assign addresses",
		"Broadcast AddressSet, for daisy-chained serial cameras."), "", visca.AddressSet())
	huma.Register(api, op("cancel-command", http.MethodPost, "/system/cancel", "System", "Cancel a running command",
		"Cancels the command executing in socket 1 or 2."),
		func(ctx context.Context, in *struct {
			SlugInput
			Body struct {
				Socket int `json:"socket" minimum:"1" maximum:"2" example:"1"`
			}
		}) (*Empty, error) {
			return nil, s.do(ctx, in.Slug, "", visca.CommandCancel(in.Body.Socket))
		})
	huma.Register(api, op("reset-sequence", http.MethodPost, "/system/reset-sequence", "System", "Reset the sequence number",
		"Resets the VISCA-over-IP sequence counter (ip framing only). The service also does this automatically on a sequence error."),
		func(ctx context.Context, in *SlugInput) (*Empty, error) {
			return nil, s.with(ctx, in.Slug, "", func(c *visca.Client) error { return c.ResetSequence(ctx) })
		})
}
