package cli

import (
	"context"
	"time"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newPanTiltCmd(g *globalOpts) *cobra.Command {
	var panSpeed, tiltSpeed uint8
	c := &cobra.Command{Use: "pt", Aliases: []string{"pantilt"}, Short: "Pan/tilt control"}
	c.PersistentFlags().Uint8Var(&panSpeed, "pan-speed", 0x0C, "pan speed 1-24 (0x01-0x18)")
	c.PersistentFlags().Uint8Var(&tiltSpeed, "tilt-speed", 0x0A, "tilt speed 1-20 (0x01-0x14)")

	for _, d := range visca.Directions {
		if d == visca.DirStop {
			continue
		}
		var dur time.Duration
		sc := &cobra.Command{
			Use: d.String(), Short: "Move " + d.String(), Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return g.driveFor(cmd, visca.PanTiltMove(d, panSpeed, tiltSpeed), visca.PanTiltStop(), dur)
			},
		}
		sc.Flags().DurationVar(&dur, "for", 0, "stop automatically after this duration")
		c.AddCommand(sc)
	}

	position := func(use, short string, build func(ps, ts byte, pan, tilt int16) visca.Command) *cobra.Command {
		return &cobra.Command{
			Use:   use + " <pan> <tilt>",
			Short: short + " (use -- before negative values)",
			Args:  cobra.ExactArgs(2),
			RunE: g.send(func(args []string) (visca.Command, error) {
				pan, err := parseInt16("pan", args[0])
				if err != nil {
					return visca.Command{}, err
				}
				tilt, err := parseInt16("tilt", args[1])
				if err != nil {
					return visca.Command{}, err
				}
				return build(panSpeed, tiltSpeed, pan, tilt), nil
			}),
		}
	}

	c.AddCommand(
		g.leaf("stop", "Stop pan/tilt", visca.PanTiltStop()),
		g.leaf("home", "Move to home position", visca.PanTiltHome()),
		g.leaf("reset", "Recalibrate pan/tilt", visca.PanTiltReset()),
		position("abs", "Move to an absolute pan/tilt position", visca.PanTiltAbsolute),
		position("rel", "Move relative to the current position", visca.PanTiltRelative),
		&cobra.Command{
			Use: "position", Short: "Show the pan/tilt position", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				p, t, err := c.PanTiltPosition(ctx)
				return []field{{"pan", p}, {"tilt", t}}, err
			}),
		},
	)
	return c
}
