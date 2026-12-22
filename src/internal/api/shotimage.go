package api

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"camera-control/internal/db"
	"camera-control/internal/visca"
)

// ShotImage is a shot's saved exposure and white balance. Recalling the shot
// sets them again after the move. Each value is only kept with the mode that
// uses it: iris with manual or iris priority, shutter with manual or shutter
// priority, gain with manual, bright with bright, expcomp with any mode but
// manual, rgain and bgain with manual white balance.
type ShotImage struct {
	AEMode  *string `json:"ae_mode,omitempty" enum:"auto,manual,shutter,iris,bright" doc:"Exposure mode; omit to leave exposure alone"`
	Iris    *int    `json:"iris,omitempty" minimum:"0" maximum:"255"`
	Shutter *int    `json:"shutter,omitempty" minimum:"0" maximum:"255"`
	Gain    *int    `json:"gain,omitempty" minimum:"0" maximum:"255"`
	Bright  *int    `json:"bright,omitempty" minimum:"0" maximum:"255"`
	ExpComp *int    `json:"expcomp,omitempty" minimum:"0" maximum:"255" doc:"Exposure compensation value (its on/off state isn't saved)"`
	WBMode  *string `json:"wb_mode,omitempty" enum:"auto,indoor,outdoor,one-push,atw,manual" doc:"White balance mode; omit to leave white balance alone"`
	RGain   *int    `json:"rgain,omitempty" minimum:"0" maximum:"255"`
	BGain   *int    `json:"bgain,omitempty" minimum:"0" maximum:"255"`
}

// imageSetting is one value of a ShotImage, and the modes it is kept with.
type imageSetting struct {
	setting visca.Setting
	field   func(*ShotImage) **int
	usable  func(ae visca.AEMode, wb visca.WBMode) bool
}

var imageSettings = []imageSetting{
	{visca.SettingIris, func(i *ShotImage) **int { return &i.Iris },
		func(ae visca.AEMode, _ visca.WBMode) bool { return ae == visca.AEManual || ae == visca.AEIrisPriority }},
	{visca.SettingShutter, func(i *ShotImage) **int { return &i.Shutter },
		func(ae visca.AEMode, _ visca.WBMode) bool {
			return ae == visca.AEManual || ae == visca.AEShutterPriority
		}},
	{visca.SettingGain, func(i *ShotImage) **int { return &i.Gain },
		func(ae visca.AEMode, _ visca.WBMode) bool { return ae == visca.AEManual }},
	{visca.SettingBright, func(i *ShotImage) **int { return &i.Bright },
		func(ae visca.AEMode, _ visca.WBMode) bool { return ae == visca.AEBright }},
	{visca.SettingExpComp, func(i *ShotImage) **int { return &i.ExpComp },
		func(ae visca.AEMode, _ visca.WBMode) bool { return ae != visca.AEManual }},
	{visca.SettingRGain, func(i *ShotImage) **int { return &i.RGain },
		func(_ visca.AEMode, wb visca.WBMode) bool { return wb == visca.WBManual }},
	{visca.SettingBGain, func(i *ShotImage) **int { return &i.BGain },
		func(_ visca.AEMode, wb visca.WBMode) bool { return wb == visca.WBManual }},
}

// noAE and noWB stand for "mode not saved": no value is usable with it.
const noAE, noWB = visca.AEMode(0xFF), visca.WBMode(0xFF)

// imageModes parses a ShotImage's modes (already checked by its enums).
func imageModes(img *ShotImage) (visca.AEMode, visca.WBMode) {
	ae, wb := noAE, noWB
	if img.AEMode != nil {
		if m, err := parseEnum(*img.AEMode, aeModes...); err == nil {
			ae = m
		}
	}
	if img.WBMode != nil {
		if m, err := parseEnum(*img.WBMode, wbModes...); err == nil {
			wb = m
		}
	}
	return ae, wb
}

// trimImage drops values whose mode isn't saved with them, and returns nil
// for an image with nothing left, so recall only sends what the camera takes.
func trimImage(img *ShotImage) *ShotImage {
	if img == nil {
		return nil
	}
	out := *img
	ae, wb := imageModes(&out)
	for _, s := range imageSettings {
		if f := s.field(&out); *f != nil && !s.usable(ae, wb) {
			*f = nil
		}
	}
	if out.AEMode == nil && out.WBMode == nil {
		return nil
	}
	return &out
}

// readShotImage reads a camera's exposure and white balance. A part the
// camera won't report (a VISCA error) is left out; nil if neither mode is.
func readShotImage(ctx context.Context, c *visca.Client) (*ShotImage, error) {
	var img ShotImage
	var ve *visca.Error
	ae, err := c.AEMode(ctx)
	if err == nil {
		m := ae.String()
		img.AEMode = &m
	} else if !errors.As(err, &ve) {
		return nil, err
	} else {
		ae = noAE
	}
	wb, err := c.WBMode(ctx)
	if err == nil {
		m := wb.String()
		img.WBMode = &m
	} else if !errors.As(err, &ve) {
		return nil, err
	} else {
		wb = noWB
	}
	for _, s := range imageSettings {
		if !s.usable(ae, wb) {
			continue
		}
		v, err := c.SettingValue(ctx, s.setting)
		if errors.As(err, &ve) {
			continue
		} else if err != nil {
			return nil, err
		}
		n := int(v)
		*s.field(&img) = &n
	}
	return trimImage(&img), nil
}

// imageCommands sets a saved image back: each mode first, then its values.
func imageCommands(img *ShotImage) []visca.Command {
	img = trimImage(img)
	if img == nil {
		return nil
	}
	ae, wb := imageModes(img)
	var cmds []visca.Command
	if ae != noAE {
		cmds = append(cmds, visca.AEModeCmd(ae))
	}
	if wb != noWB {
		cmds = append(cmds, visca.WBModeCmd(wb))
	}
	for _, s := range imageSettings {
		if v := *s.field(img); v != nil {
			cmds = append(cmds, visca.SettingDirect(s.setting, byte(*v)))
		}
	}
	return cmds
}

func int2(p *int) pgtype.Int2 {
	if p == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(*p), Valid: true}
}

func fromInt2(v pgtype.Int2) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int16)
	return &n
}

func fromText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// shotImageRow is a ShotImage as database columns.
func shotImageRow(img *ShotImage) db.SetShotImageParams {
	if img == nil {
		return db.SetShotImageParams{}
	}
	return db.SetShotImageParams{AeMode: toText(img.AEMode), Iris: int2(img.Iris), Shutter: int2(img.Shutter),
		Gain: int2(img.Gain), Bright: int2(img.Bright), Expcomp: int2(img.ExpComp), WbMode: toText(img.WBMode),
		Rgain: int2(img.RGain), Bgain: int2(img.BGain)}
}

// rowShotImage reads a shot row's image columns; nil when no mode is saved.
func rowShotImage(r db.ListBroadcastShotsRow) *ShotImage {
	return trimImage(&ShotImage{AEMode: fromText(r.AeMode), Iris: fromInt2(r.Iris), Shutter: fromInt2(r.Shutter),
		Gain: fromInt2(r.Gain), Bright: fromInt2(r.Bright), ExpComp: fromInt2(r.Expcomp), WBMode: fromText(r.WbMode),
		RGain: fromInt2(r.Rgain), BGain: fromInt2(r.Bgain)})
}
