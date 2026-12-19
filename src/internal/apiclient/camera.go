package apiclient

import (
	"context"
	"errors"
	"fmt"
)

// Cam is the control endpoints of one camera.
type Cam struct {
	c    *Client
	path string
}

type stateBody struct {
	State string `json:"state"`
}

type modeBody struct {
	Mode string `json:"mode"`
}

// Status reads the full live state (9 camera inquiries).
func (m *Cam) Status(ctx context.Context) (Status, error) {
	var out Status
	return out, m.c.get(ctx, m.path+"/status", &out)
}

// Parts of a camera's live state that can be read on their own, so a command
// re-reads only what it changed. PTZFParts is what a broadcast tile shows.
var (
	AllParts  = []string{"power", "pantilt", "zoom", "focus", "exposure", "whitebalance", "image"}
	PTZFParts = []string{"pantilt", "zoom", "focus"}
)

// Parts reads the given parts of the live state through their own endpoints.
// Parts that fail are left nil and listed in Unavailable; it errors only if
// every part failed.
func (m *Cam) Parts(ctx context.Context, parts ...string) (Status, error) {
	var s Status
	var errs []error
	note := func(part string, err error) {
		if s.Unavailable == nil {
			s.Unavailable = map[string]string{}
		}
		s.Unavailable[part] = err.Error()
		errs = append(errs, err)
	}
	for _, part := range parts {
		switch part {
		case "power":
			var v stateBody
			if err := m.c.get(ctx, m.path+"/power", &v); err != nil {
				note(part, err)
			} else {
				s.Power = &v.State
			}
		case "pantilt":
			var v struct{ Pan, Tilt int }
			if err := m.c.get(ctx, m.path+"/pantilt", &v); err != nil {
				note(part, err)
			} else {
				s.Pan, s.Tilt = &v.Pan, &v.Tilt
			}
		case "zoom":
			var v struct{ Position int }
			if err := m.c.get(ctx, m.path+"/zoom", &v); err != nil {
				note(part, err)
			} else {
				s.Zoom = &v.Position
			}
		case "focus":
			var v struct {
				Mode     string
				Position int
			}
			if err := m.c.get(ctx, m.path+"/focus", &v); err != nil {
				note(part, err)
			} else {
				s.FocusMode, s.Focus = &v.Mode, &v.Position
			}
		case "exposure":
			var v modeBody
			if err := m.c.get(ctx, m.path+"/exposure/mode", &v); err != nil {
				note(part, err)
			} else {
				s.AEMode = &v.Mode
			}
		case "whitebalance":
			var v modeBody
			if err := m.c.get(ctx, m.path+"/white-balance/mode", &v); err != nil {
				note(part, err)
			} else {
				s.WBMode = &v.Mode
			}
		case "image":
			var mi, fl stateBody
			if err := m.c.get(ctx, m.path+"/image/mirror", &mi); err != nil {
				note(part, err)
			} else {
				s.Mirror = &mi.State
			}
			if err := m.c.get(ctx, m.path+"/image/flip", &fl); err != nil {
				note(part, err)
			} else {
				s.Flip = &fl.State
			}
		default:
			note(part, fmt.Errorf("unknown status part %q", part))
		}
	}
	if len(errs) > 0 && len(errs) >= len(parts) {
		return s, errors.Join(errs...)
	}
	return s, nil
}

// SetPower turns the camera on or puts it in standby ("on"/"off").
func (m *Cam) SetPower(ctx context.Context, state string) error {
	return m.c.put(ctx, m.path+"/power", stateBody{state})
}

// ---- pan/tilt

// PanTiltMove starts a continuous move until PanTiltStop.
func (m *Cam) PanTiltMove(ctx context.Context, direction string, panSpeed, tiltSpeed int) error {
	return m.c.post(ctx, m.path+"/pantilt/move", map[string]any{
		"direction": direction, "pan_speed": panSpeed, "tilt_speed": tiltSpeed,
	}, nil)
}

func (m *Cam) PanTiltStop(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/pantilt/stop", nil, nil)
}

func (m *Cam) PanTiltHome(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/pantilt/home", nil, nil)
}

// PanTiltReset recalibrates: the head sweeps its full range, then returns.
func (m *Cam) PanTiltReset(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/pantilt/reset", nil, nil)
}

func (m *Cam) PanTiltAbsolute(ctx context.Context, pan, tilt, panSpeed, tiltSpeed int) error {
	return m.c.put(ctx, m.path+"/pantilt", map[string]any{
		"pan": pan, "tilt": tilt, "pan_speed": panSpeed, "tilt_speed": tiltSpeed,
	})
}

func (m *Cam) PanTiltRelative(ctx context.Context, pan, tilt, panSpeed, tiltSpeed int) error {
	return m.c.post(ctx, m.path+"/pantilt/relative", map[string]any{
		"pan": pan, "tilt": tilt, "pan_speed": panSpeed, "tilt_speed": tiltSpeed,
	}, nil)
}

// ---- zoom

