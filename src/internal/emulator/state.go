// Package emulator implements a virtual VISCA camera: it keeps camera state,
// answers VISCA requests over UDP and records a decoded log of them.
package emulator

import (
	"context"
	"sort"
	"sync"
	"time"

	"camera-control/internal/visca"
)

// Nominal mechanical limits of the virtual camera. Real cameras differ.
const (
	ZoomMax  = 0x4000
	FocusMax = 0x4000
	PanMin   = -0x0990
	PanMax   = 0x0990
	TiltMin  = -0x0510
	TiltMax  = 0x0510
)

var defaultSettings = map[visca.Setting]byte{
	visca.SettingRGain:   0x80,
	visca.SettingBGain:   0x80,
	visca.SettingShutter: 0x11,
	visca.SettingIris:    0x0B,
	visca.SettingGain:    0x00,
	visca.SettingBright:  0x0D,
	visca.SettingExpComp: 0x07,
}

type preset struct {
	Pan, Tilt   float64
	Zoom, Focus float64
	FocusMode   visca.FocusMode
}

// Camera is the virtual camera's state. It is safe for concurrent use.
type Camera struct {
	mu      sync.Mutex
	name    string
	version uint64 // incremented on every change

	power     visca.Power
	zoom      float64
	focus     float64
	focusMode visca.FocusMode
	wb        visca.WBMode
	ae        visca.AEMode
	settings  map[visca.Setting]byte
	expComp   visca.OnOff
	backlight visca.OnOff
	mirror    visca.OnOff
	flip      visca.OnOff
	pan, tilt float64
	presets   map[int]preset

	zoomDrive  visca.ZoomDir
	zoomSpeed  int
	focusDrive visca.FocusDir
	focusSpeed int
	panDir     visca.PanDir
	tiltDir    visca.TiltDir
	panSpeed   byte
	tiltSpeed  byte
}

// NewCamera returns a powered-on camera in its default state.
func NewCamera(name string) *Camera {
	c := &Camera{name: name, power: visca.PowerOn, presets: map[int]preset{}}
	c.resetImage()
	c.stopAll()
	return c
}

func (c *Camera) resetImage() {
	c.focusMode = visca.FocusAuto
	c.wb = visca.WBAuto
	c.ae = visca.AEFullAuto
	c.expComp, c.backlight, c.mirror, c.flip = visca.Off, visca.Off, visca.Off, visca.Off
	c.settings = make(map[visca.Setting]byte, len(defaultSettings))
	for k, v := range defaultSettings {
		c.settings[k] = v
	}
}

func (c *Camera) stopAll() {
	c.zoomDrive, c.focusDrive = visca.ZoomStopDir, visca.FocusStopDir
	c.panDir, c.tiltDir = visca.PanStop, visca.TiltStop
}

// Version returns a counter that changes whenever the state changes.
func (c *Camera) Version() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Rates in position units per second.
func zoomRate(speed int) float64 {
	if speed == visca.StandardSpeed {
		speed = 3
	}
	return float64(speed+1) * 1024
}
func panRate(speed byte) float64  { return float64(speed) * 100 }
func tiltRate(speed byte) float64 { return float64(speed) * 60 }

// Tick advances continuous drives by dt.
func (c *Camera) Tick(dt time.Duration) {
	s := dt.Seconds()
	c.mu.Lock()
	defer c.mu.Unlock()
	moved := false
	if c.zoomDrive != visca.ZoomStopDir {
		d := zoomRate(c.zoomSpeed) * s
		if c.zoomDrive == visca.ZoomWideDir {
			d = -d
		}
		c.zoom = clamp(c.zoom+d, 0, ZoomMax)
		moved = true
	}
	if c.focusDrive != visca.FocusStopDir {
		d := zoomRate(c.focusSpeed) * s
		if c.focusDrive == visca.FocusNearDir {
			d = -d
		}
		c.focus = clamp(c.focus+d, 0, FocusMax)
		moved = true
	}
	switch c.panDir {
	case visca.PanLeft:
		c.pan = clamp(c.pan-panRate(c.panSpeed)*s, PanMin, PanMax)
		moved = true
	case visca.PanRight:
		c.pan = clamp(c.pan+panRate(c.panSpeed)*s, PanMin, PanMax)
		moved = true
	}
	switch c.tiltDir {
	case visca.TiltUp:
		c.tilt = clamp(c.tilt+tiltRate(c.tiltSpeed)*s, TiltMin, TiltMax)
		moved = true
	case visca.TiltDown:
		c.tilt = clamp(c.tilt-tiltRate(c.tiltSpeed)*s, TiltMin, TiltMax)
		moved = true
	}
	if moved {
		c.version++
	}
}

