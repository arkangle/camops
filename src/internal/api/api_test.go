package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver "pgx", for goose
	"github.com/pressly/goose/v3"

	"camera-control/internal/api"
	"camera-control/internal/atem"
	"camera-control/internal/camera"
	"camera-control/internal/emulator"
	"camera-control/internal/visca"
)

// testDBURL is the URL of a separate <db>_test database, so the tests never
// touch development data.
var testDBURL string

func TestMain(m *testing.M) {
	base := strings.ReplaceAll(os.Getenv("DATABASE_URL"), "DB_HOST", os.Getenv("DB_HOST"))
	if base == "" {
		fmt.Println("skipping api tests: DATABASE_URL is not set (run them with: task test)")
		os.Exit(0)
	}
	var err error
	if testDBURL, err = prepareTestDB(base); err != nil {
		fmt.Fprintln(os.Stderr, "test database:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// prepareTestDB creates <db>_test next to the database in base if needed and
// applies the goose migrations to it.
func prepareTestDB(base string) (string, error) {
	ctx := context.Background()
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	name := strings.TrimPrefix(u.Path, "/") + "_test"
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
			return "", err
		}
	}
	u.Path = "/" + name
	testURL := u.String()

	dir := os.Getenv("GOOSE_MIGRATION_DIR")
	if dir == "" {
		dir = "../../db/migrations"
	}
	sqldb, err := sql.Open("pgx", testURL)
	if err != nil {
		return "", err
	}
	defer sqldb.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqldb, os.DirFS(dir))
	if err != nil {
		return "", err
	}
	if _, err := p.Up(ctx); err != nil {
		return "", err
	}
	return testURL, nil
}

// startEmulator runs a virtual camera on a random local UDP port and returns
// the port.
func startEmulator(t *testing.T) int {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cam := emulator.NewCamera("test")
	go cam.Run(ctx, 10*time.Millisecond)
	srv := &emulator.Server{Camera: cam, Address: 1, Log: emulator.NewEventLog(10, logger)}
	go srv.ServeUDP(ctx, conn, visca.FramingIP)
	return conn.LocalAddr().(*net.UDPAddr).Port
}

type client struct {
	t   *testing.T
	url string
}

