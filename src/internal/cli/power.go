package cli

import (
	"context"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newPowerCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "power", Short: "Camera power"}
	c.AddCommand(
		g.leaf("on", "Power the camera on", visca.PowerCmd(visca.PowerOn)),
		g.leaf("off", "Put the camera in standby", visca.PowerCmd(visca.PowerOff)),
		&cobra.Command{
			Use: "status", Short: "Show power state", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				p, err := c.PowerStatus(ctx)
				return []field{{"power", p}}, err
			}),
		},
	)
	return c
}
