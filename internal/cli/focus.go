package cli

import (
	"context"
	"time"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newFocusCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "focus", Short: "Focus control"}

	drive := func(use, short string, build func(int) visca.Command) *cobra.Command {
		var speed int
		var dur time.Duration
		sc := &cobra.Command{
			Use: use, Short: short, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return g.driveFor(cmd, build(speed), visca.FocusStop(), dur)
			},
		}
		sc.Flags().IntVar(&speed, "speed", visca.StandardSpeed, "speed 0-7 (default: camera standard speed)")
		sc.Flags().DurationVar(&dur, "for", 0, "stop automatically after this duration")
		return sc
	}

	mode := &cobra.Command{Use: "mode", Short: "Focus mode"}
	mode.AddCommand(
		g.leaf("auto", "Auto focus", visca.FocusModeCmd(visca.FocusAuto)),
		g.leaf("manual", "Manual focus", visca.FocusModeCmd(visca.FocusManual)),
		g.leaf("toggle", "Toggle auto/manual focus", visca.FocusModeCmd(visca.FocusToggle)),
		&cobra.Command{
			Use: "get", Short: "Show the focus mode", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				m, err := c.FocusMode(ctx)
				return []field{{"focus_mode", m}}, err
			}),
		},
	)

	c.AddCommand(
		drive("far", "Focus further away", visca.FocusFar),
		drive("near", "Focus closer", visca.FocusNear),
		g.leaf("stop", "Stop focus drive", visca.FocusStop()),
		g.leaf("one-push", "Trigger one-push auto focus", visca.FocusOnePush()),
		g.leaf("infinity", "Focus to infinity", visca.FocusInfinity()),
		mode,
		&cobra.Command{
			Use: "to <position>", Short: "Focus to an absolute position", Args: cobra.ExactArgs(1),
			RunE: g.send(func(args []string) (visca.Command, error) {
				v, err := parseUint("focus position", args[0], 0xFFFF)
				return visca.FocusDirect(uint16(v)), err
			}),
		},
		&cobra.Command{
			Use: "position", Short: "Show the focus position", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				p, err := c.FocusPosition(ctx)
				return []field{{"focus", p}}, err
			}),
		},
	)
	return c
}
