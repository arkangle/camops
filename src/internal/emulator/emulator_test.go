package emulator

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"camera-control/internal/visca"
)

func startEmu(t *testing.T, framing visca.Framing) (*Camera, *EventLog, *visca.Client) {
	t.Helper()
	cam := NewCamera("test")
	log := NewEventLog(100, nil)
	srv := &Server{Camera: cam, Address: 1, Log: log}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ServeUDP(ctx, conn, framing)
	c, err := visca.Dial(conn.LocalAddr().String(), visca.Options{Framing: framing, Timeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return cam, log, c
}

func bothFramings(t *testing.T, fn func(t *testing.T, fr visca.Framing)) {
	for _, fr := range []visca.Framing{visca.FramingIP, visca.FramingRaw} {
		t.Run(fr.String(), func(t *testing.T) { fn(t, fr) })
	}
}

func TestPowerAndNotExecutable(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr visca.Framing) {
		_, _, c := startEmu(t, fr)
		ctx := context.Background()
		if err := c.Do(ctx, visca.PowerCmd(visca.PowerOff)); err != nil {
			t.Fatal(err)
		}
		if p, err := c.PowerStatus(ctx); err != nil || p != visca.PowerOff {
			t.Fatalf("power %v %v", p, err)
		}
		var verr *visca.Error
		if err := c.Do(ctx, visca.ZoomDirect(10)); !errors.As(err, &verr) || verr.Code != visca.ErrCodeNotExecutable {
			t.Fatalf("expected not executable, got %v", err)
		}
		if err := c.Do(ctx, visca.PowerCmd(visca.PowerOn)); err != nil {
			t.Fatal(err)
		}
		if p, _ := c.PowerStatus(ctx); p != visca.PowerOn {
			t.Fatalf("power %v", p)
		}
	})
}

func TestPositionsAndPresets(t *testing.T) {
	bothFramings(t, func(t *testing.T, fr visca.Framing) {
		_, _, c := startEmu(t, fr)
		ctx := context.Background()
		must := func(cmd visca.Command) {
			t.Helper()
			if err := c.Do(ctx, cmd); err != nil {
				t.Fatal(err)
			}
		}
		must(visca.ZoomDirect(0x1234))
		if z, err := c.ZoomPosition(ctx); err != nil || z != 0x1234 {
			t.Fatalf("zoom %X %v", z, err)
		}
		must(visca.PanTiltAbsolute(10, 10, -200, 100))
		must(visca.PresetSet(1))
		must(visca.PanTiltHome())
		if p, tl, _ := c.PanTiltPosition(ctx); p != 0 || tl != 0 {
			t.Fatalf("home %d %d", p, tl)
		}
		must(visca.PresetRecall(1))
		if p, tl, err := c.PanTiltPosition(ctx); err != nil || p != -200 || tl != 100 {
			t.Fatalf("recall %d %d %v", p, tl, err)
		}
		must(visca.WBModeCmd(visca.WBOutdoor))
		if m, _ := c.WBMode(ctx); m != visca.WBOutdoor {
			t.Fatalf("wb %v", m)
		}
		must(visca.AEModeCmd(visca.AEIrisPriority))
		must(visca.SettingDirect(visca.SettingIris, 0x0F))
		must(visca.SettingUp(visca.SettingIris))
		if v, _ := c.SettingValue(ctx, visca.SettingIris); v != 0x10 {
			t.Fatalf("iris %X", v)
		}
		must(visca.MirrorCmd(visca.On))
		if v, _ := c.Mirror(ctx); v != visca.On {
			t.Fatalf("mirror %v", v)
		}
	})
}

