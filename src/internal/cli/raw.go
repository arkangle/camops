package cli

import (
	"context"
	"fmt"
	"strings"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newRawCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "raw <hex bytes...>",
		Short: "Send a raw VISCA message, e.g. camctl raw 81 01 04 00 02 FF",
		Long: "Send a complete VISCA message (header through FF terminator). Bytes may be\n" +
			"space separated or concatenated. Messages with 0x09 as the second byte are\n" +
			"sent as inquiries. Any reply data is printed as hex.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			msg, err := visca.ParseHex(strings.Join(args, ""))
			if err != nil {
				return err
			}
			vc := visca.Raw(msg)
			if err := vc.Err(); err != nil {
				return err
			}
			return g.withClient(cmd, func(ctx context.Context, c *visca.Client) error {
				data, err := c.Inquire(ctx, vc)
				if err != nil {
					return err
				}
				if len(data) > 0 || vc.IsInquiry() {
					return g.emit(cmd.OutOrStdout(), field{"reply", fmt.Sprintf("% X", data)})
				}
				return nil
			})
		},
	}
}
