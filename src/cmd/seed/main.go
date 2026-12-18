// Command seed loads data into the database.
//
//	seed local   register the local-dev cameras (the cam-1, cam-2 and cam-3
//	             emulators from docker-compose.yml, on ATEM inputs 1-3) and
//	             point camops at the emulated ATEM switcher (service atem)
//
// Seeding is idempotent: a camera whose slug already exists is updated to
// match the seed.
//
// Environment:
//
//	DATABASE_URL  Postgres URL; the literal DB_HOST in it is replaced by $DB_HOST
//	DB_HOST       database host substituted into DATABASE_URL
package main

import (
	"camera-control/internal/db"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
)

// devCameras are the emulators in docker-compose.yml. Each answers on the
// VISCA address given by its CAMEMU_ADDR; the port is left unset so the
// framing default (52381 for VISCA-over-IP) applies.
// They feed inputs 1-3 of the emulated ATEM switcher (service atem).
var devCameras = []db.CreateCameraParams{
	{Slug: "cam-1", Name: "Virtual Camera 1", Host: "cam-1", Address: 1, Port: 52381, AtemInput: ptr[int32](1)},
	{Slug: "cam-2", Name: "Virtual Camera 2", Host: "cam-2", Address: 2, Port: 52381, AtemInput: ptr[int32](2)},
	{Slug: "cam-3", Name: "Virtual Camera 3", Host: "cam-3", Address: 3, Port: 52381, AtemInput: ptr[int32](3)},
}

// devAtemHost is the emulated switcher in docker-compose.yml.
const devAtemHost = "atem"

func ptr[T any](v T) *T { return &v }

func main() {
	root := &cobra.Command{
		Use:               "seed",
		Short:             "Load data into the database",
		Args:              cobra.NoArgs,
		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE: func(cmd *cobra.Command, _ []string) error {
			_ = cmd.Help()
			return errors.New("specify what to seed, e.g. seed local")
		},
	}
	root.AddCommand(&cobra.Command{
		Use:   "local",
		Short: "Register the local-dev cameras (cam-1, cam-2, cam-3) and ATEM switcher (atem)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return seedLocal(cmd.Context())
		},
	})
	if err := root.ExecuteContext(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func seedLocal(ctx context.Context) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(ctx, strings.ReplaceAll(url, "DB_HOST", os.Getenv("DB_HOST")))
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		for _, c := range devCameras {
			c.Framing = "ip"
			c.TimeoutMs = 2000
			c.Description = "Local dev emulator (docker compose service " + c.Host + ")"
			if err := seedCamera(ctx, q, c); err != nil {
				return err
			}
		}
		if _, err := q.SetAtemSettings(ctx, db.SetAtemSettingsParams{Host: devAtemHost, Port: 9910}); err != nil {
			return fmt.Errorf("setting the ATEM switcher: %w", err)
		}
		fmt.Printf("ATEM switcher: %s\n", devAtemHost)
		return nil
	})
}

func seedCamera(ctx context.Context, q *db.Queries, c db.CreateCameraParams) error {
	existing, err := q.GetCameraBySlug(ctx, c.Slug)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := q.CreateCamera(ctx, c); err != nil {
			return fmt.Errorf("creating camera %q: %w", c.Slug, err)
		}
		fmt.Printf("Created camera %q (%s, address %d)\n", c.Slug, c.Host, c.Address)
	case err != nil:
		return fmt.Errorf("looking up camera %q: %w", c.Slug, err)
	default:
		if _, err := q.UpdateCamera(ctx, db.UpdateCameraParams{
			ID: existing.ID, Slug: c.Slug, Name: c.Name, Host: c.Host, Port: c.Port,
			Framing: c.Framing, Address: c.Address, TimeoutMs: c.TimeoutMs,
			Retries: c.Retries, Description: c.Description, AtemInput: c.AtemInput,
		}); err != nil {
			return fmt.Errorf("updating camera %q: %w", c.Slug, err)
		}
		fmt.Printf("Updated camera %q (%s, address %d)\n", c.Slug, c.Host, c.Address)
	}
	return nil
}