func TestPresetFocus(t *testing.T) {
	_, _, c := startEmu(t, visca.FramingIP)
	ctx := context.Background()
	must := func(cmd visca.Command) {
		t.Helper()
		if err := c.Do(ctx, cmd); err != nil {
			t.Fatal(err)
		}
	}
	check := func(mode visca.FocusMode, pos uint16) {
		t.Helper()
		m, err := c.FocusMode(ctx)
		if err != nil || m != mode {
			t.Fatalf("mode %v %v, want %v", m, err, mode)
		}
		if f, err := c.FocusPosition(ctx); err != nil || f != pos {
			t.Fatalf("focus %X %v, want %X", f, err, pos)
		}
	}

	// Stored in manual: recall from auto comes back manual at the stored focus.
	must(visca.FocusModeCmd(visca.FocusManual))
	must(visca.FocusDirect(0x100))
	must(visca.PresetSet(2))
	must(visca.FocusDirect(0x200))
	must(visca.FocusModeCmd(visca.FocusAuto))
	must(visca.PresetRecall(2))
	check(visca.FocusManual, 0x100)

	// Stored in auto: recall from manual goes back to auto, focus left alone.
	must(visca.FocusModeCmd(visca.FocusAuto))
	must(visca.PresetSet(3))
	must(visca.FocusModeCmd(visca.FocusManual))
	must(visca.FocusDirect(0x300))
	must(visca.PresetRecall(3))
	check(visca.FocusAuto, 0x300)
}

func TestFocusRequiresManual(t *testing.T) {
	_, _, c := startEmu(t, visca.FramingIP)
	ctx := context.Background()
	if err := c.Do(ctx, visca.FocusDirect(0x100)); err == nil {
		t.Fatal("expected error in auto focus mode")
	}
	if err := c.Do(ctx, visca.FocusModeCmd(visca.FocusManual)); err != nil {
		t.Fatal(err)
	}
	if err := c.Do(ctx, visca.FocusDirect(0x100)); err != nil {
		t.Fatal(err)
	}
	if f, _ := c.FocusPosition(ctx); f != 0x100 {
		t.Fatalf("focus %X", f)
	}
}

func TestSettingsNeedMatchingMode(t *testing.T) {
	_, _, c := startEmu(t, visca.FramingIP)
	ctx := context.Background()
	try := func(mode visca.AEMode, s visca.Setting, ok bool) {
		t.Helper()
		if err := c.Do(ctx, visca.AEModeCmd(mode)); err != nil {
			t.Fatal(err)
		}
		err := c.Do(ctx, visca.SettingDirect(s, 0x05))
		if ok != (err == nil) {
			t.Errorf("%v in %v: err %v, want ok=%v", s, mode, err, ok)
		}
	}
	try(visca.AEFullAuto, visca.SettingIris, false)
	try(visca.AEShutterPriority, visca.SettingIris, false)
	try(visca.AEIrisPriority, visca.SettingIris, true)
	try(visca.AEManual, visca.SettingIris, true)
	try(visca.AEFullAuto, visca.SettingShutter, false)
	try(visca.AEShutterPriority, visca.SettingShutter, true)
	try(visca.AEIrisPriority, visca.SettingShutter, false)
	try(visca.AEIrisPriority, visca.SettingGain, false)
	try(visca.AEManual, visca.SettingGain, true)
	try(visca.AEFullAuto, visca.SettingBright, false)
	try(visca.AEBright, visca.SettingBright, true)
	try(visca.AEFullAuto, visca.SettingExpComp, true)
	try(visca.AEManual, visca.SettingExpComp, false)

	// Red and blue gain need manual white balance.
	if err := c.Do(ctx, visca.SettingUp(visca.SettingRGain)); err == nil {
		t.Error("rgain up in auto white balance: expected an error")
	}
	if err := c.Do(ctx, visca.WBModeCmd(visca.WBManual)); err != nil {
		t.Fatal(err)
	}
	if err := c.Do(ctx, visca.SettingUp(visca.SettingRGain)); err != nil {
		t.Errorf("rgain up in manual white balance: %v", err)
	}
}

