// Package visca builds VISCA camera control messages and sends them over UDP,
// either wrapped in Sony's VISCA-over-IP header or as raw VISCA bytes.
package visca

import (
	"fmt"
	"strings"
)

// Framing selects how VISCA messages are carried over UDP.
type Framing int

const (
	// FramingIP wraps each message in Sony's 8-byte VISCA-over-IP header.
	FramingIP Framing = iota
	// FramingRaw sends bare VISCA bytes (PTZOptics and many compatible cameras).
	FramingRaw
)

// Default UDP ports for each framing.
const (
	DefaultPortIP  = 52381
	DefaultPortRaw = 1259
)

func (f Framing) String() string {
	switch f {
	case FramingIP:
		return "ip"
	case FramingRaw:
		return "raw"
	}
	return fmt.Sprintf("Framing(%d)", int(f))
}

// DefaultPort returns the conventional UDP port for the framing.
func (f Framing) DefaultPort() int {
	if f == FramingRaw {
		return DefaultPortRaw
	}
	return DefaultPortIP
}

// ParseFraming parses "ip" or "raw".
func ParseFraming(s string) (Framing, error) {
	switch strings.ToLower(s) {
	case "ip", "sony", "visca-over-ip":
		return FramingIP, nil
	case "raw":
		return FramingRaw, nil
	}
	return 0, fmt.Errorf("unknown framing %q (want ip or raw)", s)
}

// Power is the camera power state.
type Power byte

const (
	PowerOn  Power = 0x02
	PowerOff Power = 0x03 // standby
)

func (p Power) String() string {
	switch p {
	case PowerOn:
		return "on"
	case PowerOff:
		return "off"
	}
	return fmt.Sprintf("Power(0x%02X)", byte(p))
}

// OnOff is the generic VISCA on/off value used by many toggles
// (backlight, mirror, flip, exposure compensation, ...).
type OnOff byte

const (
	On  OnOff = 0x02
	Off OnOff = 0x03
)

func (o OnOff) String() string {
	switch o {
	case On:
		return "on"
	case Off:
		return "off"
	}
	return fmt.Sprintf("OnOff(0x%02X)", byte(o))
}

// ZoomDir is a zoom drive direction.
type ZoomDir byte

const (
	ZoomStopDir ZoomDir = 0x00
	ZoomTeleDir ZoomDir = 0x02
	ZoomWideDir ZoomDir = 0x03
)

func (d ZoomDir) String() string {
	switch d {
	case ZoomStopDir:
		return "stop"
	case ZoomTeleDir:
		return "tele"
	case ZoomWideDir:
		return "wide"
	}
	return fmt.Sprintf("ZoomDir(0x%02X)", byte(d))
}

// FocusDir is a focus drive direction.
type FocusDir byte

const (
	FocusStopDir FocusDir = 0x00
	FocusFarDir  FocusDir = 0x02
	FocusNearDir FocusDir = 0x03
)

func (d FocusDir) String() string {
	switch d {
	case FocusStopDir:
		return "stop"
	case FocusFarDir:
		return "far"
	case FocusNearDir:
		return "near"
	}
	return fmt.Sprintf("FocusDir(0x%02X)", byte(d))
}

// FocusMode selects auto/manual focus.
type FocusMode byte

const (
	FocusAuto   FocusMode = 0x02
	FocusManual FocusMode = 0x03
	FocusToggle FocusMode = 0x10 // command only: toggles auto/manual
)

func (m FocusMode) String() string {
	switch m {
	case FocusAuto:
		return "auto"
	case FocusManual:
		return "manual"
	case FocusToggle:
		return "toggle"
	}
	return fmt.Sprintf("FocusMode(0x%02X)", byte(m))
}

// WBMode is the white balance mode.
type WBMode byte

const (
	WBAuto    WBMode = 0x00
	WBIndoor  WBMode = 0x01
	WBOutdoor WBMode = 0x02
	WBOnePush WBMode = 0x03
	WBATW     WBMode = 0x04
	WBManual  WBMode = 0x05
)

func (m WBMode) String() string {
	switch m {
	case WBAuto:
		return "auto"
	case WBIndoor:
		return "indoor"
	case WBOutdoor:
		return "outdoor"
	case WBOnePush:
		return "one-push"
	case WBATW:
		return "atw"
	case WBManual:
		return "manual"
	}
	return fmt.Sprintf("WBMode(0x%02X)", byte(m))
}

// AEMode is the auto-exposure mode.
type AEMode byte

const (
	AEFullAuto        AEMode = 0x00
	AEManual          AEMode = 0x03
	AEShutterPriority AEMode = 0x0A
	AEIrisPriority    AEMode = 0x0B
	AEBright          AEMode = 0x0D
)

func (m AEMode) String() string {
	switch m {
	case AEFullAuto:
		return "auto"
	case AEManual:
		return "manual"
	case AEShutterPriority:
		return "shutter"
	case AEIrisPriority:
		return "iris"
	case AEBright:
		return "bright"
	}
	return fmt.Sprintf("AEMode(0x%02X)", byte(m))
}

// Setting identifies an adjustable image register that supports
// reset/up/down/direct commands and a value inquiry.
// The value is the register code used by reset/up/down; direct and
// inquiry use 0x40|code.
type Setting byte

const (
	SettingRGain   Setting = 0x03
	SettingBGain   Setting = 0x04
	SettingShutter Setting = 0x0A
	SettingIris    Setting = 0x0B
	SettingGain    Setting = 0x0C
	SettingBright  Setting = 0x0D
	SettingExpComp Setting = 0x0E
)

