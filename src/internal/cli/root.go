// Package cli implements the camctl command line tool.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"time"

	"camera-control/internal/visca"

	"github.com/spf13/cobra"
)

type globalOpts struct {
	host     string
	port     int
	framing  string
	addr     uint8
	timeout  time.Duration
	retries  int
	resetSeq bool
	verbose  bool
	json     bool
}

// Execute runs the camctl root command.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := NewRootCmd().ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}

// NewRootCmd builds the camctl command tree.
func NewRootCmd() *cobra.Command {
	g := &globalOpts{}
	root := &cobra.Command{
		Use:          "camctl",
		Short:        "Control VISCA cameras over UDP",
		SilenceUsage: true,
	}
	f := root.PersistentFlags()
	f.StringVar(&g.host, "host", os.Getenv("CAMCTL_HOST"), "camera host or IP (env CAMCTL_HOST)")
	f.IntVar(&g.port, "port", 0, "UDP port (default 52381 for ip framing, 1259 for raw)")
	f.StringVar(&g.framing, "framing", "ip", "message framing: ip (Sony VISCA-over-IP) or raw")
	f.Uint8Var(&g.addr, "addr", 1, "VISCA camera address (1-7)")
	f.DurationVar(&g.timeout, "timeout", 2*time.Second, "reply timeout per attempt")
	f.IntVar(&g.retries, "retries", 0, "resends after a timeout")
	f.BoolVar(&g.resetSeq, "reset-seq", false, "reset the VISCA-over-IP sequence number before sending")
	f.BoolVarP(&g.verbose, "verbose", "v", false, "hex dump packets to stderr")
	f.BoolVar(&g.json, "json", false, "print inquiry results as JSON")

	root.AddCommand(
		newPowerCmd(g),
		newZoomCmd(g),
		newFocusCmd(g),
		newWBCmd(g),
		newExposureCmd(g),
		newPanTiltCmd(g),
		newPresetCmd(g),
		newImageCmd(g),
		newSystemCmd(g),
		newRawCmd(g),
	)
	return root
}

// withClient dials the camera, runs fn and closes the connection.
func (g *globalOpts) withClient(cmd *cobra.Command, fn func(ctx context.Context, c *visca.Client) error) error {
	if g.host == "" {
		return fmt.Errorf("--host is required (or set CAMCTL_HOST)")
	}
	framing, err := visca.ParseFraming(g.framing)
	if err != nil {
		return err
	}
	port := g.port
	if port == 0 {
		port = framing.DefaultPort()
	}
	opt := visca.Options{Framing: framing, Address: g.addr, Timeout: g.timeout, Retries: g.retries}
	if g.verbose {
		opt.Debug = cmd.ErrOrStderr()
	}
	c, err := visca.Dial(net.JoinHostPort(g.host, strconv.Itoa(port)), opt)
	if err != nil {
		return err
	}
	defer c.Close()

	ctx := cmd.Context()
	if g.resetSeq && framing == visca.FramingIP {
		if err := c.ResetSequence(ctx); err != nil {
			return err
		}
	}
	return fn(ctx, c)
}

// send returns a RunE that builds a command from the args and sends it.
func (g *globalOpts) send(build func(args []string) (visca.Command, error)) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		vc, err := build(args)
		if err != nil {
			return err
		}
		if err := vc.Err(); err != nil {
			return err
		}
		return g.withClient(cmd, func(ctx context.Context, c *visca.Client) error {
			return c.Do(ctx, vc)
		})
	}
}

// fixed adapts a constant command for send.
func fixed(c visca.Command) func([]string) (visca.Command, error) {
	return func([]string) (visca.Command, error) { return c, nil }
}

// leaf builds a simple subcommand that sends one command.
func (g *globalOpts) leaf(use, short string, c visca.Command) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: g.send(fixed(c))}
}

type field struct {
	key   string
	value any
}

// emit prints inquiry results as "key: value" lines or a JSON object.
func (g *globalOpts) emit(w io.Writer, fields ...field) error {
	if g.json {
		m := make(map[string]any, len(fields))
		for _, f := range fields {
			if s, ok := f.value.(fmt.Stringer); ok {
				m[f.key] = s.String()
			} else {
				m[f.key] = f.value
			}
		}
		return json.NewEncoder(w).Encode(m)
	}
	for _, f := range fields {
		fmt.Fprintf(w, "%s: %v\n", f.key, f.value)
	}
	return nil
}

// query returns a RunE that runs an inquiry and prints its fields.
func (g *globalOpts) query(fn func(ctx context.Context, c *visca.Client) ([]field, error)) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		return g.withClient(cmd, func(ctx context.Context, c *visca.Client) error {
			fs, err := fn(ctx, c)
			if err != nil {
				return err
			}
			return g.emit(cmd.OutOrStdout(), fs...)
		})
	}
}

// parseUint parses decimal or 0x-prefixed hex within [0, max].
func parseUint(name, s string, max uint64) (uint64, error) {
	v, err := strconv.ParseUint(s, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q", name, s)
	}
	if v > max {
		return 0, fmt.Errorf("%s %d out of range [0, %d]", name, v, max)
	}
	return v, nil
}

// parseInt16 parses a signed decimal or 0x-prefixed hex value.
func parseInt16(name, s string) (int16, error) {
	v, err := strconv.ParseInt(s, 0, 32)
	if err != nil || v < -32768 || v > 0xFFFF {
		return 0, fmt.Errorf("invalid %s %q", name, s)
	}
	return int16(uint16(v)), nil // allow 0x8000-0xFFFF as raw two's complement
}

// driveFor sends start, optionally waits d and sends stop.
func (g *globalOpts) driveFor(cmd *cobra.Command, start, stop visca.Command, d time.Duration) error {
	if err := start.Err(); err != nil {
		return err
	}
	return g.withClient(cmd, func(ctx context.Context, c *visca.Client) error {
		if err := c.Do(ctx, start); err != nil {
			return err
		}
		if d <= 0 {
			return nil
		}
		select {
		case <-time.After(d):
		case <-ctx.Done():
		}
		// Use a fresh context so the stop is sent even after Ctrl-C.
		return c.Do(context.WithoutCancel(ctx), stop)
	})
}
