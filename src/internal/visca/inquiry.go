package visca

import "fmt"

// Inquiry builders. Each returns a Command whose completion reply carries
// data; parse that data (the bytes between "y0 50" and 0xFF) with the
// matching Parse* function, or use the typed Client methods.

func PowerInq() Command      { return newInq(0x04, 0x00) }
func ZoomPosInq() Command    { return newInq(0x04, 0x47) }
func FocusPosInq() Command   { return newInq(0x04, 0x48) }
func FocusModeInq() Command  { return newInq(0x04, 0x38) }
func WBModeInq() Command     { return newInq(0x04, 0x35) }
func AEModeInq() Command     { return newInq(0x04, 0x39) }
func BacklightInq() Command  { return newInq(0x04, 0x33) }
func MirrorInq() Command     { return newInq(0x04, 0x61) }
func FlipInq() Command       { return newInq(0x04, 0x66) }
func PanTiltPosInq() Command { return newInq(0x06, 0x12) }
func SettingInq(s Setting) Command {
	if !validSetting(s) {
		return badCmd(fmt.Errorf("visca: invalid setting %s", s))
	}
	return newInq(0x04, 0x40|byte(s))
}

func wantLen(name string, data []byte, n int) error {
	if len(data) != n {
		return fmt.Errorf("visca: %s reply has %d data bytes, want %d (% X)", name, len(data), n, data)
	}
	return nil
}

// ParsePower parses a PowerInq reply.
func ParsePower(data []byte) (Power, error) {
	if err := wantLen("power", data, 1); err != nil {
		return 0, err
	}
	return Power(data[0]), nil
}

// ParseOnOff parses an on/off inquiry reply (backlight, mirror, flip).
func ParseOnOff(data []byte) (OnOff, error) {
	if err := wantLen("on/off", data, 1); err != nil {
		return 0, err
	}
	return OnOff(data[0]), nil
}

// ParsePosition parses a 4-nibble position reply (zoom, focus).
func ParsePosition(data []byte) (uint16, error) {
	if err := wantLen("position", data, 4); err != nil {
		return 0, err
	}
	return fromNibbles(data), nil
}

// ParseFocusMode parses a FocusModeInq reply.
func ParseFocusMode(data []byte) (FocusMode, error) {
	if err := wantLen("focus mode", data, 1); err != nil {
		return 0, err
	}
	return FocusMode(data[0]), nil
}

// ParseWBMode parses a WBModeInq reply.
func ParseWBMode(data []byte) (WBMode, error) {
	if err := wantLen("white balance mode", data, 1); err != nil {
		return 0, err
	}
	return WBMode(data[0]), nil
}

// ParseAEMode parses an AEModeInq reply.
func ParseAEMode(data []byte) (AEMode, error) {
	if err := wantLen("AE mode", data, 1); err != nil {
		return 0, err
	}
	return AEMode(data[0]), nil
}

// ParseSetting parses a SettingInq reply (00 00 0p 0q).
func ParseSetting(data []byte) (byte, error) {
	if err := wantLen("setting", data, 4); err != nil {
		return 0, err
	}
	return byte(fromNibbles(data)), nil
}

// ParsePanTiltPos parses a PanTiltPosInq reply (four pan + four tilt nibbles).
func ParsePanTiltPos(data []byte) (pan, tilt int16, err error) {
	if err := wantLen("pan/tilt position", data, 8); err != nil {
		return 0, 0, err
	}
	return int16(fromNibbles(data[:4])), int16(fromNibbles(data[4:])), nil
}
