package visca

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// Options configures a Client.
type Options struct {
	Framing Framing
	Address uint8         // VISCA camera address 1-7 (default 1)
	Timeout time.Duration // per-attempt reply timeout (default 2s)
	Retries int           // resends after a timeout (default 0)
	Debug   io.Writer     // if set, hex dumps of every packet are written here

	// Trace, if set, is called with every packet sent (outbound) and
	// received, exactly as on the wire.
	Trace func(outbound bool, pkt []byte)
}

// Client talks VISCA to a single camera over UDP. It is safe for concurrent
// use; requests are serialised.
type Client struct {
	conn *net.UDPConn
	opt  Options

	mu  sync.Mutex
	seq uint32
	buf []byte
}

// Dial opens a UDP "connection" to host:port. If hostport has no port the
// framing's default port is used.
func Dial(hostport string, opt Options) (*Client, error) {
	if _, _, err := net.SplitHostPort(hostport); err != nil {
		hostport = net.JoinHostPort(hostport, fmt.Sprint(opt.Framing.DefaultPort()))
	}
	raddr, err := net.ResolveUDPAddr("udp", hostport)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, raddr)
	if err != nil {
		return nil, err
	}
	return newClient(conn, opt), nil
}

func newClient(conn *net.UDPConn, opt Options) *Client {
	if opt.Address == 0 {
		opt.Address = 1
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 2 * time.Second
	}
	if opt.Retries < 0 {
		opt.Retries = 0
	}
	return &Client{conn: conn, opt: opt, buf: make([]byte, 1500)}
}

// Close closes the underlying socket.
func (c *Client) Close() error { return c.conn.Close() }

// Options returns the client's effective options.
func (c *Client) Options() Options { return c.opt }

// Do sends a command and waits for its completion.
func (c *Client) Do(ctx context.Context, cmd Command) error {
	_, err := c.exchange(ctx, cmd)
	return err
}

// Inquire sends a command (normally an inquiry) and returns the data bytes of
// the completion reply (between "y0 50" and the 0xFF terminator).
func (c *Client) Inquire(ctx context.Context, cmd Command) ([]byte, error) {
	return c.exchange(ctx, cmd)
}

// ResetSequence resets the camera's VISCA-over-IP sequence counter and the
// client's own counter to zero. It is only valid with FramingIP.
func (c *Client) ResetSequence(ctx context.Context) error {
	if c.opt.Framing != FramingIP {
		return ErrUnsupported
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.resetLocked(ctx)
}

func (c *Client) resetLocked(ctx context.Context) error {
	pkt := EncodeIP(PayloadControlCommand, 0, []byte{0x01})
	_, err := c.roundTrip(ctx, pkt, 0, func(pt PayloadType, _ uint32, payload []byte) (bool, []byte, error) {
		if pt != PayloadControlReply {
			return false, nil, nil
		}
		if err := controlError(payload); err != nil {
			return true, nil, err
		}
		return true, nil, nil
	})
	if err == nil {
		c.seq = 0
	}
	return err
}

func (c *Client) exchange(ctx context.Context, cmd Command) ([]byte, error) {
	msg, err := cmd.Bytes(c.opt.Address)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.opt.Framing == FramingRaw {
		return c.roundTrip(ctx, msg, 0, viscaHandler)
	}

	pt := PayloadCommand
	if cmd.IsInquiry() {
		pt = PayloadInquiry
	}
	resetTried := false
	for {
		seq := c.seq
		c.seq++
		data, err := c.roundTrip(ctx, EncodeIP(pt, seq, msg), seq, viscaHandler)
		if errors.Is(err, ErrSequence) && !resetTried {
			resetTried = true
			if rerr := c.resetLocked(ctx); rerr != nil {
				return nil, fmt.Errorf("%w (sequence reset failed: %v)", err, rerr)
			}
			continue
		}
		return data, err
	}
}

// replyHandler inspects one received payload. done=true ends the exchange
// with data/err.
type replyHandler func(pt PayloadType, seq uint32, payload []byte) (done bool, data []byte, err error)

func viscaHandler(pt PayloadType, _ uint32, payload []byte) (bool, []byte, error) {
	if pt == PayloadControlReply {
		if err := controlError(payload); err != nil {
			return true, nil, err
		}
		return false, nil, nil
	}
	for _, m := range splitMessages(payload) {
		kind, verr := classify(m)
		switch kind {
		case replyCompletion:
			if m[0] == 0x88 {
				return true, nil, nil
			}
			return true, append([]byte(nil), m[2:len(m)-1]...), nil
		case replyError:
			return true, nil, verr
		}
	}
	return false, nil, nil
}

func controlError(payload []byte) error {
	if len(payload) >= 2 && payload[0] == 0x0F {
		switch payload[1] {
		case 0x01:
			return ErrSequence
		case 0x02:
			return ErrMessageType
		}
		return fmt.Errorf("visca: control error % X", payload)
	}
	return nil
}

// roundTrip writes pkt and reads replies until handle reports done, retrying
// on timeout. In IP framing, VISCA replies whose sequence number differs from
// seq are ignored; control replies are always passed to handle.
func (c *Client) roundTrip(ctx context.Context, pkt []byte, seq uint32, handle replyHandler) ([]byte, error) {
	for attempt := 0; attempt <= c.opt.Retries; attempt++ {
		if err := ctxErr(ctx); err != nil {
			return nil, err
		}
		c.dump(">", pkt)
		if _, err := c.conn.Write(pkt); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(c.opt.Timeout)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		if err := c.conn.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		for {
			n, err := c.conn.Read(c.buf)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					break
				}
				return nil, err
			}
			b := c.buf[:n]
			c.dump("<", b)

			pt, rseq, payload := PayloadReply, uint32(0), b
			if c.opt.Framing == FramingIP {
				pt, rseq, payload, err = DecodeIP(b)
				if err != nil {
					continue
				}
				if pt != PayloadControlReply && rseq != seq {
					continue // stale reply to an earlier request
				}
			}
			done, data, herr := handle(pt, rseq, payload)
			if herr != nil {
				return nil, herr
			}
			if done {
				return data, nil
			}
		}
	}
	if err := ctxErr(ctx); err != nil {
		return nil, err
	}
	return nil, ErrTimeout
}