// Run calls Tick every interval until ctx is done.
func (c *Camera) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			c.Tick(now.Sub(last))
			last = now
		}
	}
}

func nibbles(v uint16, n int) []byte {
	out := make([]byte, n)
	for i := n - 1; i >= 0; i-- {
		out[i] = byte(v & 0x0F)
		v >>= 4
	}
	return out
}

// settingUsable reports whether a setting can be changed in the current
// modes, as on a Sony-style camera: iris in Manual or Iris Priority, shutter in
// Manual or Shutter Priority, gain in Manual, bright in Bright, exposure
// compensation in any automatic mode, and the red/blue gains with manual white
// balance. Otherwise the camera sets the value itself.
func (c *Camera) settingUsable(s visca.Setting) bool {
	switch s {
	case visca.SettingIris:
		return c.ae == visca.AEManual || c.ae == visca.AEIrisPriority
	case visca.SettingShutter:
		return c.ae == visca.AEManual || c.ae == visca.AEShutterPriority
	case visca.SettingGain:
		return c.ae == visca.AEManual
	case visca.SettingBright:
		return c.ae == visca.AEBright
	case visca.SettingExpComp:
		return c.ae != visca.AEManual
	case visca.SettingRGain, visca.SettingBGain:
		return c.wb == visca.WBManual
	}
	return true
}

// applySetting resets, steps or sets a setting value.
func (c *Camera) applySetting(r visca.Request) {
	switch r.Op {
	case visca.OpSettingReset:
		c.settings[r.Setting] = defaultSettings[r.Setting]
	case visca.OpSettingUp:
		if v := c.settings[r.Setting]; v < 0xFF {
			c.settings[r.Setting] = v + 1
		}
	case visca.OpSettingDown:
		if v := c.settings[r.Setting]; v > 0 {
			c.settings[r.Setting] = v - 1
		}
	case visca.OpSettingDirect:
		c.settings[r.Setting] = r.Value
	}
}

