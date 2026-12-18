package atem

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"
)

func TestPacketRoundTrip(t *testing.T) {
	p := Packet{Flags: FlagReliable | FlagAck, Session: 0x8001, AckID: 7, PacketID: 42, Payload: []byte{1, 2, 3}}
	b := p.Encode()
	if len(b) != 15 || b[0] != (FlagReliable|FlagAck)<<3 || b[1] != 15 {
		t.Fatalf("header % x", b[:2])
	}
	got, err := DecodePacket(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Flags != p.Flags || got.Session != p.Session || got.AckID != p.AckID || got.PacketID != p.PacketID ||
		!bytes.Equal(got.Payload, p.Payload) {
		t.Fatalf("round trip: %+v", got)
	}
	if _, err := DecodePacket(b[:10]); err == nil {
		t.Error("short packet decoded")
	}
	// The hello packet decodes as a 20-byte hello.
	h, err := DecodePacket(helloPacket())
	if err != nil || h.Flags != FlagHello || len(h.Payload) != 8 || h.Payload[0] != helloConnect {
		t.Fatalf("hello: %+v %v", h, err)
	}
}

func TestCommands(t *testing.T) {
	payload := EncodeCommands(CmdSetPreview(3), CmdCut())
	want := []byte{0, 12, 0, 0, 'C', 'P', 'v', 'I', 0, 0, 0, 3, 0, 12, 0, 0, 'D', 'C', 'u', 't', 0, 0, 0, 0}
	if !bytes.Equal(payload, want) {
		t.Fatalf("payload % x", payload)
	}
	cmds, err := DecodeCommands(payload)
	if err != nil || len(cmds) != 2 || cmds[0].Name != "CPvI" || cmds[1].Name != "DCut" {
		t.Fatalf("decode: %+v %v", cmds, err)
	}

	var st State
	for _, c := range []Command{
		cmdProduct("ATEM Mini Pro"), cmdInput(Input{1, "Camera 1", "CAM1"}), cmdInput(Input{1, "Pulpit", "PULP"}),
		cmdProgram(1), cmdPreview(2), cmdTransition(true, 10, 5000), cmdMixRate(30), cmdVideoMode(VideoMode1080p25),
		cmdInitComplete(),
	} {
		if !st.apply(c) {
			t.Errorf("%s not applied", c.Name)
		}
	}
	if st.Product != "ATEM Mini Pro" || len(st.Inputs) != 1 || st.Inputs[0].Name != "Pulpit" ||
		st.Program != 1 || st.Preview != 2 || !st.InTransition || st.Position != 5000 || !st.initialized ||
		st.MixRate != 30 || st.FrameRate != 25 {
		t.Fatalf("state %+v", st)
	}
	if got := EncodeCommands(CmdSetMixRate(50)); !bytes.Equal(got, []byte{0, 12, 0, 0, 'C', 'T', 'M', 'x', 0, 50, 0, 0}) {
		t.Errorf("CTMx % x", got)
	}
	if st.apply(Command{Name: "Zzzz"}) {
		t.Error("unknown command applied")
	}
	// Other mix effects are ignored.
	if st.apply(Command{Name: "PrgI", Data: []byte{1, 0, 0, 4}}) || st.Program != 1 {
		t.Error("ME 1 program applied")
	}
}

func TestNewer(t *testing.T) {
	if !newer(2, 1) || newer(1, 2) || newer(5, 5) || !newer(0, idMask) {
		t.Fatal("newer")
	}
}

// startEmulator runs an emulator on loopback and returns it and its address.
func startEmulator(t *testing.T) (*Emulator, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	e := NewEmulator("ATEM Test")
	e.Frames, e.FrameDuration = 5, 10*time.Millisecond
	go e.Serve(ctx, conn)
	return e, conn.LocalAddr().String()
}

func TestClientAgainstEmulator(t *testing.T) {
	e, addr := startEmulator(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := NewClient(addr, Options{})
	runCtx, stop := context.WithCancel(ctx)
	go c.Run(runCtx)

	if err := c.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	st := c.State()
	if st.Product != "ATEM Test" || len(st.Inputs) != 6 || st.Program != 1 || st.Preview != 2 ||
		st.MixRate != 5 || st.FrameRate != 25 {
		t.Fatalf("initial state %+v", st)
	}

	wait := func(what string, cond func(State) bool) {
		t.Helper()
		wctx, wcancel := context.WithTimeout(ctx, 2*time.Second)
		defer wcancel()
		if st, err := c.Wait(wctx, cond); err != nil {
			t.Fatalf("%s: %v (state %+v)", what, err, st)
		}
	}
	if err := c.SetPreview(ctx, 3); err != nil {
		t.Fatal(err)
	}
	wait("preview 3", func(s State) bool { return s.Preview == 3 })
	if err := c.Cut(ctx); err != nil {
		t.Fatal(err)
	}
	wait("cut", func(s State) bool { return s.Program == 3 && s.Preview == 1 })
	if err := c.SetProgram(ctx, 4); err != nil {
		t.Fatal(err)
	}
	wait("program 4", func(s State) bool { return s.Program == 4 })
	if err := c.SetMixRate(ctx, 10); err != nil {
		t.Fatal(err)
	}
	wait("mix rate 10", func(s State) bool { return s.MixRate == 10 })
	if err := c.SetMixRate(ctx, 0); err == nil {
		t.Error("mix rate 0 accepted")
	}
	start := time.Now()
	if err := c.Auto(ctx); err != nil {
		t.Fatal(err)
	}
	wait("auto done", func(s State) bool { return s.Program == 1 && s.Preview == 4 && !s.InTransition })
	if d := time.Since(start); d < 90*time.Millisecond { // 10 frames of 10ms
		t.Errorf("auto took %v, want about 100ms", d)
	}

	// Someone presses the switcher's own buttons: the client follows.
	e.PressPreview(SourceBars)
	wait("panel preview", func(s State) bool { return s.Preview == SourceBars })

	stop()
	wait("disconnected", func(s State) bool { return !s.Connected })
	if err := c.Cut(ctx); err != ErrNotConnected {
		t.Fatalf("cut while disconnected: %v", err)
	}
}

func TestClientReconnects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Reserve a port, then start the emulator on it only after the client is trying.
	probe, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.LocalAddr().(*net.UDPAddr)
	probe.Close()

	c := NewClient(addr.String(), Options{IdleTimeout: 300 * time.Millisecond})
	go c.Run(ctx)
	time.Sleep(400 * time.Millisecond)
	if c.State().Connected {
		t.Fatal("connected with no switcher")
	}

	ectx, ecancel := context.WithCancel(ctx)
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	go NewEmulator("ATEM Test").Serve(ectx, conn)
	if err := c.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	ecancel() // switcher goes away
	wctx, wcancel := context.WithTimeout(ctx, 3*time.Second)
	defer wcancel()
	if _, err := c.Wait(wctx, func(s State) bool { return !s.Connected }); err != nil {
		t.Fatal("still connected after the switcher stopped")
	}
}
