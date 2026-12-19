package atem

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sync"
	"time"
)

// State is what the client knows of the switcher.
type State struct {
	// Connected is true once a session is open and the switcher has sent its
	// initial state; the other fields are only meaningful while it is.
	Connected    bool
	Product      string
	Inputs       []Input // in the order the switcher listed them
	Program      int
	Preview      int
	InTransition bool
	Position     int     // transition position 0-10000 while InTransition
	MixRate      int     // mix transition (Auto) length in frames
	FrameRate    float64 // frames per second of the video mode; 0 if unknown

	initialized bool
}

func (s State) clone() State {
	s.Inputs = slices.Clone(s.Inputs)
	return s
}

// Input returns the input numbered n.
func (s State) Input(n int) (Input, bool) {
	for _, in := range s.Inputs {
		if in.Number == n {
			return in, true
		}
	}
	return Input{}, false
}

// Errors returned by Send and the switching helpers.
var (
	ErrNotConnected = errors.New("atem: not connected to the switcher")
	ErrTimeout      = errors.New("atem: the switcher did not acknowledge in time")
	ErrFull         = errors.New("atem: the switcher has no free client connections")
)

// Options tune a Client.
type Options struct {
	// Timeout bounds a command's wait for the switcher's acknowledgement
	// (default 2s).
	Timeout time.Duration
	// IdleTimeout ends a session when nothing arrives for this long; the
	// switcher sends keepalives several times a second (default 3s).
	IdleTimeout time.Duration
	// Logger receives connection events; nil discards them.
	Logger *slog.Logger
	// Trace, if set, is called with every datagram sent ("send") and
	// received ("recv").
	Trace func(dir string, b []byte)
}

// Client keeps a session with one switcher: it connects, follows the
// switcher's state, reconnects after a loss, and sends commands.
type Client struct {
	addr string
	opt  Options

	mu      sync.Mutex
	state   State
	changed chan struct{} // closed and replaced whenever state changes
	sess    *session
}

// NewClient returns a client for the switcher at addr ("host:port"). Call Run
// to connect.
func NewClient(addr string, opt Options) *Client {
	if opt.Timeout <= 0 {
		opt.Timeout = 2 * time.Second
	}
	if opt.IdleTimeout <= 0 {
		opt.IdleTimeout = 3 * time.Second
	}
	if opt.Logger == nil {
		opt.Logger = slog.New(slog.DiscardHandler)
	}
	return &Client{addr: addr, opt: opt, changed: make(chan struct{})}
}

// Addr is the switcher address the client connects to.
func (c *Client) Addr() string { return c.addr }

// State returns a snapshot of the switcher state.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.clone()
}

// Changed returns a channel that is closed at the next state change.
func (c *Client) Changed() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changed
}

// Wait blocks until cond holds for the state, or ctx ends.
func (c *Client) Wait(ctx context.Context, cond func(State) bool) (State, error) {
	for {
		c.mu.Lock()
		st, ch := c.state.clone(), c.changed
		c.mu.Unlock()
		if cond(st) {
			return st, nil
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return st, ctx.Err()
		}
	}
}

// Ready waits until the client is connected and has the initial state.
func (c *Client) Ready(ctx context.Context) error {
	_, err := c.Wait(ctx, func(s State) bool { return s.Connected })
	return err
}

func (c *Client) notifyLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