// Apply executes a decoded request. For inquiries it returns the reply data;
// a non-zero ErrorCode means the camera rejects the request.
func (c *Camera) Apply(r visca.Request) ([]byte, visca.ErrorCode) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if r.Inquiry {
		return c.inquire(r)
	}
	if c.power != visca.PowerOn && !(r.Op == visca.OpPower && r.Power == visca.PowerOn) {
		return nil, visca.ErrCodeNotExecutable
	}
	c.version++

	switch r.Op {
	case visca.OpPower:
		c.power = r.Power
		if r.Power == visca.PowerOff {
			c.stopAll()
		}
	case visca.OpZoomDrive:
		c.zoomDrive, c.zoomSpeed = r.Zoom, r.Speed
	case visca.OpZoomDirect:
		c.zoomDrive = visca.ZoomStopDir
		c.zoom = clamp(float64(r.Pos), 0, ZoomMax)
	case visca.OpFocusDrive, visca.OpFocusDirect, visca.OpFocusInfinity:
		if c.focusMode == visca.FocusAuto {
			return nil, visca.ErrCodeNotExecutable // manual focus required
		}
		switch r.Op {
		case visca.OpFocusDrive:
			c.focusDrive, c.focusSpeed = r.Focus, r.Speed
		case visca.OpFocusDirect:
			c.focusDrive = visca.FocusStopDir
			c.focus = clamp(float64(r.Pos), 0, FocusMax)
		default:
			c.focus = FocusMax
		}
	case visca.OpFocusMode:
		switch r.FocusMode {
		case visca.FocusToggle:
			if c.focusMode == visca.FocusAuto {
				c.focusMode = visca.FocusManual
			} else {
				c.focusMode = visca.FocusAuto
			}
		default:
			c.focusMode = r.FocusMode
		}
		if c.focusMode == visca.FocusAuto {
			c.focusDrive = visca.FocusStopDir
		}
	case visca.OpFocusOnePush:
		c.focus = FocusMax / 2
	case visca.OpWBMode:
		c.wb = r.WB
	case visca.OpWBTrigger:
		if c.wb != visca.WBOnePush {
			return nil, visca.ErrCodeNotExecutable
		}
	case visca.OpAEMode:
		c.ae = r.AE
	case visca.OpSettingReset, visca.OpSettingUp, visca.OpSettingDown, visca.OpSettingDirect:
		if !c.settingUsable(r.Setting) {
			return nil, visca.ErrCodeNotExecutable // the exposure / white balance mode sets it
		}
		c.applySetting(r)
	case visca.OpExpComp:
		c.expComp = r.OnOff
	case visca.OpBacklight:
		c.backlight = r.OnOff
	case visca.OpMirror:
		c.mirror = r.OnOff
	case visca.OpFlip:
		c.flip = r.OnOff
	case visca.OpPanTiltDrive:
		if r.PanSpeed < visca.MinPanSpeed || r.PanSpeed > visca.MaxPanSpeed ||
			r.TiltSpeed < visca.MinTiltSpeed || r.TiltSpeed > visca.MaxTiltSpeed {
			return nil, visca.ErrCodeSyntax
		}
		c.panDir, c.tiltDir, c.panSpeed, c.tiltSpeed = r.PanDir, r.TiltDir, r.PanSpeed, r.TiltSpeed
	case visca.OpPanTiltAbs:
		c.panDir, c.tiltDir = visca.PanStop, visca.TiltStop
		c.pan = clamp(float64(r.Pan), PanMin, PanMax)
		c.tilt = clamp(float64(r.Tilt), TiltMin, TiltMax)
	case visca.OpPanTiltRel:
		c.panDir, c.tiltDir = visca.PanStop, visca.TiltStop
		c.pan = clamp(c.pan+float64(r.Pan), PanMin, PanMax)
		c.tilt = clamp(c.tilt+float64(r.Tilt), TiltMin, TiltMax)
	case visca.OpPanTiltHome, visca.OpPanTiltReset:
		c.panDir, c.tiltDir = visca.PanStop, visca.TiltStop
		c.pan, c.tilt = 0, 0
	case visca.OpPresetSet:
		c.presets[r.Preset] = preset{Pan: c.pan, Tilt: c.tilt, Zoom: c.zoom, Focus: c.focus, FocusMode: c.focusMode}
	case visca.OpPresetRecall:
		if p, ok := c.presets[r.Preset]; ok {
			c.stopAll()
			c.pan, c.tilt, c.zoom = p.Pan, p.Tilt, p.Zoom
			// Like real cameras, a preset brings back its focus mode, and in
			// manual its focus position; in auto, autofocus sets the position.
			c.focusMode = p.FocusMode
			if c.focusMode == visca.FocusManual {
				c.focus = p.Focus
			}
		}
	case visca.OpPresetReset:
		delete(c.presets, r.Preset)
	case visca.OpIFClear, visca.OpAddressSet:
		// nothing to change
	case visca.OpCancel:
		return nil, visca.ErrCodeNoSocket
	default:
		return nil, visca.ErrCodeSyntax
	}
	return nil, 0
}

func (c *Camera) inquire(r visca.Request) ([]byte, visca.ErrorCode) {
	switch r.Op {
	case visca.OpPowerInq:
		return []byte{byte(c.power)}, 0
	case visca.OpZoomPosInq:
		return nibbles(uint16(c.zoom), 4), 0
	case visca.OpFocusPosInq:
		return nibbles(uint16(c.focus), 4), 0
	case visca.OpFocusModeInq:
		return []byte{byte(c.focusMode)}, 0
	case visca.OpWBModeInq:
		return []byte{byte(c.wb)}, 0
	case visca.OpAEModeInq:
		return []byte{byte(c.ae)}, 0
	case visca.OpBacklightInq:
		return []byte{byte(c.backlight)}, 0
	case visca.OpMirrorInq:
		return []byte{byte(c.mirror)}, 0
	case visca.OpFlipInq:
		return []byte{byte(c.flip)}, 0
	case visca.OpSettingInq:
		return nibbles(uint16(c.settings[r.Setting]), 4), 0
	case visca.OpPanTiltPosInq:
		return append(nibbles(uint16(int16(c.pan)), 4), nibbles(uint16(int16(c.tilt)), 4)...), 0
	}
	return nil, visca.ErrCodeSyntax
}

