// Package api exposes camera control and the camera registry as a REST API
// with an OpenAPI description and interactive docs at /docs.
package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"camera-control/internal/atem"
	"camera-control/internal/camera"
	"camera-control/internal/db"
	"camera-control/internal/visca"
)

// Prefix is the path prefix of every API operation.
const Prefix = "/api/v1"

const description = `Control VISCA PTZ cameras over the network, and manage the list of cameras.

## Quick start

1. Register a camera with **POST /api/v1/cameras**, giving it a URL-friendly
   ` + "`slug`" + `, a ` + "`name`" + ` and its ` + "`host`" + `. Port, framing and VISCA address have defaults.
2. Read its live state with **GET /api/v1/cameras/{slug}/status**.
3. Drive it with the control endpoints, e.g. **PUT /api/v1/cameras/{slug}/zoom**.

## Conventions

* ` + "`GET`" + ` reads live state from the camera.
* ` + "`PUT`" + ` sets an absolute state (a position, a mode, on/off).
* ` + "`POST`" + ` triggers an action (start/stop a move, recall a preset); actions return **204**.
* Continuous moves (` + "`/zoom/drive`" + `, ` + "`/focus/drive`" + `, ` + "`/pantilt/move`" + `) run until the matching
  ` + "`/stop`" + ` call, or for ` + "`duration_ms`" + ` if given (the request then returns after the stop).

## Errors

Errors are RFC 9457 problem documents.

| Status | Meaning |
|---|---|
| 404 | unknown camera slug |
| 409 | duplicate slug, or the camera refused the command in its current state (e.g. focus moves need manual focus mode) |
| 422 | invalid request values |
| 502 | network failure or protocol error talking to the camera |
| 503 | the camera is busy (command buffer full); retry shortly |
| 504 | the camera did not reply in time |
`

// Server holds the dependencies shared by all handlers.
type Server struct {
	db   *pgxpool.Pool // for transactions
	q    *db.Queries
	pool *camera.Pool
	atem *atem.Switchers
}

// New builds the HTTP handler: the API under Prefix, the OpenAPI spec at
// /openapi.{json,yaml}, the docs at /docs, and /healthz. sw holds the ATEM
// switcher sessions; the caller configures it from the saved switchers.
func New(dbpool *pgxpool.Pool, pool *camera.Pool, sw *atem.Switchers) http.Handler {
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("Camera Control API", "1.0.0")
	cfg.Info.Description = description
	cfg.DocsRenderer = huma.DocsRendererStoplightElements
	cfg.Tags = []*huma.Tag{
		{Name: "Cameras", Description: "The camera registry: connection details for each camera, addressed by slug."},
		{Name: "Power", Description: "Power on / standby."},
		{Name: "Zoom", Description: "Optical zoom. Positions run from 0 (wide) to 16384 (0x4000, optical tele)."},
		{Name: "Focus", Description: "Focus mode and position. Moving the focus needs manual focus mode."},
		{Name: "Pan/Tilt", Description: "Pan/tilt head: continuous moves, absolute and relative positioning."},
		{Name: "Presets", Description: "Camera memory presets 0-254. A preset stores the camera's current position; VISCA cannot write preset values directly."},
		{Name: "Exposure", Description: "Auto-exposure mode, backlight and exposure compensation."},
		{Name: "White balance", Description: "White balance mode and one-push calibration."},
		{Name: "Image", Description: "Image orientation."},
		{Name: "Settings", Description: "Adjustable 0-255 values: iris, shutter, gain, bright, expcomp, rgain, bgain. Which ones take effect depends on the exposure / white balance mode."},
		{Name: "System", Description: "Interface and protocol housekeeping."},
		{Name: "Raw", Description: "Send arbitrary VISCA messages."},
		{Name: "ATEM", Description: "Saved ATEM switchers: which input is on program (live) and on preview, and switching between them. Each switcher says which camera feeds each of its inputs; a broadcast uses at most one switcher."},
		{Name: "Preferences", Description: "camops-wide preferences shared by every browser: move speeds and how many preset buttons to show."},
		{Name: "Broadcasts", Description: "Saved multi-camera setups: their cameras and named buttons (shots) that recall or store positions on one or several cameras."},
	}
	api := humago.New(mux, cfg)

	s := &Server{db: dbpool, q: db.New(dbpool), pool: pool, atem: sw}
	s.registerCameras(api)
	s.registerPower(api)
	s.registerZoom(api)
	s.registerFocus(api)
	s.registerPanTilt(api)
	s.registerPresets(api)
	s.registerExposure(api)
	s.registerWhiteBalance(api)
	s.registerImage(api)
	s.registerSettings(api)
	s.registerSystem(api)
	s.registerRaw(api)
	s.registerBroadcasts(api)
	s.registerAtem(api)
	s.registerPreferences(api)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := dbpool.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs", http.StatusFound)
	})
	return mux
}

// SlugInput is embedded in every per-camera request.
type SlugInput struct {
	Slug string `path:"slug" doc:"Camera slug" example:"stage-left"`
}

// camera loads a camera by slug, mapping a miss to 404.
func (s *Server) camera(ctx context.Context, slug string) (db.Camera, error) {
	cam, err := s.q.GetCameraBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return cam, huma.Error404NotFound("camera " + slug + " not found")
	}
	return cam, err
}

// with runs fn against the camera's VISCA client, mapping failures to HTTP
// errors. hint is added to "not executable" replies.
func (s *Server) with(ctx context.Context, slug, hint string, fn func(c *visca.Client) error) error {
	cam, err := s.camera(ctx, slug)
	if err != nil {
		return err
	}
	return httpError(s.pool.With(ctx, cam, fn), hint)
}

// do validates and sends a command to the camera.
func (s *Server) do(ctx context.Context, slug, hint string, cmd visca.Command) error {
	if err := cmd.Err(); err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	return s.with(ctx, slug, hint, func(c *visca.Client) error { return c.Do(ctx, cmd) })
}

// Empty is the output of operations that return 204 No Content.
type Empty struct{}

// controlErrors are the error statuses any camera operation can return.
var controlErrors = []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity,
	http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout}

// op describes a per-camera operation; path is relative to /cameras/{slug}.
func op(id, method, path, tag, summary, desc string) huma.Operation {
	return huma.Operation{
		OperationID: id,
		Method:      method,
		Path:        Prefix + "/cameras/{slug}" + path,
		Tags:        []string{tag},
		Summary:     summary,
		Description: desc,
		Errors:      controlErrors,
	}
}

// action registers a body-less POST that sends one fixed command.
func (s *Server) action(api huma.API, o huma.Operation, hint string, cmd visca.Command) {
	huma.Register(api, o, func(ctx context.Context, in *SlugInput) (*Empty, error) {
		return nil, s.do(ctx, in.Slug, hint, cmd)
	})
}
