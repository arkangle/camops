// Package camera manages long-lived VISCA client connections for the cameras
// registered in the database.
package camera

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"

	"camera-control/internal/db"
	"camera-control/internal/visca"
)

// Pool caches one visca.Client per camera id. Keeping the client open
// preserves the VISCA-over-IP sequence number between requests; visca.Client
// itself serialises concurrent requests.
type Pool struct {
	mu      sync.Mutex
	clients map[int64]*visca.Client
}

// NewPool returns an empty pool.
func NewPool() *Pool { return &Pool{clients: map[int64]*visca.Client{}} }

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
	port := framing.DefaultPort()
	if cam.Port.Valid {
		port = int(cam.Port.Int32)
	}
	return net.JoinHostPort(cam.Host, strconv.Itoa(port))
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
	c, err := visca.Dial(HostPort(cam, opt.Framing), opt)
	if err != nil {
		return nil, err
	}
	p.clients[cam.ID] = c
	return c, nil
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
