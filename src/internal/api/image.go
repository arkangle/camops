package api

import (
	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

func (s *Server) registerImage(api huma.API) {
	s.registerOnOff(api, "mirror", "/image/mirror", "Image", "mirror (left/right reverse)", visca.MirrorCmd, (*visca.Client).Mirror)
	s.registerOnOff(api, "flip", "/image/flip", "Image", "flip (vertical)", visca.FlipCmd, (*visca.Client).Flip)
}
