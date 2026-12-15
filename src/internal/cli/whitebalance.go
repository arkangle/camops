package cli

import (
	"context"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newWBCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "wb", Short: "White balance"}

	mode := &cobra.Command{Use: "mode", Short: "White balance mode"}
	for _, m := range []visca.WBMode{visca.WBAuto, visca.WBIndoor, visca.WBOutdoor, visca.WBOnePush, visca.WBATW, visca.WBManual} {
		mode.AddCommand(g.leaf(m.String(), "Set white balance to "+m.String(), visca.WBModeCmd(m)))
	}
	mode.AddCommand(&cobra.Command{
		Use: "get", Short: "Show the white balance mode", Args: cobra.NoArgs,
		RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
			m, err := c.WBMode(ctx)
			return []field{{"wb_mode", m}}, err
		}),
	})

	c.AddCommand(
		mode,
		g.leaf("trigger", "Run one-push white balance (requires mode one-push)", visca.WBOnePushTrigger()),
		newSettingCmd(g, visca.SettingRGain, "Red gain (manual white balance)"),
		newSettingCmd(g, visca.SettingBGain, "Blue gain (manual white balance)"),
	)
	return c
}
