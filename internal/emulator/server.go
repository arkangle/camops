package emulator

import (
	"context"
	"fmt"
	"net"
	"time"

	"camera-control/internal/visca"
)

// Server answers VISCA requests for a Camera.
type Server struct {
	Camera  *Camera
	Address byte          // VISCA address this camera answers to (1-7)
	Log     *EventLog     // may be nil
	Latency time.Duration // delay between ACK and completion for commands
}

// ServeUDP serves VISCA requests on conn in the given framing until ctx is
// done. It closes conn on return.
func (s *Server) ServeUDP(ctx context.Context, conn *net.UDPConn, framing visca.Framing) error {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()
	buf := make([]byte, 2048)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		pkt := append([]byte(nil), buf[:n]...)
		s.handlePacket(conn, addr, framing, pkt)
	}
}

func hexs(b []byte) string { return fmt.Sprintf("% X", b) }

func (s *Server) replyHeader() byte { return (s.Address + 8) << 4 }

func (s *Server) record(e Event) {
	if s.Log != nil {
		s.Log.Add(e)
	}
}

func (s *Server) handlePacket(conn *net.UDPConn, addr *net.UDPAddr, framing visca.Framing, pkt []byte) {
	base := Event{Time: time.Now(), Remote: addr.String(), Framing: framing.String(), Request: hexs(pkt)}

	if framing == visca.FramingRaw {
		msgs := splitMessages(pkt)
		if len(msgs) == 0 {
			e := base
			e.Decoded, e.Error = "malformed", "no 0xFF terminator"
			s.record(e)
			return
		}
		for _, m := range msgs {
			e := base
			e.Request = hexs(m)
			s.handleMessage(&e, m, func(b []byte) { conn.WriteToUDP(b, addr) })
			s.record(e)
		}
		return
	}

	// VISCA over IP.
	e := base
	pt, seq, payload, err := visca.DecodeIP(pkt)
	if err != nil {
		e.Decoded, e.Error = "malformed IP packet", err.Error()
		s.record(e)
		return
	}
	e.Seq, e.Payload, e.Request = &seq, pt.String(), hexs(payload)
	send := func(rpt visca.PayloadType) func([]byte) {
		return func(b []byte) { conn.WriteToUDP(visca.EncodeIP(rpt, seq, b), addr) }
	}
	ctrl := func(b []byte, desc string) {
		send(visca.PayloadControlReply)(b)
		e.Replies = append(e.Replies, Reply{Hex: hexs(b), Desc: desc})
	}

	switch pt {
	case visca.PayloadControlCommand:
		if len(payload) == 1 && payload[0] == 0x01 {
			e.Decoded = "reset sequence number"
			ctrl([]byte{0x01}, "ok")
		} else {
			e.Decoded, e.Error = "unknown control command", "message type abnormality"
			ctrl([]byte{0x0F, 0x02}, "message type abnormality")
		}
	case visca.PayloadCommand, visca.PayloadInquiry:
		s.handleMessage(&e, payload, send(visca.PayloadReply))
		if !e.Ignored && e.Error == "" {
			if r, err := visca.ParseRequest(payload); err == nil && r.Inquiry != (pt == visca.PayloadInquiry) {
				e.Error = "payload type does not match message (" + pt.String() + ")"
			}
		}
	default:
		e.Decoded, e.Error = "unsupported payload type "+pt.String(), "message type abnormality"
		ctrl([]byte{0x0F, 0x02}, "message type abnormality")
	}
	s.record(e)
}

// handleMessage processes one VISCA message, sending replies via send and
// filling in e.
func (s *Server) handleMessage(e *Event, msg []byte, send func([]byte)) {
	y := s.replyHeader()
	reply := func(b []byte) {
		send(b)
		e.Replies = append(e.Replies, Reply{Hex: hexs(b), Desc: visca.DescribeReply(b)})
	}
	errorReply := func(socket byte, code visca.ErrorCode) {
		reply([]byte{y, 0x60 | socket, byte(code), 0xFF})
		e.Error = code.String()
	}

	req, err := visca.ParseRequest(msg)
	if req.Addr != 0 && !req.Broadcast && req.Addr != s.Address {
		e.Decoded = fmt.Sprintf("addressed to camera %d", req.Addr)
		if err == nil {
			e.Decoded += ": " + req.String()
		}
		e.Ignored = true
		return
	}
	if err != nil {
		e.Decoded = "undecodable"
		if len(msg) == 0 || msg[len(msg)-1] != 0xFF {
			errorReply(0, visca.ErrCodeMessageLength)
		} else {
			errorReply(0, visca.ErrCodeSyntax)
		}
		return
	}
	e.Decoded = req.String()

	switch {
	case req.Broadcast && req.Op == visca.OpIFClear:
		s.Camera.Apply(req)
		reply([]byte{0x88, 0x01, 0x00, 0x01, 0xFF})
	case req.Broadcast && req.Op == visca.OpAddressSet:
		reply([]byte{0x88, 0x30, s.Address + 1, 0xFF})
	case req.Op == visca.OpCancel:
		errorReply(byte(req.Socket), visca.ErrCodeNoSocket)
	case req.Inquiry:
		data, code := s.Camera.Apply(req)
		if code != 0 {
			errorReply(0, code)
			return
		}
		reply(append(append([]byte{y, 0x50}, data...), 0xFF))
	default:
		_, code := s.Camera.Apply(req)
		if code == visca.ErrCodeSyntax {
			errorReply(0, code)
			return
		}
		if code != 0 {
			errorReply(1, code)
			return
		}
		reply([]byte{y, 0x41, 0xFF})
		done := []byte{y, 0x51, 0xFF}
		if s.Latency > 0 {
			e.Replies = append(e.Replies, Reply{Hex: hexs(done), Desc: fmt.Sprintf("completion (after %s)", s.Latency)})
			time.AfterFunc(s.Latency, func() { send(done) })
			return
		}
		reply(done)
	}
}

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
