// Command camtui is camops' terminal edition: the web UI's control screens
// (cameras, camera control, broadcasts, the ATEM switcher) in a full-screen
// terminal app. It talks only to the camops REST API.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"camera-control/internal/apiclient"
	"camera-control/internal/tui"
)

func main() {
	def := os.Getenv("CAMOPS_API")
	if def == "" {
		def = "http://localhost:8090"
	}
	api := flag.String("api", def, "camops API server URL (env CAMOPS_API)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := tui.Run(ctx, apiclient.New(*api)); err != nil {
		fmt.Fprintln(os.Stderr, "camtui:", err)
		os.Exit(1)
	}
}
