// Package atemcli implements the atemctl command line tool.
package atemcli

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"camera-control/internal/atem"

	"github.com/spf13/cobra"
)

type globalOpts struct {
	host    string
	port    int
	timeout time.Duration
	verbose bool
	json    bool
}

// Execute runs the atemctl root command.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := NewRootCmd().ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}

// NewRootCmd builds the atemctl command tree.
func NewRootCmd() *cobra.Command {
	g := &globalOpts{}
	root := &cobra.Command{
		Use:          "atemctl",
		Short:        "Control an ATEM switcher's program and preview",
		SilenceUsage: true,
		Long: "Controls an ATEM switcher over its UDP control protocol (port 9910).\n\n" +
			"An <input> is an input number (0 = Black, 1-4 = HDMI on an ATEM Mini, 1000 = Bars)\n" +
			"or an input's short or long name, case-insensitive.",
	}
	f := root.PersistentFlags()
	f.StringVar(&g.host, "host", os.Getenv("ATEMCTL_HOST"), "switcher host or IP (env ATEMCTL_HOST)")
	f.IntVar(&g.port, "port", atem.DefaultPort, "UDP control port")
	f.DurationVar(&g.timeout, "timeout", 5*time.Second, "time allowed to connect, and for each acknowledgement")
	f.BoolVarP(&g.verbose, "verbose", "v", false, "hex dump packets to stderr")
	f.BoolVar(&g.json, "json", false, "print results as JSON")

	root.AddCommand(
		newStatusCmd(g),
		newInputsCmd(g),
		newPreviewCmd(g),
		newProgramCmd(g),
		newCutCmd(g),
		newAutoCmd(g),
		newRateCmd(g),
		newWatchCmd(g),
	)
	return root
}

// withClient connects, waits for the switcher's initial state, runs fn and
// disconnects.
func (g *globalOpts) withClient(cmd *cobra.Command, fn func(ctx context.Context, c *atem.Client) error) error {
	if g.host == "" {
		return fmt.Errorf("--host is required (or set ATEMCTL_HOST)")
	}
	opt := atem.Options{Timeout: g.timeout}
	if g.verbose {
		w := cmd.ErrOrStderr()
		opt.Trace = func(dir string, b []byte) {
			fmt.Fprintf(w, "%s %d bytes\n%s", dir, len(b), hex.Dump(b))
		}
	}
	c := atem.NewClient(net.JoinHostPort(g.host, strconv.Itoa(g.port)), opt)
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()

	rctx, rcancel := context.WithTimeout(ctx, g.timeout)
	defer rcancel()
	if err := c.Ready(rctx); err != nil {
		return fmt.Errorf("no session with the switcher at %s within %s", c.Addr(), g.timeout)
	}
	return fn(ctx, c)
}

// resolveInput maps a number or an input name to an input number.
func resolveInput(st atem.State, arg string) (int, error) {
	if n, err := strconv.Atoi(arg); err == nil {
		if _, ok := st.Input(n); !ok {
			return 0, fmt.Errorf("the switcher has no input %d (see atemctl inputs)", n)
		}
		return n, nil
	}
	for _, in := range st.Inputs {
		if strings.EqualFold(in.ShortName, arg) || strings.EqualFold(in.Name, arg) {
			return in.Number, nil
		}
	}
	return 0, fmt.Errorf("no input named %q (see atemctl inputs)", arg)
}

// waitFor waits up to the timeout for cond, after a command.
func (g *globalOpts) waitFor(ctx context.Context, c *atem.Client, what string, cond func(atem.State) bool) (atem.State, error) {
	wctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	st, err := c.Wait(wctx, cond)
	if err != nil {
		return st, fmt.Errorf("the switcher did not report %s", what)
	}
	return st, nil
}

func inputName(st atem.State, n int) string {
	if in, ok := st.Input(n); ok {
		return fmt.Sprintf("%d (%s)", n, in.Name)
	}
	return strconv.Itoa(n)
}

type statusJSON struct {
	Product      string       `json:"product"`
	Program      int          `json:"program"`
	Preview      int          `json:"preview"`
	InTransition bool         `json:"in_transition"`
	Position     int          `json:"position"`
	MixRate      int          `json:"mix_rate"`
	FrameRate    float64      `json:"frame_rate"`
	Inputs       []atem.Input `json:"inputs"`
}

// printStatus prints program/preview (and with inputs, the input list).
func (g *globalOpts) printStatus(w io.Writer, st atem.State, inputs bool) error {
	if g.json {
		return json.NewEncoder(w).Encode(statusJSON{st.Product, st.Program, st.Preview, st.InTransition, st.Position, st.MixRate, st.FrameRate, st.Inputs})
	}
	if st.Product != "" {
		fmt.Fprintf(w, "product: %s\n", st.Product)
	}
	fmt.Fprintf(w, "program: %s\n", inputName(st, st.Program))
	fmt.Fprintf(w, "preview: %s\n", inputName(st, st.Preview))
	if st.InTransition {
		fmt.Fprintf(w, "transition: %d%%\n", st.Position/100)
	}
	if inputs {
		fmt.Fprintf(w, "auto: %s\n", mixRate(st))
		fmt.Fprintln(w, "inputs:")
		printInputs(w, st, "  ")
	}
	return nil
}

// mixRate describes the mix transition length, e.g. "25 frames (1.00s)".
func mixRate(st atem.State) string {
	s := fmt.Sprintf("%d frames", st.MixRate)
	if st.FrameRate > 0 {
		s += fmt.Sprintf(" (%.2fs)", float64(st.MixRate)/st.FrameRate)
	}
	return s
}

func printInputs(w io.Writer, st atem.State, indent string) {
	for _, in := range st.Inputs {
		tag := ""
		switch in.Number {
		case st.Program:
			tag = "  PGM"
		case st.Preview:
			tag = "  PVW"
		}
		fmt.Fprintf(w, "%s%5d  %-4s  %s%s\n", indent, in.Number, in.ShortName, in.Name, tag)
	}
}
