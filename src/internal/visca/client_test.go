package visca

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeCamera is a UDP server that answers each request via respond, which
// receives the VISCA message (header stripped in IP mode) and returns the
// VISCA replies to send, each as its own datagram.
type fakeCamera struct {
	t       *testing.T
	conn    *net.UDPConn
	framing Framing
	respond func(n int, pt PayloadType, msg []byte) [][]byte
	// ipRespond, if set, returns complete IP packets (FramingIP only).
	ipRespond func(n int, pt PayloadType, seq uint32, msg []byte) [][]byte

	mu       sync.Mutex
	received [][]byte
}

func newFakeCamera(t *testing.T, framing Framing, respond func(n int, pt PayloadType, msg []byte) [][]byte) *fakeCamera {
	t.Helper()
	return startFake(t, &fakeCamera{framing: framing, respond: respond})
}

func startFake(t *testing.T, f *fakeCamera) *fakeCamera {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f.t, f.conn = t, conn
	t.Cleanup(func() { conn.Close() })
	go f.serve()
	return f
}

func (f *fakeCamera) serve() {
	buf := make([]byte, 1500)
	for n := 0; ; n++ {
		k, addr, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		pkt := append([]byte(nil), buf[:k]...)
		f.mu.Lock()
		f.received = append(f.received, pkt)
		f.mu.Unlock()

		pt, seq, msg := PayloadCommand, uint32(0), pkt
		if f.framing == FramingIP {
			pt, seq, msg, err = DecodeIP(pkt)
			if err != nil {
				continue
			}
		}
		if f.ipRespond != nil {
			for _, out := range f.ipRespond(n, pt, seq, msg) {
				f.conn.WriteToUDP(out, addr)
			}
			continue
		}
		for _, r := range f.respond(n, pt, msg) {
			out := r
			if f.framing == FramingIP {
				rpt := PayloadReply
				if pt == PayloadControlCommand {
					rpt = PayloadControlReply
				}
				out = EncodeIP(rpt, seq, r)
			}
			f.conn.WriteToUDP(out, addr)
		}
	}
}

func (f *fakeCamera) packets() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.received...)
}

func (f *fakeCamera) client(t *testing.T, opt Options) *Client {
	opt.Framing = f.framing
	if opt.Timeout == 0 {
		opt.Timeout = 200 * time.Millisecond
	}
	c, err := Dial(f.conn.LocalAddr().String(), opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

var (
	ack  = []byte{0x90, 0x41, 0xFF}
	done = []byte{0x90, 0x51, 0xFF}
)

func bothFramings(t *testing.T, fn func(t *testing.T, fr Framing)) {
	for _, fr := range []Framing{FramingIP, FramingRaw} {
		t.Run(fr.String(), func(t *testing.T) { fn(t, fr) })
	}
}

func TestDoAckCompletion(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr Framing) {
		cam := newFakeCamera(t, fr, func(_ int, _ PayloadType, _ []byte) [][]byte { return [][]byte{ack, done} })
		c := cam.client(t, Options{})
		if err := c.Do(context.Background(), PowerCmd(PowerOn)); err != nil {
			t.Fatal(err)
		}
		// Second command increments the IP sequence number.
		if err := c.Do(context.Background(), ZoomStop()); err != nil {
			t.Fatal(err)
		}
		if fr == FramingIP {
			_, seq, _, _ := DecodeIP(cam.packets()[1])
			if seq != 1 {
				t.Errorf("second seq = %d, want 1", seq)
			}
		}
	})
}

func TestDoCompletionOnly(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr Framing) {
		cam := newFakeCamera(t, fr, func(_ int, _ PayloadType, _ []byte) [][]byte { return [][]byte{done} })
		if err := cam.client(t, Options{}).Do(context.Background(), FocusStop()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRawCombinedDatagram(t *testing.T) {
	cam := newFakeCamera(t, FramingRaw, func(_ int, _ PayloadType, _ []byte) [][]byte {
		return [][]byte{append(append([]byte{}, ack...), done...)}
	})
	if err := cam.client(t, Options{}).Do(context.Background(), FocusStop()); err != nil {
		t.Fatal(err)
	}
}

func TestDoError(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr Framing) {
		cam := newFakeCamera(t, fr, func(_ int, _ PayloadType, _ []byte) [][]byte {
			return [][]byte{{0x90, 0x61, 0x41, 0xFF}}
		})
		err := cam.client(t, Options{}).Do(context.Background(), PresetRecall(1))
		var verr *Error
		if !errors.As(err, &verr) || verr.Code != ErrCodeNotExecutable {
			t.Fatalf("got %v", err)
		}
	})
}

