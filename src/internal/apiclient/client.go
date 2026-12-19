// Package apiclient is a typed Go client for the camops REST API (/api/v1),
// mirroring the web UI's web/src/lib/api.ts. The terminal edition (camtui)
// uses it, so it goes through the same server logic as the browser.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Prefix is the path prefix of every API operation.
const Prefix = "/api/v1"

// Client talks to one camops API server.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for the server at base, e.g. http://localhost:8090.
func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		// Long enough for a camera round trip with retries; moves with a
		// duration block until they stop, but camtui doesn't use those.
		http: &http.Client{Timeout: 15 * time.Second},
	}
}

// Base is the server URL the client talks to.
func (c *Client) Base() string { return c.base }

// Error is a failed request: the HTTP status and the message from the
// server's RFC 9457 problem document.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

type problem struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Errors []struct {
		Message  string `json:"message"`
		Location string `json:"location"`
	} `json:"errors"`
}

// problemMessage builds a readable message from a problem document, as the
// web client does: the detail (or title), then each field error.
func problemMessage(status int, body []byte) string {
	var p problem
	_ = json.Unmarshal(body, &p)
	base := p.Detail
	if base == "" {
		base = p.Title
	}
	if base == "" {
		base = strings.TrimSpace(string(body))
	}
	if base == "" {
		base = http.StatusText(status)
	}
	var details []string
	for _, e := range p.Errors {
		parts := []string{}
		if loc := strings.TrimPrefix(e.Location, "body."); loc != "" {
			parts = append(parts, loc)
		}
		if e.Message != "" {
			parts = append(parts, e.Message)
		}
		if len(parts) > 0 {
			details = append(details, strings.Join(parts, ": "))
		}
	}
	if len(details) > 0 {
		return fmt.Sprintf("%s (%s)", base, strings.Join(details, "; "))
	}
	return base
}

// do sends a request with an optional JSON body and decodes a JSON reply into
// out (if not nil).
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+Prefix+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return &Error{Status: resp.StatusCode, Message: problemMessage(resp.StatusCode, data)}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decoding %s %s: %w", method, path, err)
		}
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

func (c *Client) put(ctx context.Context, path string, body any) error {
	return c.do(ctx, http.MethodPut, path, body, nil)
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPost, path, body, out)
}

func (c *Client) del(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// ---- registry ---------------------------------------------------------------

// Cameras lists the registered cameras.
func (c *Client) Cameras(ctx context.Context) ([]Camera, error) {
	var out []Camera
	return out, c.get(ctx, "/cameras", &out)
}

// Camera reads one camera's registry entry.
func (c *Client) Camera(ctx context.Context, slug string) (Camera, error) {
	var out Camera
	return out, c.get(ctx, "/cameras/"+url.PathEscape(slug), &out)
}

// Cam returns the control endpoints of one camera.
func (c *Client) Cam(slug string) *Cam {
	return &Cam{c: c, path: "/cameras/" + url.PathEscape(slug)}
}

// ---- broadcasts ---------------------------------------------------------------

// Broadcasts lists the saved broadcasts.
func (c *Client) Broadcasts(ctx context.Context) ([]BroadcastSummary, error) {
	var out []BroadcastSummary
	return out, c.get(ctx, "/broadcasts", &out)
}

// Broadcast reads one broadcast with its cameras and buttons.
func (c *Client) Broadcast(ctx context.Context, id int) (Broadcast, error) {
	var out Broadcast
	return out, c.get(ctx, fmt.Sprintf("/broadcasts/%d", id), &out)
}

// RecallButton moves each camera of a button to its shot.
func (c *Client) RecallButton(ctx context.Context, id, button int) (ButtonRun, error) {
	var out ButtonRun
	return out, c.post(ctx, fmt.Sprintf("/broadcasts/%d/buttons/%d/recall", id, button), nil, &out)
}

// StoreButton saves where each camera of a button is now.
func (c *Client) StoreButton(ctx context.Context, id, button int) (ButtonRun, error) {
	var out ButtonRun
	return out, c.post(ctx, fmt.Sprintf("/broadcasts/%d/buttons/%d/store", id, button), nil, &out)
}

// ---- ATEM switcher ---------------------------------------------------------------

// Atem reads switcher id's program, preview and inputs.
func (c *Client) Atem(ctx context.Context, id int64) (AtemState, error) {
	var out AtemState
	return out, c.get(ctx, fmt.Sprintf("/atem/switchers/%d/state", id), &out)
}

// AtemPreview puts an input on preview.
func (c *Client) AtemPreview(ctx context.Context, id int64, input int) (AtemState, error) {
	var out AtemState
	return out, c.post(ctx, fmt.Sprintf("/atem/switchers/%d/preview/%d", id, input), nil, &out)
}

// AtemProgram puts an input straight on program (live).
func (c *Client) AtemProgram(ctx context.Context, id int64, input int) (AtemState, error) {
	var out AtemState
	return out, c.post(ctx, fmt.Sprintf("/atem/switchers/%d/program/%d", id, input), nil, &out)
}

// AtemCut swaps program and preview at once.
func (c *Client) AtemCut(ctx context.Context, id int64) (AtemState, error) {
	var out AtemState
	return out, c.post(ctx, fmt.Sprintf("/atem/switchers/%d/cut", id), nil, &out)
}

// AtemAuto runs the mix transition from preview to program.
func (c *Client) AtemAuto(ctx context.Context, id int64) (AtemState, error) {
	var out AtemState
	return out, c.post(ctx, fmt.Sprintf("/atem/switchers/%d/auto", id), nil, &out)
}
