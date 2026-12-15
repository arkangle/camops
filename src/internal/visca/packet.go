package visca

import (
	"encoding/binary"
	"fmt"
)

// IPHeaderLen is the size of the VISCA-over-IP header.
const IPHeaderLen = 8

// EncodeIP wraps payload in a VISCA-over-IP header:
// payload type (2 bytes), payload length (2 bytes), sequence number (4 bytes),
// all big-endian.
func EncodeIP(pt PayloadType, seq uint32, payload []byte) []byte {
	out := make([]byte, IPHeaderLen+len(payload))
	binary.BigEndian.PutUint16(out[0:2], uint16(pt))
	binary.BigEndian.PutUint16(out[2:4], uint16(len(payload)))
	binary.BigEndian.PutUint32(out[4:8], seq)
	copy(out[IPHeaderLen:], payload)
	return out
}

// DecodeIP splits a VISCA-over-IP packet into its header fields and payload.
func DecodeIP(b []byte) (pt PayloadType, seq uint32, payload []byte, err error) {
	if len(b) < IPHeaderLen {
		return 0, 0, nil, fmt.Errorf("visca: packet too short for IP header (%d bytes)", len(b))
	}
	pt = PayloadType(binary.BigEndian.Uint16(b[0:2]))
	n := int(binary.BigEndian.Uint16(b[2:4]))
	seq = binary.BigEndian.Uint32(b[4:8])
	if IPHeaderLen+n > len(b) {
		return 0, 0, nil, fmt.Errorf("visca: header length %d exceeds packet payload %d", n, len(b)-IPHeaderLen)
	}
	return pt, seq, b[IPHeaderLen : IPHeaderLen+n], nil
}

// splitMessages splits a buffer holding one or more 0xFF-terminated VISCA
// messages. A trailing unterminated fragment is dropped.
func splitMessages(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, x := range b {
		if x == 0xFF {
			out = append(out, b[start:i+1])
			start = i + 1
		}
	}
	return out
}

type replyKind int

const (
	replyOther replyKind = iota
	replyAck
	replyCompletion
	replyError
)

// classify identifies a single VISCA reply message.
//
//	ACK:        y0 4z FF
//	Completion: y0 5z [data...] FF
//	Error:      y0 6z ee FF
//
// Broadcast replies (88 ...) are treated as completions.
func classify(msg []byte) (replyKind, *Error) {
	if len(msg) < 3 || msg[len(msg)-1] != 0xFF {
		return replyOther, nil
	}
	if msg[0] == 0x88 {
		return replyCompletion, nil
	}
	if msg[0] < 0x90 || msg[0]&0x0F != 0 {
		return replyOther, nil
	}
	socket := msg[1] & 0x0F
	switch msg[1] & 0xF0 {
	case 0x40:
		return replyAck, nil
	case 0x50:
		return replyCompletion, nil
	case 0x60:
		code := ErrorCode(0)
		if len(msg) >= 4 {
			code = ErrorCode(msg[2])
		}
		return replyError, &Error{Code: code, Socket: socket}
	}
	return replyOther, nil
}
