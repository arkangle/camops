package visca

import (
	"fmt"
)

// Command is a VISCA message ready to be addressed and sent. Builders never
// fail directly: an invalid argument is carried in the Command and reported
// by Bytes (and therefore by Client.Do / Client.Inquire).
type Command struct {
	inquiry   bool
	broadcast bool   // header is 0x88 regardless of camera address
	raw       bool   // body is the complete message, header and terminator included
	body      []byte // bytes between header and 0xFF terminator
	err       error
}

func newCmd(b ...byte) Command { return Command{body: append([]byte{0x01}, b...)} }
func newInq(b ...byte) Command { return Command{inquiry: true, body: append([]byte{0x09}, b...)} }
func badCmd(err error) Command { return Command{err: err} }

// IsInquiry reports whether the command is an inquiry (expects data back).
func (c Command) IsInquiry() bool { return c.inquiry }

// Err returns the argument-validation error, if any.
func (c Command) Err() error { return c.err }

// Bytes returns the full VISCA message for a camera at addr (1-7),
// including header and 0xFF terminator.
func (c Command) Bytes(addr uint8) ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	if c.raw {
		return append([]byte(nil), c.body...), nil
	}
	header := byte(0x88)
	if !c.broadcast {
		if addr < 1 || addr > MaxAddress {
			return nil, rangeError("camera address", int(addr), 1, MaxAddress)
		}
		header = 0x80 | addr
	}
	out := make([]byte, 0, len(c.body)+2)
	out = append(out, header)
	out = append(out, c.body...)
	return append(out, 0xFF), nil
}

// Raw wraps a complete, caller-supplied VISCA message (header through 0xFF).
// Messages whose second byte is 0x09 are treated as inquiries.
func Raw(msg []byte) Command {
	if len(msg) < 3 || msg[0]&0x80 == 0 || msg[len(msg)-1] != 0xFF {
		return badCmd(fmt.Errorf("visca: raw message % X must start with 0x8n and end with 0xFF", msg))
	}
	return Command{raw: true, inquiry: msg[1] == 0x09, body: append([]byte(nil), msg...)}
}

// nibbles splits v into n 4-bit values, most significant first (0p 0q 0r 0s).
func nibbles(v uint16, n int) []byte {
	out := make([]byte, n)
	for i := n - 1; i >= 0; i-- {
		out[i] = byte(v & 0x0F)
		v >>= 4
	}
	return out
}

// fromNibbles is the inverse of nibbles.
func fromNibbles(b []byte) uint16 {
	var v uint16
	for _, x := range b {
		v = v<<4 | uint16(x&0x0F)
	}
	return v
}

// variableSpeed returns the drive byte for a tele/far (base 0x02) or
// wide/near (base 0x03) drive. speed == StandardSpeed selects the fixed-speed form.
func variableSpeed(name string, base byte, speed, max int) (byte, error) {
	if speed == StandardSpeed {
		return base, nil
	}
	if speed < 0 || speed > max {
		return 0, rangeError(name, speed, 0, max)
	}
	return base<<4 | byte(speed), nil
}

// ---- Power ----

// PowerCmd turns the camera on or puts it in standby.
func PowerCmd(p Power) Command {
	if p != PowerOn && p != PowerOff {
		return badCmd(fmt.Errorf("visca: invalid power value %s", p))
	}
	return newCmd(0x04, 0x00, byte(p))
}

// ---- Zoom ----

// ZoomStop stops a zoom drive.
func ZoomStop() Command { return newCmd(0x04, 0x07, 0x00) }

// ZoomTele zooms in. speed is 0-7, or StandardSpeed.
func ZoomTele(speed int) Command {
	b, err := variableSpeed("zoom speed", 0x02, speed, MaxZoomSpeed)
	if err != nil {
		return badCmd(err)
	}
	return newCmd(0x04, 0x07, b)
}

// ZoomWide zooms out. speed is 0-7, or StandardSpeed.
func ZoomWide(speed int) Command {
	b, err := variableSpeed("zoom speed", 0x03, speed, MaxZoomSpeed)
	if err != nil {
		return badCmd(err)
	}
	return newCmd(0x04, 0x07, b)
}

// Zoom drives the zoom in the given direction.
func Zoom(d ZoomDir, speed int) Command {
	switch d {
	case ZoomStopDir:
		return ZoomStop()
	case ZoomTeleDir:
		return ZoomTele(speed)
	case ZoomWideDir:
		return ZoomWide(speed)
	}
	return badCmd(fmt.Errorf("visca: invalid zoom direction %s", d))
}

