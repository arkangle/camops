package visca

import (
	"fmt"
	"strings"
)

// Op identifies a decoded VISCA operation.
type Op int

const (
	OpUnknown Op = iota
	OpPower
	OpZoomDrive
	OpZoomDirect
	OpFocusDrive
	OpFocusDirect
	OpFocusMode
	OpFocusOnePush
	OpFocusInfinity
	OpWBMode
	OpWBTrigger
	OpSettingReset
	OpSettingUp
	OpSettingDown
	OpSettingDirect
	OpAEMode
	OpExpComp
	OpBacklight
	OpMirror
	OpFlip
	OpPanTiltDrive
	OpPanTiltAbs
	OpPanTiltRel
	OpPanTiltHome
	OpPanTiltReset
	OpPresetReset
	OpPresetSet
	OpPresetRecall
	OpIFClear
	OpAddressSet
	OpCancel

	OpPowerInq
	OpZoomPosInq
	OpFocusPosInq
	OpFocusModeInq
	OpWBModeInq
	OpAEModeInq
	OpBacklightInq
	OpMirrorInq
	OpFlipInq
	OpSettingInq
	OpPanTiltPosInq
)

var opNames = map[Op]string{
	OpUnknown:       "unknown",
	OpPower:         "power",
	OpZoomDrive:     "zoom",
	OpZoomDirect:    "zoom direct",
	OpFocusDrive:    "focus",
	OpFocusDirect:   "focus direct",
	OpFocusMode:     "focus mode",
	OpFocusOnePush:  "focus one-push",
	OpFocusInfinity: "focus infinity",
	OpWBMode:        "white balance mode",
	OpWBTrigger:     "white balance one-push trigger",
	OpSettingReset:  "reset",
	OpSettingUp:     "up",
	OpSettingDown:   "down",
	OpSettingDirect: "set",
	OpAEMode:        "exposure mode",
	OpExpComp:       "exposure compensation",
	OpBacklight:     "backlight",
	OpMirror:        "mirror",
	OpFlip:          "flip",
	OpPanTiltDrive:  "pan/tilt drive",
	OpPanTiltAbs:    "pan/tilt absolute",
	OpPanTiltRel:    "pan/tilt relative",
	OpPanTiltHome:   "pan/tilt home",
	OpPanTiltReset:  "pan/tilt reset",
	OpPresetReset:   "preset reset",
	OpPresetSet:     "preset set",
	OpPresetRecall:  "preset recall",
	OpIFClear:       "IF clear",
	OpAddressSet:    "address set",
	OpCancel:        "cancel",
	OpPowerInq:      "power?",
	OpZoomPosInq:    "zoom position?",
	OpFocusPosInq:   "focus position?",
	OpFocusModeInq:  "focus mode?",
	OpWBModeInq:     "white balance mode?",
	OpAEModeInq:     "exposure mode?",
	OpBacklightInq:  "backlight?",
	OpMirrorInq:     "mirror?",
	OpFlipInq:       "flip?",
	OpSettingInq:    "setting?",
	OpPanTiltPosInq: "pan/tilt position?",
}

func (o Op) String() string {
	if s, ok := opNames[o]; ok {
		return s
	}
	return fmt.Sprintf("Op(%d)", int(o))
}

// Request is a decoded VISCA message sent to a camera. Only the fields
// relevant to Op are set.
type Request struct {
	Addr      byte // 1-7; 8 for broadcast
	Broadcast bool
	Inquiry   bool
	Op        Op

	Speed     int // zoom/focus drive speed, StandardSpeed if fixed
	Zoom      ZoomDir
	Focus     FocusDir
	Pos       uint16 // zoom/focus direct
	PanSpeed  byte
	TiltSpeed byte
	PanDir    PanDir
	TiltDir   TiltDir
	Pan, Tilt int16
	Power     Power
	OnOff     OnOff
	FocusMode FocusMode
	WB        WBMode
	AE        AEMode
	Setting   Setting
	Value     byte // setting direct value
	Preset    int
	Socket    int
}

