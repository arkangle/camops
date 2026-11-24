package cli

import (
	"context"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newSystemCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "system", Short: "Interface and protocol housekeeping"}
	c.AddCommand(
		g.leaf("if-clear", "Clear camera command buffers (broadcast)", visca.IFClear()),
		g.leaf("address-set", "Ask cameras to assign addresses (broadcast)", visca.AddressSet()),
		&cobra.Command{
			Use: "cancel <socket>", Short: "Cancel the command running in socket 1 or 2", Args: cobra.ExactArgs(1),
			RunE: g.send(func(args []string) (visca.Command, error) {
				n, err := parseUint("socket", args[0], 2)
				return visca.CommandCancel(int(n)), err
			}),
		},
		&cobra.Command{
			Use: "reset-seq", Short: "Reset the VISCA-over-IP sequence number (ip framing only)", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return g.withClient(cmd, func(ctx context.Context, c *visca.Client) error {
					return c.ResetSequence(ctx)
				})
			},
		},
	)
	return c
}
