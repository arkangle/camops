package visca

import (
	"strings"
	"testing"
)

func TestParseRequestRoundTrip(t *testing.T) {
	tests := []struct {
		cmd  Command
		op   Op
		want string
	}{
		{PowerCmd(PowerOn), OpPower, "power on"},
		{ZoomStop(), OpZoomDrive, "zoom stop"},
		{ZoomTele(3), OpZoomDrive, "zoom tele speed=3"},
		{ZoomWide(StandardSpeed), OpZoomDrive, "zoom wide speed=standard"},
		{ZoomDirect(0x1234), OpZoomDirect, "zoom to 4660 (0x1234)"},
		{FocusNear(5), OpFocusDrive, "focus near speed=5"},
		{FocusStop(), OpFocusDrive, "focus stop"},
		{FocusDirect(0x0100), OpFocusDirect, "focus to 256 (0x0100)"},
		{FocusModeCmd(FocusToggle), OpFocusMode, "focus mode toggle"},
		{FocusOnePush(), OpFocusOnePush, "focus one-push"},
		{FocusInfinity(), OpFocusInfinity, "focus infinity"},
		{WBModeCmd(WBATW), OpWBMode, "white balance mode atw"},
		{WBOnePushTrigger(), OpWBTrigger, "white balance one-push trigger"},
		{SettingUp(SettingIris), OpSettingUp, "iris up"},
		{SettingDown(SettingRGain), OpSettingDown, "rgain down"},
		{SettingReset(SettingExpComp), OpSettingReset, "expcomp reset"},
		{SettingDirect(SettingGain, 0x2A), OpSettingDirect, "gain set 42 (0x2A)"},
		{AEModeCmd(AEShutterPriority), OpAEMode, "exposure mode shutter"},
		{ExpCompCmd(On), OpExpComp, "exposure compensation on"},
		{BacklightCmd(Off), OpBacklight, "backlight off"},
		{MirrorCmd(On), OpMirror, "mirror on"},
		{FlipCmd(Off), OpFlip, "flip off"},
		{PanTiltMove(DirDownRight, 5, 6), OpPanTiltDrive, "pan/tilt down-right pan-speed=5 tilt-speed=6"},
		{PanTiltStop(), OpPanTiltDrive, "pan/tilt stop"},
		{PanTiltAbsolute(24, 20, -200, 100), OpPanTiltAbs, "pan/tilt move to pan=-200 tilt=100 pan-speed=24 tilt-speed=20"},
		{PanTiltRelative(1, 1, 5, -5), OpPanTiltRel, "pan/tilt move by pan=5 tilt=-5 pan-speed=1 tilt-speed=1"},
		{PanTiltHome(), OpPanTiltHome, "pan/tilt home"},
		{PanTiltReset(), OpPanTiltReset, "pan/tilt reset"},
		{PresetSet(7), OpPresetSet, "preset set 7"},
		{PresetRecall(254), OpPresetRecall, "preset recall 254"},
		{PresetReset(0), OpPresetReset, "preset reset 0"},
		{IFClear(), OpIFClear, "IF clear"},
		{AddressSet(), OpAddressSet, "address set"},
		{CommandCancel(1), OpCancel, "cancel socket 1"},
		{PowerInq(), OpPowerInq, "power?"},
		{ZoomPosInq(), OpZoomPosInq, "zoom position?"},
		{FocusPosInq(), OpFocusPosInq, "focus position?"},
		{FocusModeInq(), OpFocusModeInq, "focus mode?"},
		{WBModeInq(), OpWBModeInq, "white balance mode?"},
		{AEModeInq(), OpAEModeInq, "exposure mode?"},
		{BacklightInq(), OpBacklightInq, "backlight?"},
		{MirrorInq(), OpMirrorInq, "mirror?"},
		{FlipInq(), OpFlipInq, "flip?"},
		{SettingInq(SettingShutter), OpSettingInq, "shutter?"},
		{PanTiltPosInq(), OpPanTiltPosInq, "pan/tilt position?"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			b, err := tt.cmd.Bytes(2)
			if err != nil {
				t.Fatal(err)
			}
			r, err := ParseRequest(b)
			if err != nil {
				t.Fatal(err)
			}
			if r.Op != tt.op || r.String() != tt.want || r.Inquiry != tt.cmd.IsInquiry() {
				t.Errorf("got op=%v %q inquiry=%v", r.Op, r.String(), r.Inquiry)
			}
			if !r.Broadcast && r.Addr != 2 {
				t.Errorf("addr = %d", r.Addr)
			}
		})
	}
}

func TestParseRequestErrors(t *testing.T) {
	for _, msg := range [][]byte{
		{0x81, 0x01},                         // no terminator
		{0x91, 0x01, 0x04, 0x00, 0x02, 0xFF}, // reply header
		{0x81, 0x01, 0x04, 0x99, 0xFF},       // unknown register
		{0x81, 0x01, 0x04, 0x00, 0x05, 0xFF}, // bad power value
		{0x81, 0x01, 0x04, 0x07, 0x28, 0xFF}, // zoom speed 8
		{0x88, 0x01, 0x02, 0xFF},             // unknown broadcast
	} {
		if r, err := ParseRequest(msg); err == nil {
			t.Errorf("% X: expected error, got %v", msg, r)
		}
	}
	r, err := ParseRequest([]byte{0x83, 0x01, 0x04, 0x99, 0xFF})
	if err == nil || r.Addr != 3 {
		t.Errorf("address should survive decode error: %v %d", err, r.Addr)
	}
}

func TestDescribe(t *testing.T) {
	if got := DescribeReply([]byte{0x90, 0x41, 0xFF, 0x90, 0x51, 0xFF}); got != "ACK socket 1, completion" {
		t.Errorf("got %q", got)
	}
	if got := DescribeReply([]byte{0x90, 0x60, 0x02, 0xFF}); got != "error: syntax error" {
		t.Errorf("got %q", got)
	}
	msg, _ := ZoomTele(3).Bytes(1)
	if got := Describe(FramingIP, true, EncodeIP(PayloadCommand, 9, msg)); got != "[command seq=9] zoom tele speed=3" {
		t.Errorf("got %q", got)
	}
	if got := Describe(FramingIP, true, EncodeIP(PayloadControlCommand, 0, []byte{1})); !strings.Contains(got, "reset sequence") {
		t.Errorf("got %q", got)
	}
}
