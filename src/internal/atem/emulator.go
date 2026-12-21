package atem

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"slices"
	"sync"
	"time"
)

// Emulator is a virtual switcher for development and tests. It holds program
// and preview on one mix effect, accepts the commands camops sends (preview,
// program, cut, auto) and reports changes to every connected client the way
// a switcher does.
type Emulator struct {
	// Product is reported as the product name.
	Product string
	// Frames is the starting mix rate (default 25) until a client sets one;
	// FrameDuration is one frame's length (default 40ms, as 1080p25).
	Frames        int
	FrameDuration time.Duration
	// Logger receives client and command events; nil discards them.
	Logger *slog.Logger

	mu       sync.Mutex
	conn     *net.UDPConn
	inputs   []Input
	program  int
	preview  int
	inTrans  bool
	position int
	mixRate  int // set by CTMx; 0 means Frames
	clients  map[string]*emuClient
	nextSess uint16
	version  int
}

type emuClient struct {
	addr       *net.UDPAddr
	session    uint16 // the client's hello session until ready, then ours
	ready      bool
	nextID     uint16
	lastSeen   time.Time
	lastRemote uint16
	haveRemote bool
}

// NewEmulator returns an emulator with four HDMI inputs named "Camera 1-4",
// plus Black and Color Bars; input 1 is on program and 2 on preview.
func NewEmulator(product string) *Emulator {
	e := &Emulator{Product: product, program: 1, preview: 2, clients: map[string]*emuClient{}}
	e.inputs = []Input{{SourceBlack, "Black", "BLK"}}
	for i := 1; i <= 4; i++ {
		e.inputs = append(e.inputs, Input{i, "Camera " + string(rune('0'+i)), "CAM" + string(rune('0'+i))})
	}
	e.inputs = append(e.inputs, Input{SourceBars, "Color Bars", "BARS"})
	return e
}

// EmulatorState is a snapshot for the emulator's web page.
type EmulatorState struct {
	Product      string  `json:"product"`
	Inputs       []Input `json:"inputs"`
	Program      int     `json:"program"`
	Preview      int     `json:"preview"`
	InTransition bool    `json:"in_transition"`
	Position     int     `json:"position"`
	MixRate      int     `json:"mix_rate"`
	Clients      int     `json:"clients"`
	Version      int     `json:"version"`
}

// Snapshot returns the current state.
func (e *Emulator) Snapshot() EmulatorState {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, c := range e.clients {
		if c.ready {
			n++
		}
	}
	return EmulatorState{
		Product: e.Product, Inputs: slices.Clone(e.inputs), Program: e.program, Preview: e.preview,
		InTransition: e.inTrans, Position: e.position, MixRate: e.mixRateLocked(), Clients: n, Version: e.version,
	}
}

// mixRateLocked is the Auto transition length in frames.
func (e *Emulator) mixRateLocked() int {
	switch {
	case e.mixRate > 0:
		return e.mixRate
	case e.Frames > 0:
		return e.Frames
	}
	return 25
}

func (e *Emulator) log() *slog.Logger {
	if e.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return e.Logger
}

// Serve answers clients on conn until ctx ends.
func (e *Emulator) Serve(ctx context.Context, conn *net.UDPConn) error {
	e.mu.Lock()
	e.conn = conn
	e.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	go e.keepalive(ctx)
	buf := make([]byte, 2048)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			continue
		}
		p, err := DecodePacket(buf[:n])
		if err != nil {
			continue
		}
		e.handle(addr, p)
	}
}

// keepalive pings ready clients and drops silent ones.
func (e *Emulator) keepalive(ctx context.Context) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		e.mu.Lock()
		for key, c := range e.clients {
			if time.Since(c.lastSeen) > 5*time.Second {
				delete(e.clients, key)
				e.version++
				e.log().Info("client gone", "addr", key)
				continue
			}
			if c.ready {
				e.sendLocked(c, nil)
			}
		}
		e.mu.Unlock()
	}
}

func (e *Emulator) writeLocked(c *emuClient, p Packet) {
	if e.conn != nil {
		e.conn.WriteToUDP(p.Encode(), c.addr)
	}
}

// sendLocked sends commands to one client as a reliable packet (no payload
// is a keepalive). The emulator does not retransmit: it runs on loopback or
// a docker network.
func (e *Emulator) sendLocked(c *emuClient, cmds []Command) {
	c.nextID = (c.nextID + 1) & idMask
	e.writeLocked(c, Packet{Flags: FlagReliable, Session: c.session, PacketID: c.nextID, Payload: EncodeCommands(cmds...)})
}

func (e *Emulator) broadcastLocked(cmds ...Command) {
	e.version++
	for _, c := range e.clients {
		if c.ready {
			e.sendLocked(c, cmds)
		}
	}
}