// ZoomDirect moves the zoom to an absolute position (0x0000 wide - 0x4000 tele;
// some cameras accept higher values for digital zoom).
func ZoomDirect(pos uint16) Command {
	return newCmd(append([]byte{0x04, 0x47}, nibbles(pos, 4)...)...)
}

// ---- Focus ----

// FocusStop stops a focus drive.
func FocusStop() Command { return newCmd(0x04, 0x08, 0x00) }

// FocusFar focuses further away. speed is 0-7, or StandardSpeed.
func FocusFar(speed int) Command {
	b, err := variableSpeed("focus speed", 0x02, speed, MaxFocusSpeed)
	if err != nil {
		return badCmd(err)
	}
	return newCmd(0x04, 0x08, b)
}

// FocusNear focuses closer. speed is 0-7, or StandardSpeed.
func FocusNear(speed int) Command {
	b, err := variableSpeed("focus speed", 0x03, speed, MaxFocusSpeed)
	if err != nil {
		return badCmd(err)
	}
	return newCmd(0x04, 0x08, b)
}

// Focus drives the focus in the given direction.
func Focus(d FocusDir, speed int) Command {
	switch d {
	case FocusStopDir:
		return FocusStop()
	case FocusFarDir:
		return FocusFar(speed)
	case FocusNearDir:
		return FocusNear(speed)
	}
	return badCmd(fmt.Errorf("visca: invalid focus direction %s", d))
}

// FocusDirect moves the focus to an absolute position.
func FocusDirect(pos uint16) Command {
	return newCmd(append([]byte{0x04, 0x48}, nibbles(pos, 4)...)...)
}

// FocusModeCmd selects auto, manual, or toggles the focus mode.
func FocusModeCmd(m FocusMode) Command {
	switch m {
	case FocusAuto, FocusManual, FocusToggle:
		return newCmd(0x04, 0x38, byte(m))
	}
	return badCmd(fmt.Errorf("visca: invalid focus mode %s", m))
}

// FocusOnePush triggers a one-push auto focus.
func FocusOnePush() Command { return newCmd(0x04, 0x18, 0x01) }

// FocusInfinity forces focus to infinity.
func FocusInfinity() Command { return newCmd(0x04, 0x18, 0x02) }

// ---- White balance ----

// WBModeCmd selects the white balance mode.
func WBModeCmd(m WBMode) Command {
	if m > WBManual {
		return badCmd(fmt.Errorf("visca: invalid white balance mode %s", m))
	}
	return newCmd(0x04, 0x35, byte(m))
}

// WBOnePushTrigger runs a one-push white balance calibration
// (camera must be in WBOnePush mode).
func WBOnePushTrigger() Command { return newCmd(0x04, 0x10, 0x05) }

// ---- Adjustable settings (gains, iris, shutter, ...) ----

func validSetting(s Setting) bool {
	switch s {
	case SettingRGain, SettingBGain, SettingShutter, SettingIris, SettingGain, SettingBright, SettingExpComp:
		return true
	}
	return false
}

func settingCmd(s Setting, op byte) Command {
	if !validSetting(s) {
		return badCmd(fmt.Errorf("visca: invalid setting %s", s))
	}
	return newCmd(0x04, byte(s), op)
}

// SettingReset resets the setting to its default.
func SettingReset(s Setting) Command { return settingCmd(s, 0x00) }

// SettingUp increments the setting by one step.
func SettingUp(s Setting) Command { return settingCmd(s, 0x02) }

// SettingDown decrements the setting by one step.
func SettingDown(s Setting) Command { return settingCmd(s, 0x03) }

// SettingDirect sets the setting to an absolute value (0x00-0xFF; the valid
// range depends on the setting and camera).
func SettingDirect(s Setting, v byte) Command {
	if !validSetting(s) {
		return badCmd(fmt.Errorf("visca: invalid setting %s", s))
	}
	return newCmd(0x04, 0x40|byte(s), 0x00, 0x00, v>>4, v&0x0F)
}

// ---- Exposure ----

// AEModeCmd selects the auto-exposure mode.
func AEModeCmd(m AEMode) Command {
	switch m {
	case AEFullAuto, AEManual, AEShutterPriority, AEIrisPriority, AEBright:
		return newCmd(0x04, 0x39, byte(m))
	}
	return badCmd(fmt.Errorf("visca: invalid AE mode %s", m))
}

func onOffCmd(name string, reg byte, v OnOff) Command {
	if v != On && v != Off {
		return badCmd(fmt.Errorf("visca: invalid %s value %s", name, v))
	}
	return newCmd(0x04, reg, byte(v))
}

// ExpCompCmd enables or disables exposure compensation.
func ExpCompCmd(v OnOff) Command { return onOffCmd("exposure compensation", 0x3E, v) }