func (s Setting) String() string {
	switch s {
	case SettingRGain:
		return "rgain"
	case SettingBGain:
		return "bgain"
	case SettingShutter:
		return "shutter"
	case SettingIris:
		return "iris"
	case SettingGain:
		return "gain"
	case SettingBright:
		return "bright"
	case SettingExpComp:
		return "expcomp"
	}
	return fmt.Sprintf("Setting(0x%02X)", byte(s))
}

// PanDir is the pan component of a pan/tilt drive.
type PanDir byte

const (
	PanLeft  PanDir = 0x01
	PanRight PanDir = 0x02
	PanStop  PanDir = 0x03
)

func (d PanDir) String() string {
	switch d {
	case PanLeft:
		return "left"
	case PanRight:
		return "right"
	case PanStop:
		return "stop"
	}
	return fmt.Sprintf("PanDir(0x%02X)", byte(d))
}

// TiltDir is the tilt component of a pan/tilt drive.
type TiltDir byte

const (
	TiltUp   TiltDir = 0x01
	TiltDown TiltDir = 0x02
	TiltStop TiltDir = 0x03
)

func (d TiltDir) String() string {
	switch d {
	case TiltUp:
		return "up"
	case TiltDown:
		return "down"
	case TiltStop:
		return "stop"
	}
	return fmt.Sprintf("TiltDir(0x%02X)", byte(d))
}

// Direction is a combined pan/tilt drive direction.
type Direction int

const (
	DirStop Direction = iota
	DirUp
	DirDown
	DirLeft
	DirRight
	DirUpLeft
	DirUpRight
	DirDownLeft
	DirDownRight
)

// Directions lists every Direction, in declaration order.
var Directions = []Direction{DirStop, DirUp, DirDown, DirLeft, DirRight, DirUpLeft, DirUpRight, DirDownLeft, DirDownRight}

// Components returns the pan and tilt parts of the direction.
func (d Direction) Components() (PanDir, TiltDir) {
	switch d {
	case DirUp:
		return PanStop, TiltUp
	case DirDown:
		return PanStop, TiltDown
	case DirLeft:
		return PanLeft, TiltStop
	case DirRight:
		return PanRight, TiltStop
	case DirUpLeft:
		return PanLeft, TiltUp
	case DirUpRight:
		return PanRight, TiltUp
	case DirDownLeft:
		return PanLeft, TiltDown
	case DirDownRight:
		return PanRight, TiltDown
	}
	return PanStop, TiltStop
}

func (d Direction) String() string {
	switch d {
	case DirStop:
		return "stop"
	case DirUp:
		return "up"
	case DirDown:
		return "down"
	case DirLeft:
		return "left"
	case DirRight:
		return "right"
	case DirUpLeft:
		return "up-left"
	case DirUpRight:
		return "up-right"
	case DirDownLeft:
		return "down-left"
	case DirDownRight:
		return "down-right"
	}
	return fmt.Sprintf("Direction(%d)", int(d))
}

// PayloadType is the VISCA-over-IP header payload type.
type PayloadType uint16

const (
	PayloadCommand        PayloadType = 0x0100
	PayloadInquiry        PayloadType = 0x0110
	PayloadReply          PayloadType = 0x0111
	PayloadDeviceSetting  PayloadType = 0x0120
	PayloadControlCommand PayloadType = 0x0200
	PayloadControlReply   PayloadType = 0x0201
)

func (p PayloadType) String() string {
	switch p {
	case PayloadCommand:
		return "command"
	case PayloadInquiry:
		return "inquiry"
	case PayloadReply:
		return "reply"
	case PayloadDeviceSetting:
		return "device-setting"
	case PayloadControlCommand:
		return "control-command"
	case PayloadControlReply:
		return "control-reply"
	}
	return fmt.Sprintf("PayloadType(0x%04X)", uint16(p))
}

// ErrorCode is the error byte in a VISCA error reply (y0 6z ee FF).
type ErrorCode byte

const (
	ErrCodeMessageLength ErrorCode = 0x01
	ErrCodeSyntax        ErrorCode = 0x02
	ErrCodeBufferFull    ErrorCode = 0x03
	ErrCodeCanceled      ErrorCode = 0x04
	ErrCodeNoSocket      ErrorCode = 0x05
	ErrCodeNotExecutable ErrorCode = 0x41
)

func (e ErrorCode) String() string {
	switch e {
	case ErrCodeMessageLength:
		return "message length error"
	case ErrCodeSyntax:
		return "syntax error"
	case ErrCodeBufferFull:
		return "command buffer full"
	case ErrCodeCanceled:
		return "command canceled"
	case ErrCodeNoSocket:
		return "no socket"
	case ErrCodeNotExecutable:
		return "command not executable"
	}
	return fmt.Sprintf("error 0x%02X", byte(e))
}

// Ranges accepted by the command builders.
const (
	StandardSpeed = -1 // use the camera's standard (fixed) speed

	MaxZoomSpeed  = 7
	MaxFocusSpeed = 7
	MinPanSpeed   = 0x01
	MaxPanSpeed   = 0x18
	MinTiltSpeed  = 0x01
	MaxTiltSpeed  = 0x14
	MaxZoomPos    = 0x4000
	MaxPreset     = 0xFE
	MaxAddress    = 7
)
