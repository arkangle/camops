package atemcli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"camera-control/internal/atem"

	"github.com/spf13/cobra"
)

func newStatusCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show program, preview, transition and inputs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.withClient(cmd, func(_ context.Context, c *atem.Client) error {
				return g.printStatus(cmd.OutOrStdout(), c.State(), true)
			})
		},
	}
}

func newInputsCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "inputs",
		Short: "List the switcher's inputs: number, short name, name",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.withClient(cmd, func(_ context.Context, c *atem.Client) error {
				st := c.State()
				if g.json {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(st.Inputs)
				}
				printInputs(cmd.OutOrStdout(), st, "")
				return nil
			})
		},
	}
}

func newPreviewCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "preview <input>",
		Short: "Select the preview input",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.withClient(cmd, func(ctx context.Context, c *atem.Client) error {
				n, err := resolveInput(c.State(), args[0])
				if err != nil {
					return err
				}
				if err := c.SetPreview(ctx, n); err != nil {
					return err
				}
				st, err := g.waitFor(ctx, c, "the new preview", func(s atem.State) bool { return s.Preview == n })
				if err != nil {
					return err
				}
				return g.printStatus(cmd.OutOrStdout(), st, false)
			})
		},
	}
}

func newProgramCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "program <input>",
		Short: "Put an input on program (live) directly, without a transition",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.withClient(cmd, func(ctx context.Context, c *atem.Client) error {
				n, err := resolveInput(c.State(), args[0])
				if err != nil {
					return err
				}
				if err := c.SetProgram(ctx, n); err != nil {
					return err
				}
				st, err := g.waitFor(ctx, c, "the new program", func(s atem.State) bool { return s.Program == n })
				if err != nil {
					return err
				}
				return g.printStatus(cmd.OutOrStdout(), st, false)
			})
		},
	}
}

func newCutCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "cut",
		Short: "Cut: swap program and preview at once",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.withClient(cmd, func(ctx context.Context, c *atem.Client) error {
				before := c.State()
				if err := c.Cut(ctx); err != nil {
					return err
				}
				st, err := g.waitFor(ctx, c, "the cut", func(s atem.State) bool { return s.Program == before.Preview })
				if err != nil {
					return err
				}
				return g.printStatus(cmd.OutOrStdout(), st, false)
			})
		},
	}
}

func newAutoCmd(g *globalOpts) *cobra.Command {
	var wait bool
	c := &cobra.Command{
		Use:   "auto",
		Short: "Run the transition (mix by default) from preview to program",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.withClient(cmd, func(ctx context.Context, c *atem.Client) error {
				before := c.State()
				if err := c.Auto(ctx); err != nil {
					return err
				}
				started := func(s atem.State) bool { return s.InTransition || s.Program == before.Preview }
				st, err := g.waitFor(ctx, c, "the transition starting", started)
				if err != nil {
					return err
				}
				if wait {
					// Transitions can be long (up to 10s on an ATEM): allow for that on top of --timeout.
					wctx, cancel := context.WithTimeout(ctx, g.timeout+10*time.Second)
					defer cancel()
					if st, err = c.Wait(wctx, func(s atem.State) bool { return !s.InTransition }); err != nil {
						return fmt.Errorf("the transition did not finish")
					}
				}
				return g.printStatus(cmd.OutOrStdout(), st, false)
			})
		},
	}
	c.Flags().BoolVar(&wait, "wait", false, "wait for the transition to finish")
	return c
}

func newWatchCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "watch",
		Short: "Print program, preview and transition changes until interrupted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.withClient(cmd, func(ctx context.Context, c *atem.Client) error {
				w := cmd.OutOrStdout()
				var last atem.State
				first := true
				for {
					ch := c.Changed()
					st := c.State()
					if !st.Connected {
						return fmt.Errorf("lost the connection to the switcher")
					}
					if first || st.Program != last.Program || st.Preview != last.Preview ||
						st.InTransition != last.InTransition {
						if g.json {
							json.NewEncoder(w).Encode(statusJSON{st.Product, st.Program, st.Preview, st.InTransition, st.Position, st.MixRate, st.FrameRate, nil})
						} else {
							line := fmt.Sprintf("%s  program %s  preview %s", time.Now().Format("15:04:05.000"),
								inputName(st, st.Program), inputName(st, st.Preview))
							if st.InTransition {
								line += "  (transition)"
							}
							fmt.Fprintln(w, line)
						}
						first, last = false, st
					}
					select {
					case <-ch:
					case <-ctx.Done():
						return nil
					}
				}
			})
		},
	}
}

func newRateCmd(g *globalOpts) *cobra.Command {
	return &cobra.Command{
		Use:   "rate [frames]",
		Short: "Show or set the Auto (mix) transition length in frames",
		Long: "With no argument, prints how many frames the mix transition (Auto) takes.\n" +
			"With one, sets it (1-250 frames; at 25 fps, 25 frames is one second).",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.withClient(cmd, func(ctx context.Context, c *atem.Client) error {
				st := c.State()
				if len(args) == 1 {
					n, err := strconv.Atoi(args[0])
					if err != nil || n < atem.MinMixRate || n > atem.MaxMixRate {
						return fmt.Errorf("rate must be %d-%d frames, got %q", atem.MinMixRate, atem.MaxMixRate, args[0])
					}
					if err := c.SetMixRate(ctx, n); err != nil {
						return err
					}
					if st, err = g.waitFor(ctx, c, "the new rate", func(s atem.State) bool { return s.MixRate == n }); err != nil {
						return err
					}
				}
				if g.json {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"mix_rate": st.MixRate, "frame_rate": st.FrameRate})
				}
				fmt.Fprintf(cmd.OutOrStdout(), "auto: %s\n", mixRate(st))
				return nil
			})
		},
	}
}