// BacklightCmd enables or disables backlight compensation.
func BacklightCmd(v OnOff) Command { return onOffCmd("backlight", 0x33, v) }

// ---- Image ----

// MirrorCmd enables or disables left/right image reversal.
func MirrorCmd(v OnOff) Command { return onOffCmd("mirror", 0x61, v) }

// FlipCmd enables or disables vertical image flip.
func FlipCmd(v OnOff) Command { return onOffCmd("flip", 0x66, v) }

// ---- Pan / tilt ----

func checkPTSpeeds(panSpeed, tiltSpeed byte) error {
	if panSpeed < MinPanSpeed || panSpeed > MaxPanSpeed {
		return rangeError("pan speed", int(panSpeed), MinPanSpeed, MaxPanSpeed)
	}
	if tiltSpeed < MinTiltSpeed || tiltSpeed > MaxTiltSpeed {
		return rangeError("tilt speed", int(tiltSpeed), MinTiltSpeed, MaxTiltSpeed)
	}
	return nil
}

// PanTiltDrive starts (or stops) a continuous pan/tilt move.
func PanTiltDrive(panSpeed, tiltSpeed byte, p PanDir, t TiltDir) Command {
	if err := checkPTSpeeds(panSpeed, tiltSpeed); err != nil {
		return badCmd(err)
	}
	if p < PanLeft || p > PanStop || t < TiltUp || t > TiltStop {
		return badCmd(fmt.Errorf("visca: invalid pan/tilt direction %d/%d", p, t))
	}
	return newCmd(0x06, 0x01, panSpeed, tiltSpeed, byte(p), byte(t))
}

// PanTiltMove starts a continuous move in direction d (DirStop stops).
func PanTiltMove(d Direction, panSpeed, tiltSpeed byte) Command {
	p, t := d.Components()
	return PanTiltDrive(panSpeed, tiltSpeed, p, t)
}

// PanTiltStop stops pan/tilt motion.
func PanTiltStop() Command { return PanTiltDrive(MinPanSpeed, MinTiltSpeed, PanStop, TiltStop) }

func panTiltPosition(op byte, panSpeed, tiltSpeed byte, pan, tilt int16) Command {
	if err := checkPTSpeeds(panSpeed, tiltSpeed); err != nil {
		return badCmd(err)
	}
	b := []byte{0x06, op, panSpeed, tiltSpeed}
	b = append(b, nibbles(uint16(pan), 4)...)
	b = append(b, nibbles(uint16(tilt), 4)...)
	return newCmd(b...)
}

// PanTiltAbsolute moves to an absolute pan/tilt position. Positions are
// signed 16-bit values encoded as four nibbles each; the usable range is
// camera specific.
func PanTiltAbsolute(panSpeed, tiltSpeed byte, pan, tilt int16) Command {
	return panTiltPosition(0x02, panSpeed, tiltSpeed, pan, tilt)
}

// PanTiltRelative moves by a pan/tilt offset from the current position.
func PanTiltRelative(panSpeed, tiltSpeed byte, pan, tilt int16) Command {
	return panTiltPosition(0x03, panSpeed, tiltSpeed, pan, tilt)
}

// PanTiltHome returns the head to its home position.
func PanTiltHome() Command { return newCmd(0x06, 0x04) }

// PanTiltReset re-initialises (recalibrates) the pan/tilt head.
func PanTiltReset() Command { return newCmd(0x06, 0x05) }

// ---- Presets (memory) ----

func presetCmd(op byte, n int) Command {
	if n < 0 || n > MaxPreset {
		return badCmd(rangeError("preset", n, 0, MaxPreset))
	}
	return newCmd(0x04, 0x3F, op, byte(n))
}

// PresetReset clears preset n.
func PresetReset(n int) Command { return presetCmd(0x00, n) }

// PresetSet stores the current position/settings as preset n.
func PresetSet(n int) Command { return presetCmd(0x01, n) }

// PresetRecall recalls preset n.
func PresetRecall(n int) Command { return presetCmd(0x02, n) }

// ---- System ----

// IFClear clears the command buffers of all cameras (broadcast 88 01 00 01 FF).
func IFClear() Command {
	c := newCmd(0x00, 0x01)
	c.broadcast = true
	return c
}

// AddressSet asks cameras on the chain to assign themselves addresses
// (broadcast 88 30 01 FF).
func AddressSet() Command {
	return Command{broadcast: true, body: []byte{0x30, 0x01}}
}

// CommandCancel cancels the command executing in socket (1 or 2).
func CommandCancel(socket int) Command {
	if socket < 1 || socket > 2 {
		return badCmd(rangeError("socket", socket, 1, 2))
	}
	return Command{body: []byte{0x20 | byte(socket)}}
}