func TestInquiry(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr Framing) {
		cam := newFakeCamera(t, fr, func(_ int, pt PayloadType, msg []byte) [][]byte {
			if fr == FramingIP && pt != PayloadInquiry {
				t.Errorf("payload type %v, want inquiry", pt)
			}
			if msg[2] == 0x06 {
				return [][]byte{{0x90, 0x50, 0x0F, 0x0F, 0x0F, 0x0E, 0x00, 0x00, 0x01, 0x00, 0xFF}}
			}
			return [][]byte{{0x90, 0x50, 0x02, 0xFF}}
		})
		c := cam.client(t, Options{})
		p, err := c.PowerStatus(context.Background())
		if err != nil || p != PowerOn {
			t.Fatalf("power %v %v", p, err)
		}
		pan, tilt, err := c.PanTiltPosition(context.Background())
		if err != nil || pan != -2 || tilt != 16 {
			t.Fatalf("pt %d %d %v", pan, tilt, err)
		}
	})
}

func TestTimeoutAndRetry(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr Framing) {
		cam := newFakeCamera(t, fr, func(n int, _ PayloadType, _ []byte) [][]byte {
			if n == 0 {
				return nil // drop the first attempt
			}
			return [][]byte{done}
		})
		c := cam.client(t, Options{Timeout: 50 * time.Millisecond, Retries: 1})
		if err := c.Do(context.Background(), ZoomStop()); err != nil {
			t.Fatal(err)
		}
		if fr == FramingIP {
			_, s0, _, _ := DecodeIP(cam.packets()[0])
			_, s1, _, _ := DecodeIP(cam.packets()[1])
			if s0 != s1 {
				t.Errorf("retry used seq %d, want %d", s1, s0)
			}
		}

		silent := newFakeCamera(t, fr, func(int, PayloadType, []byte) [][]byte { return nil })
		err := silent.client(t, Options{Timeout: 30 * time.Millisecond}).Do(context.Background(), ZoomStop())
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("got %v, want ErrTimeout", err)
		}
	})
}

// newIPCamera is a fake whose respond returns complete IP packets, so tests
// can control payload type and sequence number.
func newIPCamera(t *testing.T, respond func(n int, pt PayloadType, seq uint32, msg []byte) [][]byte) *fakeCamera {
	return startFake(t, &fakeCamera{framing: FramingIP, ipRespond: respond})
}

func TestStaleSequenceIgnored(t *testing.T) {
	cam := newIPCamera(t, func(_ int, _ PayloadType, seq uint32, _ []byte) [][]byte {
		return [][]byte{
			EncodeIP(PayloadReply, seq+100, []byte{0x90, 0x61, 0x41, 0xFF}), // stale error
			EncodeIP(PayloadReply, seq, done),
		}
	})
	if err := cam.client(t, Options{}).Do(context.Background(), ZoomStop()); err != nil {
		t.Fatalf("stale error reply was not ignored: %v", err)
	}
}

func TestSequenceAbnormalityResets(t *testing.T) {
	var resets atomic.Int32
	cam := newIPCamera(t, func(_ int, pt PayloadType, seq uint32, _ []byte) [][]byte {
		if pt == PayloadControlCommand {
			resets.Add(1)
			return [][]byte{EncodeIP(PayloadControlReply, seq, []byte{0x01})}
		}
		if resets.Load() == 0 {
			return [][]byte{EncodeIP(PayloadControlReply, seq, []byte{0x0F, 0x01})}
		}
		return [][]byte{EncodeIP(PayloadReply, seq, done)}
	})
	c := cam.client(t, Options{})
	c.seq = 42
	if err := c.Do(context.Background(), PowerCmd(PowerOn)); err != nil {
		t.Fatal(err)
	}
	if n := resets.Load(); n != 1 {
		t.Fatalf("resets = %d, want 1", n)
	}
	// After the reset the command is resent with sequence 0.
	_, seq, _, _ := DecodeIP(cam.packets()[2])
	if seq != 0 {
		t.Errorf("resent seq = %d, want 0", seq)
	}
}

func TestResetSequenceRawUnsupported(t *testing.T) {
	cam := newFakeCamera(t, FramingRaw, func(int, PayloadType, []byte) [][]byte { return nil })
	if err := cam.client(t, Options{}).ResetSequence(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestContextCanceled(t *testing.T) {
	cam := newFakeCamera(t, FramingIP, func(int, PayloadType, []byte) [][]byte { return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err := cam.client(t, Options{Timeout: time.Second, Retries: 3}).Do(ctx, ZoomStop())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestTrace(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr Framing) {
		cam := newFakeCamera(t, fr, func(_ int, _ PayloadType, _ []byte) [][]byte { return [][]byte{ack, done} })
		var mu sync.Mutex
		var got []string
		c := cam.client(t, Options{Trace: func(outbound bool, pkt []byte) {
			mu.Lock()
			defer mu.Unlock()
			dir := "<"
			if outbound {
				dir = ">"
			}
			got = append(got, dir+" "+Describe(fr, outbound, pkt))
		}})
		if err := c.Do(context.Background(), ZoomStop()); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(got) != 3 || got[0][0] != '>' || got[1][0] != '<' || got[2][0] != '<' {
			t.Fatalf("trace = %q, want send, ACK, completion", got)
		}
		if !strings.Contains(got[1], "ACK") || !strings.Contains(got[2], "completion") {
			t.Errorf("trace replies = %q", got[1:])
		}
	})
}
