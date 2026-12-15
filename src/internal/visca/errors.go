package visca

import (
	"errors"
	"fmt"
)

// Error is a VISCA error reply from the camera.
type Error struct {
	Code   ErrorCode
	Socket byte
}

func (e *Error) Error() string {
	return fmt.Sprintf("visca: %s (socket %d)", e.Code, e.Socket)
}

var (
	// ErrTimeout is returned when no completion arrives within the timeout
	// (after all retries).
	ErrTimeout = errors.New("visca: timed out waiting for reply")
	// ErrSequence is reported by a VISCA-over-IP camera when the sequence
	// number is out of order (control reply 0F 01).
	ErrSequence = errors.New("visca: sequence number abnormality")
	// ErrMessageType is reported by a VISCA-over-IP camera for an invalid
	// payload type (control reply 0F 02).
	ErrMessageType = errors.New("visca: message type abnormality")
	// ErrUnsupported is returned for operations that do not apply to the
	// client's framing.
	ErrUnsupported = errors.New("visca: operation not supported with this framing")
)

// rangeError reports an out-of-range argument to a command builder.
func rangeError(name string, v, lo, hi int) error {
	return fmt.Errorf("visca: %s %d out of range [%d, %d]", name, v, lo, hi)
}
