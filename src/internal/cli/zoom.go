package cli

import (
	"context"
	"time"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newZoomCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "zoom", Short: "Zoom control"}

	drive := func(use, short string, build func(int) visca.Command) *cobra.Command {
		var speed int
		var dur time.Duration
		sc := &cobra.Command{
			Use: use, Short: short, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return g.driveFor(cmd, build(speed), visca.ZoomStop(), dur)
			},
		}
		sc.Flags().IntVar(&speed, "speed", visca.StandardSpeed, "speed 0-7 (default: camera standard speed)")
		sc.Flags().DurationVar(&dur, "for", 0, "stop automatically after this duration")
		return sc
	}

	c.AddCommand(
		drive("tele", "Zoom in", visca.ZoomTele),
		drive("wide", "Zoom out", visca.ZoomWide),
		g.leaf("stop", "Stop zooming", visca.ZoomStop()),
		&cobra.Command{
			Use: "to <position>", Short: "Zoom to an absolute position (0-0x4000+)", Args: cobra.ExactArgs(1),
			RunE: g.send(func(args []string) (visca.Command, error) {
				v, err := parseUint("zoom position", args[0], 0xFFFF)
				return visca.ZoomDirect(uint16(v)), err
			}),
		},
		&cobra.Command{
			Use: "position", Short: "Show the zoom position", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				p, err := c.ZoomPosition(ctx)
				return []field{{"zoom", p}}, err
			}),
		},
	)
	return c
}