// ctxErr is ctx.Err(), but also reports DeadlineExceeded once the deadline
// has passed even if the context's own timer has not fired yet.
func ctxErr(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d, ok := ctx.Deadline(); ok && !time.Now().Before(d) {
		return context.DeadlineExceeded
	}
	return nil
}

func (c *Client) dump(dir string, b []byte) {
	if c.opt.Trace != nil {
		c.opt.Trace(dir == ">", b)
	}
	if c.opt.Debug == nil {
		return
	}
	fmt.Fprintf(c.opt.Debug, "%s % X  %s\n", dir, b, Describe(c.opt.Framing, dir == ">", b))
}

// Describe returns a human-readable description of a packet as seen on the
// wire in the given framing. outbound selects request vs reply decoding.
func Describe(f Framing, outbound bool, pkt []byte) string {
	prefix, payload := "", pkt
	if f == FramingIP {
		pt, seq, p, err := DecodeIP(pkt)
		if err != nil {
			return err.Error()
		}
		prefix, payload = fmt.Sprintf("[%s seq=%d] ", pt, seq), p
		switch pt {
		case PayloadControlCommand:
			if len(p) == 1 && p[0] == 0x01 {
				return prefix + "reset sequence number"
			}
			return prefix + fmt.Sprintf("control % X", p)
		case PayloadControlReply:
			if err := controlError(p); err != nil {
				return prefix + err.Error()
			}
			return prefix + "ok"
		}
	}
	if !outbound {
		return prefix + DescribeReply(payload)
	}
	parts := []string{}
	for _, m := range splitMessages(payload) {
		r, err := ParseRequest(m)
		if err != nil {
			parts = append(parts, err.Error())
			continue
		}
		parts = append(parts, r.String())
	}
	return prefix + strings.Join(parts, "; ")
}

// ---- Typed inquiries ----

func (c *Client) PowerStatus(ctx context.Context) (Power, error) {
	d, err := c.Inquire(ctx, PowerInq())
	if err != nil {
		return 0, err
	}
	return ParsePower(d)
}

func (c *Client) ZoomPosition(ctx context.Context) (uint16, error) {
	d, err := c.Inquire(ctx, ZoomPosInq())
	if err != nil {
		return 0, err
	}
	return ParsePosition(d)
}

func (c *Client) FocusPosition(ctx context.Context) (uint16, error) {
	d, err := c.Inquire(ctx, FocusPosInq())
	if err != nil {
		return 0, err
	}
	return ParsePosition(d)
}

func (c *Client) FocusMode(ctx context.Context) (FocusMode, error) {
	d, err := c.Inquire(ctx, FocusModeInq())
	if err != nil {
		return 0, err
	}
	return ParseFocusMode(d)
}

func (c *Client) WBMode(ctx context.Context) (WBMode, error) {
	d, err := c.Inquire(ctx, WBModeInq())
	if err != nil {
		return 0, err
	}
	return ParseWBMode(d)
}

func (c *Client) AEMode(ctx context.Context) (AEMode, error) {
	d, err := c.Inquire(ctx, AEModeInq())
	if err != nil {
		return 0, err
	}
	return ParseAEMode(d)
}

func (c *Client) SettingValue(ctx context.Context, s Setting) (byte, error) {
	d, err := c.Inquire(ctx, SettingInq(s))
	if err != nil {
		return 0, err
	}
	return ParseSetting(d)
}

func (c *Client) onOff(ctx context.Context, cmd Command) (OnOff, error) {
	d, err := c.Inquire(ctx, cmd)
	if err != nil {
		return 0, err
	}
	return ParseOnOff(d)
}

func (c *Client) Backlight(ctx context.Context) (OnOff, error) { return c.onOff(ctx, BacklightInq()) }
func (c *Client) Mirror(ctx context.Context) (OnOff, error)    { return c.onOff(ctx, MirrorInq()) }
func (c *Client) Flip(ctx context.Context) (OnOff, error)      { return c.onOff(ctx, FlipInq()) }

func (c *Client) PanTiltPosition(ctx context.Context) (pan, tilt int16, err error) {
	d, err := c.Inquire(ctx, PanTiltPosInq())
	if err != nil {
		return 0, 0, err
	}
	return ParsePanTiltPos(d)
}
