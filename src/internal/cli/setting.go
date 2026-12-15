package cli

import (
	"context"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

// newSettingCmd builds up/down/reset/set/get subcommands for an adjustable setting.
func newSettingCmd(g *globalOpts, s visca.Setting, short string) *cobra.Command {
	c := &cobra.Command{Use: s.String(), Short: short}
	c.AddCommand(
		g.leaf("up", "Increase "+s.String(), visca.SettingUp(s)),
		g.leaf("down", "Decrease "+s.String(), visca.SettingDown(s)),
		g.leaf("reset", "Reset "+s.String(), visca.SettingReset(s)),
		&cobra.Command{
			Use: "set <value>", Short: "Set " + s.String() + " to an absolute value (0-255)", Args: cobra.ExactArgs(1),
			RunE: g.send(func(args []string) (visca.Command, error) {
				v, err := parseUint(s.String(), args[0], 0xFF)
				return visca.SettingDirect(s, byte(v)), err
			}),
		},
		&cobra.Command{
			Use: "get", Short: "Show the current " + s.String() + " value", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				v, err := c.SettingValue(ctx, s)
				return []field{{s.String(), v}}, err
			}),
		},
	)
	return c
}

// newOnOffCmd builds on/off/get subcommands for a toggle.
func newOnOffCmd(g *globalOpts, use, short string, build func(visca.OnOff) visca.Command,
	get func(*visca.Client, context.Context) (visca.OnOff, error)) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short}
	c.AddCommand(
		g.leaf("on", "Enable "+use, build(visca.On)),
		g.leaf("off", "Disable "+use, build(visca.Off)),
	)
	if get != nil {
		c.AddCommand(&cobra.Command{
			Use: "get", Short: "Show " + use + " state", Args: cobra.NoArgs,
			RunE: g.query(func(ctx context.Context, c *visca.Client) ([]field, error) {
				v, err := get(c, ctx)
				return []field{{use, v}}, err
			}),
		})
	}
	return c
}