func (e *Emulator) handle(addr *net.UDPAddr, p Packet) {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := addr.String()
	c := e.clients[key]

	if p.Flags&FlagHello != 0 {
		c = &emuClient{addr: addr, session: p.Session, lastSeen: time.Now()}
		e.clients[key] = c
		e.writeLocked(c, Packet{Flags: FlagHello, Session: p.Session, Payload: []byte{helloAccepted, 0, 0, 0, 0, 0, 0, 0}})
		return
	}
	if c == nil {
		return
	}
	c.lastSeen = time.Now()

	if !c.ready {
		if p.Flags&FlagAck != 0 { // the client acknowledged our hello: open the session
			e.nextSess = (e.nextSess + 1) & idMask
			c.session = 0x8000 | e.nextSess
			c.ready = true
			e.version++
			e.log().Info("client connected", "addr", key)
			dump := []Command{cmdVersion(), cmdProduct(e.Product)}
			for _, in := range e.inputs {
				dump = append(dump, cmdInput(in))
			}
			dump = append(dump, cmdVideoMode(VideoMode1080p25), cmdProgram(e.program), cmdPreview(e.preview),
				cmdTransition(e.inTrans, 0, e.position), cmdMixRate(e.mixRateLocked()))
			e.sendLocked(c, dump)
			e.sendLocked(c, []Command{cmdInitComplete()})
		}
		return
	}
	if p.Flags&FlagReliable == 0 {
		return
	}
	e.writeLocked(c, Packet{Flags: FlagAck, Session: c.session, AckID: p.PacketID})
	if c.haveRemote && !newer(p.PacketID, c.lastRemote) {
		return
	}
	c.haveRemote, c.lastRemote = true, p.PacketID
	cmds, _ := DecodeCommands(p.Payload)
	for _, cmd := range cmds {
		e.applyLocked(key, cmd)
	}
}

func (e *Emulator) hasInputLocked(n int) bool {
	return slices.ContainsFunc(e.inputs, func(in Input) bool { return in.Number == n })
}

func source(d []byte) int {
	if len(d) < 4 {
		return -1
	}
	return int(d[2])<<8 | int(d[3])
}

func (e *Emulator) applyLocked(from string, cmd Command) {
	switch cmd.Name {
	case "CPvI":
		if n := source(cmd.Data); e.hasInputLocked(n) {
			e.log().Info("preview", "input", n, "from", from)
			e.preview = n
			e.broadcastLocked(cmdPreview(n))
		}
	case "CPgI":
		if n := source(cmd.Data); e.hasInputLocked(n) {
			e.log().Info("program", "input", n, "from", from)
			e.program = n
			e.broadcastLocked(cmdProgram(n))
		}
	case "DCut":
		e.log().Info("cut", "from", from)
		e.cutLocked()
	case "DAut":
		e.log().Info("auto", "from", from)
		e.autoLocked()
	case "CTMx":
		if len(cmd.Data) >= 2 && cmd.Data[0] == 0 {
			n := min(max(int(cmd.Data[1]), MinMixRate), MaxMixRate)
			e.log().Info("mix rate", "frames", n, "from", from)
			e.mixRate = n
			e.broadcastLocked(cmdMixRate(n))
		}
	default:
		e.log().Debug("ignored command", "name", cmd.Name, "from", from)
	}
}

func (e *Emulator) cutLocked() {
	e.program, e.preview = e.preview, e.program
	e.inTrans, e.position = false, 0
	e.broadcastLocked(cmdProgram(e.program), cmdPreview(e.preview), cmdTransition(false, 0, 0))
}

func (e *Emulator) autoLocked() {
	if e.inTrans {
		return
	}
	frames, frame := e.mixRateLocked(), e.FrameDuration
	if frame <= 0 {
		frame = 40 * time.Millisecond
	}
	e.inTrans, e.position = true, 0
	e.broadcastLocked(cmdTransition(true, frames, 0))
	go func() {
		for i := 1; i <= frames; i++ {
			time.Sleep(frame)
			e.mu.Lock()
			if !e.inTrans { // a cut ended it early
				e.mu.Unlock()
				return
			}
			if i == frames {
				e.cutLocked()
			} else {
				e.position = i * 10000 / frames
				e.broadcastLocked(cmdTransition(true, frames-i, e.position))
			}
			e.mu.Unlock()
		}
	}()
}

// The methods below act like a person pressing the switcher's own buttons
// (the emulator's web page uses them).

// PressPreview selects a preview input.
func (e *Emulator) PressPreview(n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.applyLocked("panel", CmdSetPreview(n))
}

// PressProgram puts an input on program.
func (e *Emulator) PressProgram(n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.applyLocked("panel", CmdSetProgram(n))
}

// PressCut cuts.
func (e *Emulator) PressCut() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.applyLocked("panel", CmdCut())
}

// PressAuto starts an auto transition.
func (e *Emulator) PressAuto() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.applyLocked("panel", CmdAuto())
}

// PressRate sets the mix (Auto) length in frames, as the Rate control does.
func (e *Emulator) PressRate(frames int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.applyLocked("panel", CmdSetMixRate(frames))
}