func speedString(s int) string {
	if s == StandardSpeed {
		return "standard"
	}
	return fmt.Sprint(s)
}

// String returns a human-readable description, e.g. "zoom tele speed=3".
func (r Request) String() string {
	switch r.Op {
	case OpPower:
		return "power " + r.Power.String()
	case OpZoomDrive:
		if r.Zoom == ZoomStopDir {
			return "zoom stop"
		}
		return fmt.Sprintf("zoom %s speed=%s", r.Zoom, speedString(r.Speed))
	case OpZoomDirect:
		return fmt.Sprintf("zoom to %d (0x%04X)", r.Pos, r.Pos)
	case OpFocusDrive:
		if r.Focus == FocusStopDir {
			return "focus stop"
		}
		return fmt.Sprintf("focus %s speed=%s", r.Focus, speedString(r.Speed))
	case OpFocusDirect:
		return fmt.Sprintf("focus to %d (0x%04X)", r.Pos, r.Pos)
	case OpFocusMode:
		return "focus mode " + r.FocusMode.String()
	case OpWBMode:
		return "white balance mode " + r.WB.String()
	case OpAEMode:
		return "exposure mode " + r.AE.String()
	case OpSettingReset, OpSettingUp, OpSettingDown:
		return fmt.Sprintf("%s %s", r.Setting, r.Op)
	case OpSettingDirect:
		return fmt.Sprintf("%s set %d (0x%02X)", r.Setting, r.Value, r.Value)
	case OpSettingInq:
		return r.Setting.String() + "?"
	case OpExpComp, OpBacklight, OpMirror, OpFlip:
		return fmt.Sprintf("%s %s", r.Op, r.OnOff)
	case OpPanTiltDrive:
		d := directionOf(r.PanDir, r.TiltDir)
		if d == DirStop {
			return "pan/tilt stop"
		}
		return fmt.Sprintf("pan/tilt %s pan-speed=%d tilt-speed=%d", d, r.PanSpeed, r.TiltSpeed)
	case OpPanTiltAbs, OpPanTiltRel:
		verb := "to"
		if r.Op == OpPanTiltRel {
			verb = "by"
		}
		return fmt.Sprintf("pan/tilt move %s pan=%d tilt=%d pan-speed=%d tilt-speed=%d", verb, r.Pan, r.Tilt, r.PanSpeed, r.TiltSpeed)
	case OpPresetReset, OpPresetSet, OpPresetRecall:
		return fmt.Sprintf("%s %d", r.Op, r.Preset)
	case OpCancel:
		return fmt.Sprintf("cancel socket %d", r.Socket)
	}
	return r.Op.String()
}

func directionOf(p PanDir, t TiltDir) Direction {
	for _, d := range Directions {
		if dp, dt := d.Components(); dp == p && dt == t {
			return d
		}
	}
	return DirStop
}

// ParseRequest decodes a single VISCA message (header through 0xFF). On
// error the returned Request still carries the address fields when the
// header was readable.
func ParseRequest(msg []byte) (Request, error) {
	var r Request
	if len(msg) < 3 || msg[len(msg)-1] != 0xFF {
		return r, fmt.Errorf("visca: malformed message % X", msg)
	}
	h := msg[0]
	switch {
	case h == 0x88:
		r.Broadcast, r.Addr = true, 8
	case h >= 0x81 && h <= 0x87:
		r.Addr = h & 0x0F
	default:
		return r, fmt.Errorf("visca: bad header byte 0x%02X", h)
	}
	body := msg[1 : len(msg)-1]
	err := r.decodeBody(body)
	if err != nil {
		r.Op = OpUnknown
	}
	return r, err
}