func TestDriveTick(t *testing.T) {
	cam, _, c := startEmu(t, visca.FramingIP)
	ctx := context.Background()
	if err := c.Do(ctx, visca.PanTiltMove(visca.DirUpRight, 10, 10)); err != nil {
		t.Fatal(err)
	}
	cam.Tick(time.Second)
	p, tl, _ := c.PanTiltPosition(ctx)
	if p != 1000 || tl != 600 {
		t.Fatalf("after 1s: pan %d tilt %d", p, tl)
	}
	c.Do(ctx, visca.PanTiltStop())
	cam.Tick(time.Second)
	if p2, _, _ := c.PanTiltPosition(ctx); p2 != p {
		t.Fatalf("moved after stop: %d", p2)
	}
	c.Do(ctx, visca.ZoomTele(7))
	cam.Tick(10 * time.Second)
	if z, _ := c.ZoomPosition(ctx); z != ZoomMax {
		t.Fatalf("zoom not clamped: %X", z)
	}
}

func TestErrorsAndLog(t *testing.T) {
	_, log, c := startEmu(t, visca.FramingIP)
	ctx := context.Background()
	if err := c.ResetSequence(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := c.Inquire(ctx, visca.Raw([]byte{0x81, 0x01, 0x04, 0x99, 0xFF}))
	var verr *visca.Error
	if !errors.As(err, &verr) || verr.Code != visca.ErrCodeSyntax {
		t.Fatalf("expected syntax error, got %v", err)
	}
	if err := c.Do(ctx, visca.CommandCancel(1)); !errors.As(err, &verr) || verr.Code != visca.ErrCodeNoSocket {
		t.Fatalf("expected no socket, got %v", err)
	}
	if err := c.Do(ctx, visca.ZoomTele(3)); err != nil {
		t.Fatal(err)
	}
	backlog, _, cancel := log.Subscribe()
	defer cancel()
	if len(backlog) != 4 {
		t.Fatalf("got %d events", len(backlog))
	}
	last := backlog[3]
	if last.Decoded != "zoom tele speed=3" || *last.Seq != 2 || len(last.Replies) != 2 || last.Replies[1].Desc != "completion" {
		t.Fatalf("unexpected event %+v", last)
	}
	if backlog[0].Decoded != "reset sequence number" || backlog[1].Error != "syntax error" {
		t.Fatalf("unexpected events %+v", backlog[:2])
	}
}

func TestOtherAddressIgnored(t *testing.T) {
	_, log, c := startEmu(t, visca.FramingRaw)
	err := c.Do(context.Background(), visca.Raw([]byte{0x82, 0x01, 0x04, 0x00, 0x02, 0xFF}))
	if !errors.Is(err, visca.ErrTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
	backlog, _, cancel := log.Subscribe()
	defer cancel()
	if len(backlog) != 1 || !backlog[0].Ignored || !strings.Contains(backlog[0].Decoded, "camera 2") {
		t.Fatalf("unexpected %+v", backlog)
	}
}

func TestBroadcast(t *testing.T) {
	_, _, c := startEmu(t, visca.FramingRaw)
	if err := c.Do(context.Background(), visca.IFClear()); err != nil {
		t.Fatal(err)
	}
}

func TestWeb(t *testing.T) {
	cam := NewCamera("web")
	log := NewEventLog(10, nil)
	log.Add(Event{Decoded: "power on"})
	ts := httptest.NewServer(NewHandler(cam, log))
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/state")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("state: %v %v", res, err)
	}
	res.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/events", nil)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	buf := make([]byte, 4096)
	n, _ := res.Body.Read(buf)
	body := string(buf[:n])
	if !strings.Contains(body, "event: log") || !strings.Contains(body, `"power on"`) {
		t.Fatalf("unexpected SSE start: %q", body)
	}

	res, err = http.Get(ts.URL + "/")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("index: %v %v", res, err)
	}
	res.Body.Close()
}