// PresetInfo describes a stored preset.
type PresetInfo struct {
	N     int    `json:"n"`
	Pan   int16  `json:"pan"`
	Tilt  int16  `json:"tilt"`
	Zoom  uint16 `json:"zoom"`
	Focus uint16 `json:"focus"`
	// FocusMode is the focus mode the preset restores: auto or manual.
	FocusMode string `json:"focus_mode"`
}

// Snapshot is a JSON-friendly copy of the camera state.
type Snapshot struct {
	Name      string         `json:"name"`
	Power     string         `json:"power"`
	Zoom      uint16         `json:"zoom"`
	Focus     uint16         `json:"focus"`
	FocusMode string         `json:"focus_mode"`
	WBMode    string         `json:"wb_mode"`
	AEMode    string         `json:"ae_mode"`
	Settings  map[string]int `json:"settings"`
	ExpComp   bool           `json:"expcomp"`
	Backlight bool           `json:"backlight"`
	Mirror    bool           `json:"mirror"`
	Flip      bool           `json:"flip"`
	Pan       int16          `json:"pan"`
	Tilt      int16          `json:"tilt"`
	Moving    struct {
		Zoom    string `json:"zoom"`
		Focus   string `json:"focus"`
		PanTilt string `json:"pan_tilt"`
	} `json:"moving"`
	Presets []PresetInfo `json:"presets"`
	Limits  struct {
		ZoomMax  int `json:"zoom_max"`
		FocusMax int `json:"focus_max"`
		PanMin   int `json:"pan_min"`
		PanMax   int `json:"pan_max"`
		TiltMin  int `json:"tilt_min"`
		TiltMax  int `json:"tilt_max"`
	} `json:"limits"`
	Version uint64 `json:"version"`
}

// Snapshot returns the current state.
func (c *Camera) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Snapshot{
		Name: c.name, Power: c.power.String(),
		Zoom: uint16(c.zoom), Focus: uint16(c.focus),
		FocusMode: c.focusMode.String(), WBMode: c.wb.String(), AEMode: c.ae.String(),
		Settings: map[string]int{},
		ExpComp:  c.expComp == visca.On, Backlight: c.backlight == visca.On,
		Mirror: c.mirror == visca.On, Flip: c.flip == visca.On,
		Pan: int16(c.pan), Tilt: int16(c.tilt),
		Presets: []PresetInfo{},
		Version: c.version,
	}
	for k, v := range c.settings {
		s.Settings[k.String()] = int(v)
	}
	s.Moving.Zoom = c.zoomDrive.String()
	s.Moving.Focus = c.focusDrive.String()
	s.Moving.PanTilt = dirString(c.panDir, c.tiltDir)
	for n, p := range c.presets {
		s.Presets = append(s.Presets, PresetInfo{N: n, Pan: int16(p.Pan), Tilt: int16(p.Tilt), Zoom: uint16(p.Zoom), Focus: uint16(p.Focus),
			FocusMode: p.FocusMode.String()})
	}
	sort.Slice(s.Presets, func(i, j int) bool { return s.Presets[i].N < s.Presets[j].N })
	s.Limits.ZoomMax, s.Limits.FocusMax = ZoomMax, FocusMax
	s.Limits.PanMin, s.Limits.PanMax, s.Limits.TiltMin, s.Limits.TiltMax = PanMin, PanMax, TiltMin, TiltMax
	return s
}

func dirString(p visca.PanDir, t visca.TiltDir) string {
	for _, d := range visca.Directions {
		if dp, dt := d.Components(); dp == p && dt == t {
			return d.String()
		}
	}
	return "stop"
}