func (r *Request) decodeBody(b []byte) error {
	bad := func() error { return fmt.Errorf("visca: unknown command % X", b) }
	eq := func(want ...byte) bool {
		if len(b) != len(want) {
			return false
		}
		for i := range want {
			if b[i] != want[i] {
				return false
			}
		}
		return true
	}

	if r.Broadcast {
		switch {
		case eq(0x01, 0x00, 0x01):
			r.Op = OpIFClear
		case eq(0x30, 0x01):
			r.Op = OpAddressSet
		default:
			return bad()
		}
		return nil
	}
	if len(b) == 1 && b[0]&0xF0 == 0x20 {
		r.Op, r.Socket = OpCancel, int(b[0]&0x0F)
		return nil
	}
	if len(b) < 3 {
		return bad()
	}
	switch b[0] {
	case 0x01:
		return r.decodeCommand(b[1], b[2:], bad)
	case 0x09:
		r.Inquiry = true
		return r.decodeInquiry(b[1], b[2:], bad)
	}
	return bad()
}

func (r *Request) decodeCommand(cat byte, p []byte, bad func() error) error {
	n := len(p)
	switch cat {
	case 0x00:
		if n == 1 && p[0] == 0x01 {
			r.Op = OpIFClear
			return nil
		}
	case 0x06:
		switch {
		case p[0] == 0x01 && n == 5:
			r.Op, r.PanSpeed, r.TiltSpeed = OpPanTiltDrive, p[1], p[2]
			r.PanDir, r.TiltDir = PanDir(p[3]), TiltDir(p[4])
			if r.PanDir < PanLeft || r.PanDir > PanStop || r.TiltDir < TiltUp || r.TiltDir > TiltStop {
				return bad()
			}
			return nil
		case (p[0] == 0x02 || p[0] == 0x03) && n == 11:
			r.Op = OpPanTiltAbs
			if p[0] == 0x03 {
				r.Op = OpPanTiltRel
			}
			r.PanSpeed, r.TiltSpeed = p[1], p[2]
			r.Pan, r.Tilt = int16(fromNibbles(p[3:7])), int16(fromNibbles(p[7:11]))
			return nil
		case p[0] == 0x04 && n == 1:
			r.Op = OpPanTiltHome
			return nil
		case p[0] == 0x05 && n == 1:
			r.Op = OpPanTiltReset
			return nil
		}
	case 0x04:
		reg := p[0]
		switch {
		case n == 2:
			v := p[1]
			switch reg {
			case 0x00:
				r.Op, r.Power = OpPower, Power(v)
				return r.checkOnOff(v, bad)
			case 0x07, 0x08:
				return r.decodeDrive(reg, v, bad)
			case 0x38:
				r.Op, r.FocusMode = OpFocusMode, FocusMode(v)
				if v == 0x02 || v == 0x03 || v == 0x10 {
					return nil
				}
			case 0x18:
				switch v {
				case 0x01:
					r.Op = OpFocusOnePush
					return nil
				case 0x02:
					r.Op = OpFocusInfinity
					return nil
				}
			case 0x35:
				r.Op, r.WB = OpWBMode, WBMode(v)
				if v <= byte(WBManual) {
					return nil
				}
			case 0x10:
				if v == 0x05 {
					r.Op = OpWBTrigger
					return nil
				}
			case 0x39:
				r.Op, r.AE = OpAEMode, AEMode(v)
				if AEModeCmd(r.AE).Err() == nil {
					return nil
				}
			case 0x3E, 0x33, 0x61, 0x66:
				r.Op = map[byte]Op{0x3E: OpExpComp, 0x33: OpBacklight, 0x61: OpMirror, 0x66: OpFlip}[reg]
				r.OnOff = OnOff(v)
				return r.checkOnOff(v, bad)
			default:
				if validSetting(Setting(reg)) {
					r.Setting = Setting(reg)
					switch v {
					case 0x00:
						r.Op = OpSettingReset
						return nil
					case 0x02:
						r.Op = OpSettingUp
						return nil
					case 0x03:
						r.Op = OpSettingDown
						return nil
					}
				}
			}
		case n == 3 && reg == 0x3F && p[1] <= 0x02:
			r.Op = []Op{OpPresetReset, OpPresetSet, OpPresetRecall}[p[1]]
			r.Preset = int(p[2])
			return nil
		case n == 5 && (reg == 0x47 || reg == 0x48):
			r.Op, r.Pos = OpZoomDirect, fromNibbles(p[1:5])
			if reg == 0x48 {
				r.Op = OpFocusDirect
			}
			return nil
		case n == 5 && reg&0xF0 == 0x40 && validSetting(Setting(reg&0x0F)):
			r.Op, r.Setting, r.Value = OpSettingDirect, Setting(reg&0x0F), byte(fromNibbles(p[1:5]))
			return nil
		}
	}
	return bad()
}

