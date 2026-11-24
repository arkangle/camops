package cli

import (
	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newImageCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "image", Short: "Image orientation"}
	c.AddCommand(
		newOnOffCmd(g, "mirror", "Left/right image reverse", visca.MirrorCmd, (*visca.Client).Mirror),
		newOnOffCmd(g, "flip", "Vertical image flip", visca.FlipCmd, (*visca.Client).Flip),
	)
	return c
}
