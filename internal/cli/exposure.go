package cli

import (
	"context"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newExposureCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "exposure", Aliases: []string{"ae"}, Short: "Exposure control"}

	mode := &cobra.Command{Use: "mode", Short: "Auto-exposure mode"}
	for _, m := range []visca.AEMode{visca.AEFullAuto, visca.AEManual, visca.AEShutterPriority, visca.AEIrisPriority, visca.AEBright} {
		mode.AddCommand(g.leaf(m.String(), "Set exposure mode to "+m.String(), visca.AEModeCmd(m)))
	}
	mode.AddCommand(&cobra.Command{
		Use: "get", Short: "Show the exposure mode", Args: cobra.NoArgs,
		RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
			m, err := c.AEMode(ctx)
			return []field{{"ae_mode", m}}, err
		}),
	})

	expcomp := newSettingCmd(g, visca.SettingExpComp, "Exposure compensation")
	expcomp.AddCommand(
		g.leaf("on", "Enable exposure compensation", visca.ExpCompCmd(visca.On)),
		g.leaf("off", "Disable exposure compensation", visca.ExpCompCmd(visca.Off)),
	)

	c.AddCommand(
		mode,
		newSettingCmd(g, visca.SettingIris, "Iris (manual / iris priority)"),
		newSettingCmd(g, visca.SettingShutter, "Shutter speed (manual / shutter priority)"),
		newSettingCmd(g, visca.SettingGain, "Gain (manual)"),
		newSettingCmd(g, visca.SettingBright, "Brightness (bright mode)"),
		expcomp,
		newOnOffCmd(g, "backlight", "Backlight compensation", visca.BacklightCmd, (*visca.Client).Backlight),
	)
	return c
}