func (r *Request) checkOnOff(v byte, bad func() error) error {
	if v == 0x02 || v == 0x03 {
		return nil
	}
	return bad()
}

func (r *Request) decodeDrive(reg, v byte, bad func() error) error {
	dir, speed := v, StandardSpeed
	if v&0xF0 != 0 {
		dir, speed = v>>4, int(v&0x0F)
		if speed > MaxZoomSpeed {
			return bad()
		}
	}
	if dir != 0x00 && dir != 0x02 && dir != 0x03 {
		return bad()
	}
	if dir == 0x00 && v != 0x00 {
		return bad()
	}
	r.Speed = speed
	if reg == 0x07 {
		r.Op, r.Zoom = OpZoomDrive, ZoomDir(dir)
	} else {
		r.Op, r.Focus = OpFocusDrive, FocusDir(dir)
	}
	return nil
}

func (r *Request) decodeInquiry(cat byte, p []byte, bad func() error) error {
	if len(p) != 1 {
		return bad()
	}
	switch cat {
	case 0x06:
		if p[0] == 0x12 {
			r.Op = OpPanTiltPosInq
			return nil
		}
	case 0x04:
		switch p[0] {
		case 0x00:
			r.Op = OpPowerInq
		case 0x47:
			r.Op = OpZoomPosInq
		case 0x48:
			r.Op = OpFocusPosInq
		case 0x38:
			r.Op = OpFocusModeInq
		case 0x35:
			r.Op = OpWBModeInq
		case 0x39:
			r.Op = OpAEModeInq
		case 0x33:
			r.Op = OpBacklightInq
		case 0x61:
			r.Op = OpMirrorInq
		case 0x66:
			r.Op = OpFlipInq
		default:
			if p[0]&0xF0 == 0x40 && validSetting(Setting(p[0]&0x0F)) {
				r.Op, r.Setting = OpSettingInq, Setting(p[0]&0x0F)
				return nil
			}
			return bad()
		}
		return nil
	}
	return bad()
}

// DescribeReply returns a short description of a buffer holding one or more
// VISCA reply messages, e.g. "ACK socket 1, completion".
func DescribeReply(b []byte) string {
	msgs := splitMessages(b)
	if len(msgs) == 0 {
		return fmt.Sprintf("unrecognised % X", b)
	}
	parts := make([]string, 0, len(msgs))
	for _, m := range msgs {
		kind, verr := classify(m)
		switch kind {
		case replyAck:
			parts = append(parts, fmt.Sprintf("ACK socket %d", m[1]&0x0F))
		case replyCompletion:
			switch {
			case m[0] == 0x88:
				parts = append(parts, fmt.Sprintf("broadcast reply % X", m))
			case len(m) > 3:
				parts = append(parts, fmt.Sprintf("completion data=% X", m[2:len(m)-1]))
			default:
				parts = append(parts, "completion")
			}
		case replyError:
			parts = append(parts, "error: "+verr.Code.String())
		default:
			parts = append(parts, fmt.Sprintf("unrecognised % X", m))
		}
	}
	return strings.Join(parts, ", ")
}