// Run connects and keeps reconnecting (with backoff) until ctx ends.
func (c *Client) Run(ctx context.Context) {
	backoff := 250 * time.Millisecond
	for ctx.Err() == nil {
		start := time.Now()
		err := c.runSession(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = 250 * time.Millisecond // it was up for a while: retry quickly
		}
		c.opt.Logger.Info("atem disconnected", "addr", c.addr, "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

// session is one connection to the switcher.
type session struct {
	conn  *net.UDPConn
	trace func(string, []byte)
	done  chan struct{} // closed when the session ends

	mu      sync.Mutex
	id      uint16 // session id, as the switcher last used it
	nextID  uint16 // our next reliable packet id
	pending map[uint16]chan struct{}
}

func (s *session) write(b []byte) error {
	if s.trace != nil {
		s.trace("send", b)
	}
	_, err := s.conn.Write(b)
	return err
}

func (s *session) ack(id uint16) error {
	s.mu.Lock()
	p := Packet{Flags: FlagAck, Session: s.id, AckID: id}
	s.mu.Unlock()
	return s.write(p.Encode())
}

// acked releases every pending packet up to and including id.
func (s *session) acked(id uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for pid, ch := range s.pending {
		if pid == id || newer(id, pid) {
			close(ch)
			delete(s.pending, pid)
		}
	}
}

func (c *Client) runSession(ctx context.Context) error {
	raddr, err := net.ResolveUDPAddr("udp", c.addr)
	if err != nil {
		return err
	}
	conn, err := net.DialUDP("udp", nil, raddr)
	if err != nil {
		return err
	}
	s := &session{conn: conn, trace: c.opt.Trace, done: make(chan struct{}), nextID: 1, pending: map[uint16]chan struct{}{}}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer func() {
		stop()
		conn.Close()
		close(s.done)
		c.mu.Lock()
		if c.sess == s {
			c.sess = nil
		}
		c.state = State{}
		c.notifyLocked()
		c.mu.Unlock()
	}()

	if err := s.write(helloPacket()); err != nil {
		return err
	}
	var lastRemote uint16
	haveRemote := false
	buf := make([]byte, 2048)
	for {
		conn.SetReadDeadline(time.Now().Add(c.opt.IdleTimeout))
		n, err := conn.Read(buf)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return errors.New("no reply from the switcher")
			}
			return err
		}
		if s.trace != nil {
			s.trace("recv", buf[:n])
		}
		p, err := DecodePacket(buf[:n])
		if err != nil {
			c.opt.Logger.Debug("atem bad packet", "err", err)
			continue
		}
		s.mu.Lock()
		s.id = p.Session
		s.mu.Unlock()

		if p.Flags&FlagHello != 0 {
			if len(p.Payload) > 0 && p.Payload[0] == helloFull {
				return ErrFull
			}
			if err := s.ack(0); err != nil {
				return err
			}
			continue
		}
		if p.Flags&FlagAck != 0 {
			s.acked(p.AckID)
		}
		if p.Flags&FlagReliable == 0 {
			continue
		}
		if err := s.ack(p.PacketID); err != nil {
			return err
		}
		if haveRemote && !newer(p.PacketID, lastRemote) {
			continue // a retransmission we already applied
		}
		haveRemote, lastRemote = true, p.PacketID
		if len(p.Payload) == 0 {
			continue // keepalive
		}
		cmds, err := DecodeCommands(p.Payload)
		if err != nil {
			c.opt.Logger.Debug("atem bad payload", "err", err)
		}
		c.mu.Lock()
		changed := false
		for _, cmd := range cmds {
			if c.state.apply(cmd) {
				changed = true
			}
		}
		if c.state.initialized && !c.state.Connected {
			c.state.Connected = true
			c.sess = s
			c.opt.Logger.Info("atem connected", "addr", c.addr, "product", c.state.Product)
		}
		if changed {
			c.notifyLocked()
		}
		c.mu.Unlock()
	}
}

// Send delivers commands reliably, retransmitting until the switcher
// acknowledges them or Options.Timeout passes.
func (c *Client) Send(ctx context.Context, cmds ...Command) error {
	c.mu.Lock()
	s := c.sess
	c.mu.Unlock()
	if s == nil {
		return ErrNotConnected
	}
	payload := EncodeCommands(cmds...)
	if headerLen+len(payload) > maxPacketLen {
		return fmt.Errorf("atem: %d bytes of commands is too many for one packet", len(payload))
	}

	s.mu.Lock()
	id := s.nextID
	s.nextID = (s.nextID + 1) & idMask
	if s.nextID == 0 {
		s.nextID = 1
	}
	ch := make(chan struct{})
	s.pending[id] = ch
	p := Packet{Flags: FlagReliable, Session: s.id, PacketID: id, Payload: payload}
	s.mu.Unlock()

	if err := s.write(p.Encode()); err != nil {
		return err
	}
	deadline := time.NewTimer(c.opt.Timeout)
	defer deadline.Stop()
	resend := time.NewTicker(250 * time.Millisecond)
	defer resend.Stop()
	for {
		select {
		case <-ch:
			return nil
		case <-s.done:
			return ErrNotConnected
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return ErrTimeout
		case <-resend.C:
			s.mu.Lock()
			p.Session = s.id
			s.mu.Unlock()
			p.Flags = FlagReliable | FlagResend
			if err := s.write(p.Encode()); err != nil {
				return err
			}
		}
	}
}

// SetPreview selects the preview input.
func (c *Client) SetPreview(ctx context.Context, input int) error {
	return c.Send(ctx, CmdSetPreview(input))
}

// SetMixRate sets the mix transition (Auto) length in frames.
func (c *Client) SetMixRate(ctx context.Context, frames int) error {
	if frames < MinMixRate || frames > MaxMixRate {
		return fmt.Errorf("atem: mix rate %d out of range %d-%d", frames, MinMixRate, MaxMixRate)
	}
	return c.Send(ctx, CmdSetMixRate(frames))
}

// SetProgram puts an input on program directly.
func (c *Client) SetProgram(ctx context.Context, input int) error {
	return c.Send(ctx, CmdSetProgram(input))
}

// Cut swaps program and preview at once.
func (c *Client) Cut(ctx context.Context) error { return c.Send(ctx, CmdCut()) }

// Auto runs the transition from preview to program.
func (c *Client) Auto(ctx context.Context) error { return c.Send(ctx, CmdAuto()) }

// Switcher holds the client for the one configured switcher and replaces it
// when the configuration changes.
type Switcher struct {
	ctx context.Context
	opt Options

	mu     sync.Mutex
	addr   string
	client *Client
	cancel context.CancelFunc
	done   chan struct{}
}

// NewSwitcher returns an unconfigured switcher; clients it starts stop when
// ctx ends.
func NewSwitcher(ctx context.Context, opt Options) *Switcher {
	return &Switcher{ctx: ctx, opt: opt}
}

// Configure connects to host:port, replacing any previous connection. An
// empty host disconnects.
func (w *Switcher) Configure(host string, port int) {
	addr := ""
	if host != "" {
		if port == 0 {
			port = DefaultPort
		}
		addr = net.JoinHostPort(host, fmt.Sprint(port))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if addr == w.addr && (addr == "" || w.client != nil) {
		return
	}
	if w.cancel != nil {
		w.cancel()
		<-w.done
		w.client, w.cancel, w.done = nil, nil, nil
	}
	w.addr = addr
	if addr == "" {
		return
	}
	ctx, cancel := context.WithCancel(w.ctx)
	c := NewClient(addr, w.opt)
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()
	w.client, w.cancel, w.done = c, cancel, done
}

// Client returns the current client, or nil when no switcher is configured.
func (w *Switcher) Client() *Client {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client
}

// Switchers holds one Switcher (and its session) per saved switcher, by id.
type Switchers struct {
	ctx context.Context
	opt Options

	mu sync.Mutex
	m  map[int64]*Switcher
}

// NewSwitchers returns an empty pool; sessions it starts stop when ctx ends.
func NewSwitchers(ctx context.Context, opt Options) *Switchers {
	return &Switchers{ctx: ctx, opt: opt, m: map[int64]*Switcher{}}
}

// Configure connects switcher id to host:port, replacing its previous
// connection if the address changed.
func (p *Switchers) Configure(id int64, host string, port int) {
	p.mu.Lock()
	w, ok := p.m[id]
	if !ok {
		w = NewSwitcher(p.ctx, p.opt)
		p.m[id] = w
	}
	p.mu.Unlock()
	w.Configure(host, port)
}

// Remove disconnects switcher id and forgets it.
func (p *Switchers) Remove(id int64) {
	p.mu.Lock()
	w, ok := p.m[id]
	delete(p.m, id)
	p.mu.Unlock()
	if ok {
		w.Configure("", 0)
	}
}

// Client returns switcher id's client, or nil when it isn't configured.
func (p *Switchers) Client(id int64) *Client {
	p.mu.Lock()
	w := p.m[id]
	p.mu.Unlock()
	if w == nil {
		return nil
	}
	return w.Client()
}