func newAPI(t *testing.T) *client {
	t.Helper()
	ctx := context.Background()
	dbpool, err := pgxpool.New(ctx, testDBURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(dbpool.Close)
	if _, err := dbpool.Exec(ctx, "TRUNCATE cameras, broadcasts, atem_switchers RESTART IDENTITY CASCADE"); err != nil {
		t.Fatal(err)
	}
	// No settings rows means the defaults.
	if _, err := dbpool.Exec(ctx, "DELETE FROM app_settings"); err != nil {
		t.Fatal(err)
	}
	pool := camera.NewPool(nil)
	t.Cleanup(pool.Close)
	actx, acancel := context.WithCancel(ctx)
	t.Cleanup(acancel)
	ts := httptest.NewServer(api.New(dbpool, pool, atem.NewSwitchers(actx, atem.Options{})))
	t.Cleanup(ts.Close)
	return &client{t: t, url: ts.URL + api.Prefix}
}

// call sends a request and checks the status, decoding a JSON reply into out.
func (c *client) call(method, path string, body any, want int, out any) {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
}

func (c *client) addCamera(slug string, port int) {
	c.t.Helper()
	c.call("POST", "/cameras", map[string]any{"slug": slug, "name": "Test " + slug, "host": "127.0.0.1", "port": port, "timeout_ms": 300}, 201, nil)
}

func TestCameraRegistry(t *testing.T) {
	c := newAPI(t)
	var cam api.Camera
	c.call("POST", "/cameras", map[string]any{"slug": "stage-left", "name": "Stage left", "host": "10.0.0.5", "port": 52381}, 201, &cam)
	if cam.Framing != "ip" || cam.Address != 1 || cam.TimeoutMs != 2000 || cam.Port != 52381 {
		t.Errorf("defaults not applied: %+v", cam)
	}
	c.call("POST", "/cameras", map[string]any{"slug": "stage-left", "name": "Dup", "host": "10.0.0.6", "port": 52381}, 409, nil)
	c.call("POST", "/cameras", map[string]any{"slug": "no-port", "name": "x", "host": "h"}, 422, nil)
	c.call("POST", "/cameras", map[string]any{"slug": "Bad Slug", "name": "x", "host": "h", "port": 52381}, 422, nil)
	c.call("POST", "/cameras", map[string]any{"slug": "x", "name": "x", "host": "h", "port": 52381, "address": 9}, 422, nil)

	c.call("PATCH", "/cameras/stage-left", map[string]any{"slug": "stage", "port": 1259, "framing": "raw"}, 200, &cam)
	if cam.Slug != "stage" || cam.Port != 1259 || cam.Framing != "raw" || cam.Name != "Stage left" {
		t.Errorf("patch: %+v", cam)
	}
	c.call("GET", "/cameras/stage-left", nil, 404, nil)

	// Port 0 means the framing default, on create and on update.
	c.call("POST", "/cameras", map[string]any{"slug": "zero-ip", "name": "x", "host": "h", "port": 0}, 201, &cam)
	if cam.Port != 52381 {
		t.Errorf("create port 0 (ip): got %d, want 52381", cam.Port)
	}
	c.call("POST", "/cameras", map[string]any{"slug": "zero-raw", "name": "x", "host": "h", "port": 0, "framing": "raw"}, 201, &cam)
	if cam.Port != 1259 {
		t.Errorf("create port 0 (raw): got %d, want 1259", cam.Port)
	}
	c.call("PATCH", "/cameras/zero-ip", map[string]any{"port": 0, "framing": "raw"}, 200, &cam)
	if cam.Port != 1259 {
		t.Errorf("patch port 0 to raw: got %d, want 1259", cam.Port)
	}
	c.call("DELETE", "/cameras/zero-ip", nil, 204, nil)
	c.call("DELETE", "/cameras/zero-raw", nil, 204, nil)

	var list []api.Camera
	c.call("GET", "/cameras", nil, 200, &list)
	if len(list) != 1 || list[0].Slug != "stage" {
		t.Errorf("list: %+v", list)
	}
	c.call("DELETE", "/cameras/stage", nil, 204, nil)
	c.call("DELETE", "/cameras/stage", nil, 404, nil)
	c.call("GET", "/cameras/stage/zoom", nil, 404, nil)
}

func TestControl(t *testing.T) {
	c := newAPI(t)
	c.addCamera("emu", startEmulator(t))

	c.call("PUT", "/cameras/emu/power", map[string]any{"state": "on"}, 204, nil)
	var onoff api.OnOffBody
	c.call("GET", "/cameras/emu/power", nil, 200, &onoff)
	if onoff.State != "on" {
		t.Errorf("power = %q", onoff.State)
	}

	c.call("PUT", "/cameras/emu/zoom", map[string]any{"position": 4000}, 204, nil)
	var pos api.PositionBody
	c.call("GET", "/cameras/emu/zoom", nil, 200, &pos)
	if pos.Position != 4000 {
		t.Errorf("zoom = %d", pos.Position)
	}
	c.call("POST", "/cameras/emu/zoom/drive", map[string]any{"direction": "tele", "duration_ms": 100}, 204, nil)
	c.call("POST", "/cameras/emu/zoom/drive", map[string]any{"direction": "sideways"}, 422, nil)

	// Focus moves are refused in auto focus mode.
	c.call("POST", "/cameras/emu/focus/drive", map[string]any{"direction": "far", "duration_ms": 50}, 409, nil)
	c.call("PUT", "/cameras/emu/focus/mode", map[string]any{"mode": "manual"}, 204, nil)
	c.call("POST", "/cameras/emu/focus/drive", map[string]any{"direction": "far", "duration_ms": 50}, 204, nil)
	c.call("PUT", "/cameras/emu/focus/position", map[string]any{"position": 1000}, 204, nil)
	var focus api.FocusState
	c.call("GET", "/cameras/emu/focus", nil, 200, &focus)
	if focus.Mode != "manual" || focus.Position != 1000 {
		t.Errorf("focus = %+v", focus)
	}

	c.call("PUT", "/cameras/emu/pantilt", map[string]any{"pan": -500, "tilt": 200}, 204, nil)
	var pt api.PanTiltPosition
	c.call("GET", "/cameras/emu/pantilt", nil, 200, &pt)
	if pt.Pan != -500 || pt.Tilt != 200 {
		t.Errorf("pantilt = %+v", pt)
	}
	c.call("PUT", "/cameras/emu/pantilt", map[string]any{"pan": 0, "tilt": 0, "pan_speed": 30}, 422, nil)

	// Store a preset, move away, recall it.
	c.call("PUT", "/cameras/emu/presets/3", nil, 204, nil)
	c.call("POST", "/cameras/emu/pantilt/home", nil, 204, nil)
	c.call("POST", "/cameras/emu/presets/3/recall", nil, 204, nil)
	c.call("GET", "/cameras/emu/pantilt", nil, 200, &pt)
	if pt.Pan != -500 || pt.Tilt != 200 {
		t.Errorf("after recall pantilt = %+v", pt)
	}
	c.call("PUT", "/cameras/emu/presets/255", nil, 422, nil)

	c.call("PUT", "/cameras/emu/image/mirror", map[string]any{"state": "on"}, 204, nil)
	var st api.Status
	c.call("GET", "/cameras/emu/status", nil, 200, &st)
	if st.Power == nil || *st.Power != "on" || st.Mirror == nil || *st.Mirror != "on" || st.Zoom == nil {
		t.Errorf("status = %+v", st)
	}

	var raw api.RawReply
	c.call("POST", "/cameras/emu/raw", map[string]any{"hex": "81 09 04 00 FF"}, 200, &raw)
	if raw.Reply != "02" {
		t.Errorf("raw power inquiry reply = %q", raw.Reply)
	}
	c.call("POST", "/cameras/emu/raw", map[string]any{"hex": "zz zz zz"}, 422, nil)
	c.call("GET", "/cameras/emu/settings/volume", nil, 422, nil)

	// Setting an absolute value reads the setting name from the path (it was
	// once lost, giving `invalid value ""`).
	// Gain is the camera's own in auto exposure: refused until manual.
	c.call("PUT", "/cameras/emu/settings/gain", map[string]any{"value": 5}, 409, nil)
	c.call("PUT", "/cameras/emu/exposure/mode", map[string]any{"mode": "manual"}, 204, nil)
	c.call("PUT", "/cameras/emu/settings/gain", map[string]any{"value": 5}, 204, nil)
	var sv api.SettingValue
	c.call("GET", "/cameras/emu/settings/gain", nil, 200, &sv)
	if sv.Value != 5 {
		t.Errorf("gain after set = %d, want 5", sv.Value)
	}
	c.call("PUT", "/cameras/emu/settings/volume", map[string]any{"value": 5}, 422, nil)
}

func TestCameraUnreachable(t *testing.T) {
	c := newAPI(t)
	// Bind then release a UDP port so nothing answers on it.
	conn, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	port := conn.LocalAddr().(*net.UDPAddr).Port
	conn.Close()
	c.addCamera("gone", port)
	// Depending on the OS the probe either times out (504) or gets an ICMP
	// port-unreachable (502).
	for _, path := range []string{"/cameras/gone/zoom"} {
		req, _ := http.NewRequest("GET", c.url+path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 504 && resp.StatusCode != 502 {
			t.Errorf("status %d, want 502/504: %s", resp.StatusCode, body)
		}
		if !strings.Contains(resp.Header.Get("Content-Type"), "problem+json") {
			t.Errorf("content type %q", resp.Header.Get("Content-Type"))
		}
	}
}
