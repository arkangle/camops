package api

import (
	"context"
	"errors"
	"net"

	"github.com/danielgtaylor/huma/v2"

	"camera-control/internal/visca"
)

// httpError maps camera and network errors to HTTP status errors. hint, if
// set, is appended to the message when the camera reports the command as not
// executable in its current state.
func httpError(err error, hint string) error {
	if err == nil {
		return nil
	}
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	var ve *visca.Error
	var ne net.Error
	switch {
	case errors.As(err, &ve):
		switch ve.Code {
		case visca.ErrCodeNotExecutable:
			msg := "camera cannot execute this command in its current state"
			if hint != "" {
				msg += ": " + hint
			}
			return huma.Error409Conflict(msg, err)
		case visca.ErrCodeCanceled:
			return huma.Error409Conflict("command was canceled", err)
		case visca.ErrCodeBufferFull, visca.ErrCodeNoSocket:
			return huma.Error503ServiceUnavailable("camera is busy, retry shortly", err)
		default:
			return huma.Error502BadGateway("camera rejected the message", err)
		}
	case errors.Is(err, visca.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return huma.Error504GatewayTimeout("camera did not reply in time", err)
	case errors.Is(err, visca.ErrUnsupported):
		return huma.Error422UnprocessableEntity("not supported with this camera's framing", err)
	case errors.Is(err, visca.ErrSequence), errors.Is(err, visca.ErrMessageType):
		return huma.Error502BadGateway("VISCA-over-IP protocol error", err)
	case errors.As(err, &ne):
		return huma.Error502BadGateway("cannot reach camera", err)
	}
	return err
}
