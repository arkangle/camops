package cli

import (
	"strconv"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

func newPresetCmd(g *globalOpts) *cobra.Command {
	c := &cobra.Command{Use: "preset", Aliases: []string{"memory"}, Short: "Preset (memory) positions"}
	sub := func(use, short string, build func(int) visca.Command) *cobra.Command {
		return &cobra.Command{
			Use: use + " <n>", Short: short + " (0-" + strconv.Itoa(visca.MaxPreset) + ")", Args: cobra.ExactArgs(1),
			RunE: g.send(func(args []string) (visca.Command, error) {
				n, err := parseUint("preset", args[0], visca.MaxPreset)
				return build(int(n)), err
			}),
		}
	}
	c.AddCommand(
		sub("set", "Store the current position as a preset", visca.PresetSet),
		sub("recall", "Recall a preset", visca.PresetRecall),
		sub("reset", "Clear a preset", visca.PresetReset),
	)
	return c
}
