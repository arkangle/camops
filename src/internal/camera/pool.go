// Package camera manages long-lived VISCA client connections for the cameras
// registered in the database.
package camera

import (
	"camera-control/internal/db"
	"camera-control/internal/visca"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"
)

// LevelTrace is a log level below slog.LevelDebug, used for the per-packet
// VISCA trace. Handlers print it as "DEBUG-4" unless told otherwise; see
// ReplaceLevel.
const LevelTrace = slog.LevelDebug - 4

// ReplaceLevel is a slog.HandlerOptions.ReplaceAttr that names LevelTrace
// "TRACE" in log output.
func ReplaceLevel(_ []string, a slog.Attr) slog.Attr {
	if a.Key == slog.LevelKey {
		if l, ok := a.Value.Any().(slog.Level); ok && l == LevelTrace {
			a.Value = slog.StringValue("TRACE")
		}
	}
	return a
}

// Pool caches one visca.Client per camera id. Keeping the client open
// preserves the VISCA-over-IP sequence number between requests; visca.Client
// itself serialises concurrent requests.
type Pool struct {
	logger  *slog.Logger
	mu      sync.Mutex
	clients map[int64]*visca.Client
}

// NewPool returns an empty pool. If logger has LevelTrace enabled, every
// VISCA packet sent to or received from a camera is logged at that level; a
// nil logger disables this.
func NewPool(logger *slog.Logger) *Pool {
	return &Pool{logger: logger, clients: map[int64]*visca.Client{}}
}

// Options builds the visca client options for a camera row.
func Options(cam db.Camera) (visca.Options, error) {
	framing, err := visca.ParseFraming(cam.Framing)
	if err != nil {
		return visca.Options{}, err
	}
	return visca.Options{
		Framing: framing,
		Address: uint8(cam.Address),
		Timeout: time.Duration(cam.TimeoutMs) * time.Millisecond,
		Retries: int(cam.Retries),
	}, nil
}

// HostPort returns the UDP address of a camera, applying the framing's default
// port when none is stored.
func HostPort(cam db.Camera, framing visca.Framing) string {
	return net.JoinHostPort(cam.Host, strconv.Itoa(int(cam.Port)))
}

// Get returns the cached client for cam, dialling it on first use. Dialling a
// UDP socket sends nothing, so this never blocks on the camera.
func (p *Pool) Get(cam db.Camera) (*visca.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.clients[cam.ID]; ok {
		return c, nil
	}
	opt, err := Options(cam)
	if err != nil {
		return nil, err
	}
	addr := HostPort(cam, opt.Framing)
	if p.logger != nil && p.logger.Enabled(context.Background(), LevelTrace) {
		opt.Trace = tracer(p.logger, cam.Slug, addr, opt.Framing)
	}
	c, err := visca.Dial(addr, opt)
	if err != nil {
		return nil, err
	}
	p.clients[cam.ID] = c
	return c, nil
}

// tracer returns a visca.Options.Trace that logs each packet for one camera:
// a description of the command or reply and the VISCA message bytes (without
// the VISCA-over-IP header, whose payload type and sequence are in desc).
func tracer(logger *slog.Logger, slug, addr string, framing visca.Framing) func(bool, []byte) {
	return func(outbound bool, pkt []byte) {
		msg := "visca recv"
		if outbound {
			msg = "visca send"
		}
		payload := pkt
		if framing == visca.FramingIP {
			if _, _, p, err := visca.DecodeIP(pkt); err == nil {
				payload = p
			}
		}
		logger.Log(context.Background(), LevelTrace, msg,
			"camera", slug,
			"addr", addr,
			"desc", visca.Describe(framing, outbound, pkt),
			"hex", fmt.Sprintf("% X", payload),
		)
	}
}

// Do sends cmd to cam. A VISCA-over-IP sequence error triggers one sequence
// reset and retry.
func (p *Pool) Do(ctx context.Context, cam db.Camera, cmd visca.Command) error {
	_, err := p.Inquire(ctx, cam, cmd)
	return err
}

// Inquire sends cmd to cam and returns any reply data, with the same sequence
// recovery as Do.
func (p *Pool) Inquire(ctx context.Context, cam db.Camera, cmd visca.Command) ([]byte, error) {
	var data []byte
	err := p.With(ctx, cam, func(c *visca.Client) (err error) {
		data, err = c.Inquire(ctx, cmd)
		return err
	})
	return data, err
}

// With runs fn with cam's client, resetting the sequence and retrying once if
// fn fails with visca.ErrSequence.
func (p *Pool) With(ctx context.Context, cam db.Camera, fn func(*visca.Client) error) error {
	c, err := p.Get(cam)
	if err != nil {
		return err
	}
	err = fn(c)
	if errors.Is(err, visca.ErrSequence) {
		if rerr := c.ResetSequence(ctx); rerr != nil {
			return err
		}
		err = fn(c)
	}
	return err
}

// Invalidate closes and forgets the client for camera id, so the next Get
// dials again with fresh settings.
func (p *Pool) Invalidate(id int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.clients[id]; ok {
		c.Close()
		delete(p.clients, id)
	}
}

// Close closes every cached client.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, c := range p.clients {
		c.Close()
		delete(p.clients, id)
	}
}