// ZoomDrive zooms ("tele" or "wide") until ZoomStop.
func (m *Cam) ZoomDrive(ctx context.Context, direction string, speed int) error {
	return m.c.post(ctx, m.path+"/zoom/drive", map[string]any{"direction": direction, "speed": speed}, nil)
}

func (m *Cam) ZoomStop(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/zoom/stop", nil, nil)
}

func (m *Cam) SetZoom(ctx context.Context, position int) error {
	return m.c.put(ctx, m.path+"/zoom", map[string]any{"position": position})
}

// ---- focus

// SetFocusMode sets "auto", "manual" or "toggle".
func (m *Cam) SetFocusMode(ctx context.Context, mode string) error {
	return m.c.put(ctx, m.path+"/focus/mode", modeBody{mode})
}

// FocusDrive moves focus ("far" or "near") until FocusStop; needs manual focus.
func (m *Cam) FocusDrive(ctx context.Context, direction string, speed int) error {
	return m.c.post(ctx, m.path+"/focus/drive", map[string]any{"direction": direction, "speed": speed}, nil)
}

func (m *Cam) FocusStop(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/focus/stop", nil, nil)
}

func (m *Cam) SetFocus(ctx context.Context, position int) error {
	return m.c.put(ctx, m.path+"/focus/position", map[string]any{"position": position})
}

func (m *Cam) FocusOnePush(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/focus/one-push", nil, nil)
}

func (m *Cam) FocusInfinity(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/focus/infinity", nil, nil)
}

// ---- presets

// Presets lists the presets camops has recorded as set.
func (m *Cam) Presets(ctx context.Context) ([]PresetRecord, error) {
	var out []PresetRecord
	return out, m.c.get(ctx, m.path+"/presets", &out)
}

// PresetStore saves the camera's current position as preset n.
func (m *Cam) PresetStore(ctx context.Context, n int) error {
	return m.c.do(ctx, "PUT", fmt.Sprintf("%s/presets/%d", m.path, n), nil, nil)
}

func (m *Cam) PresetRecall(ctx context.Context, n int) error {
	return m.c.post(ctx, fmt.Sprintf("%s/presets/%d/recall", m.path, n), nil, nil)
}

func (m *Cam) PresetClear(ctx context.Context, n int) error {
	return m.c.del(ctx, fmt.Sprintf("%s/presets/%d", m.path, n))
}

// ---- exposure, white balance, image

func (m *Cam) SetExposureMode(ctx context.Context, mode string) error {
	return m.c.put(ctx, m.path+"/exposure/mode", modeBody{mode})
}

// Backlight reads backlight compensation ("on"/"off"); it is not in /status.
func (m *Cam) Backlight(ctx context.Context) (string, error) {
	var out stateBody
	return out.State, m.c.get(ctx, m.path+"/exposure/backlight", &out)
}

func (m *Cam) SetBacklight(ctx context.Context, state string) error {
	return m.c.put(ctx, m.path+"/exposure/backlight", stateBody{state})
}

func (m *Cam) SetExposureComp(ctx context.Context, state string) error {
	return m.c.put(ctx, m.path+"/exposure/compensation", stateBody{state})
}

func (m *Cam) SetWBMode(ctx context.Context, mode string) error {
	return m.c.put(ctx, m.path+"/white-balance/mode", modeBody{mode})
}

func (m *Cam) WBOnePush(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/white-balance/one-push", nil, nil)
}

func (m *Cam) SetMirror(ctx context.Context, state string) error {
	return m.c.put(ctx, m.path+"/image/mirror", stateBody{state})
}

func (m *Cam) SetFlip(ctx context.Context, state string) error {
	return m.c.put(ctx, m.path+"/image/flip", stateBody{state})
}

// ---- settings (iris, shutter, gain, bright, expcomp, rgain, bgain)

func (m *Cam) Setting(ctx context.Context, name string) (int, error) {
	var out struct{ Value int }
	return out.Value, m.c.get(ctx, m.path+"/settings/"+name, &out)
}

func (m *Cam) SetSetting(ctx context.Context, name string, value int) error {
	return m.c.put(ctx, m.path+"/settings/"+name, map[string]any{"value": value})
}

// StepSetting steps a setting "up", "down" or "reset"s it.
func (m *Cam) StepSetting(ctx context.Context, name, op string) error {
	return m.c.post(ctx, m.path+"/settings/"+name+"/"+op, nil, nil)
}

// ---- system and raw

func (m *Cam) IFClear(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/system/if-clear", nil, nil)
}

func (m *Cam) AddressSet(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/system/address-set", nil, nil)
}

func (m *Cam) Cancel(ctx context.Context, socket int) error {
	return m.c.post(ctx, m.path+"/system/cancel", map[string]any{"socket": socket}, nil)
}

func (m *Cam) ResetSequence(ctx context.Context) error {
	return m.c.post(ctx, m.path+"/system/reset-sequence", nil, nil)
}

// Raw sends a VISCA message as hex and returns the reply as hex ("" for a
// bare ack).
func (m *Cam) Raw(ctx context.Context, hex string) (string, error) {
	var out struct{ Reply string }
	return out.Reply, m.c.post(ctx, m.path+"/raw", map[string]any{"hex": hex}, &out)
}
