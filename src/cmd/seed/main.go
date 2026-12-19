// Command seed loads data into the database.
//
//	seed local   register the local-dev cameras (the cam-1, cam-2 and cam-3
//	             emulators from docker-compose.yml) and save the emulated
//	             ATEM switcher (service atem), with the cameras on inputs 1-3
//
// Seeding is idempotent: a camera whose slug, or a switcher whose name,
// already exists is updated to match the seed.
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
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
)

// devCameras are the emulators in docker-compose.yml. Each answers on the
// VISCA address given by its CAMEMU_ADDR; the port is left unset so the
// framing default (52381 for VISCA-over-IP) applies.
// Camera i+1 feeds input i+1 of the emulated ATEM switcher (service atem).
var devCameras = []db.CreateCameraParams{
	{Slug: "cam-1", Name: "Virtual Camera 1", Host: "cam-1", Address: 1, Port: 52381},
	{Slug: "cam-2", Name: "Virtual Camera 2", Host: "cam-2", Address: 2, Port: 52381},
	{Slug: "cam-3", Name: "Virtual Camera 3", Host: "cam-3", Address: 3, Port: 52381},
}

// devAtem is the emulated switcher in docker-compose.yml.
var devAtem = db.CreateAtemSwitcherParams{Name: "Emulator", Host: "atem", Port: 9910}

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
		var cams []db.Camera
		for _, c := range devCameras {
			c.Framing = "ip"
			c.TimeoutMs = 2000
			c.Description = "Local dev emulator (docker compose service " + c.Host + ")"
			cam, err := seedCamera(ctx, q, c)
			if err != nil {
				return err
			}
			cams = append(cams, cam)
		}
		return seedSwitcher(ctx, q, devAtem, cams)
	})
}

func seedCamera(ctx context.Context, q *db.Queries, c db.CreateCameraParams) (db.Camera, error) {
	existing, err := q.GetCameraBySlug(ctx, c.Slug)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		cam, err := q.CreateCamera(ctx, c)
		if err != nil {
			return cam, fmt.Errorf("creating camera %q: %w", c.Slug, err)
		}
		fmt.Printf("Created camera %q (%s, address %d)\n", c.Slug, c.Host, c.Address)
		return cam, nil
	case err != nil:
		return existing, fmt.Errorf("looking up camera %q: %w", c.Slug, err)
	}
	cam, err := q.UpdateCamera(ctx, db.UpdateCameraParams{
		ID: existing.ID, Slug: c.Slug, Name: c.Name, Host: c.Host, Port: c.Port,
		Framing: c.Framing, Address: c.Address, TimeoutMs: c.TimeoutMs,
		Retries: c.Retries, Description: c.Description,
	})
	if err != nil {
		return cam, fmt.Errorf("updating camera %q: %w", c.Slug, err)
	}
	fmt.Printf("Updated camera %q (%s, address %d)\n", c.Slug, c.Host, c.Address)
	return cam, nil
}

// seedSwitcher saves the switcher (by name) and puts cams on inputs 1, 2, ...
func seedSwitcher(ctx context.Context, q *db.Queries, sw db.CreateAtemSwitcherParams, cams []db.Camera) error {
	rows, err := q.ListAtemSwitchers(ctx)
	if err != nil {
		return fmt.Errorf("listing ATEM switchers: %w", err)
	}
	var saved db.AtemSwitcher
	found := false
	for _, r := range rows {
		if r.Name == sw.Name {
			saved, found = r, true
		}
	}
	if found {
		saved, err = q.UpdateAtemSwitcher(ctx, db.UpdateAtemSwitcherParams{ID: saved.ID, Name: sw.Name, Host: sw.Host, Port: sw.Port})
	} else {
		saved, err = q.CreateAtemSwitcher(ctx, sw)
	}
	if err != nil {
		return fmt.Errorf("saving ATEM switcher %q: %w", sw.Name, err)
	}
	for i, cam := range cams {
		input := int32(i + 1)
		if err := q.ClearAtemSwitcherInput(ctx, db.ClearAtemSwitcherInputParams{
			SwitcherID: saved.ID, Input: input, CameraID: pgtype.Int8{Int64: cam.ID, Valid: true},
		}); err != nil {
			return err
		}
		if err := q.SetAtemSwitcherInput(ctx, db.SetAtemSwitcherInputParams{SwitcherID: saved.ID, Input: input, CameraID: cam.ID}); err != nil {
			return fmt.Errorf("putting %q on input %d: %w", cam.Slug, input, err)
		}
	}
	fmt.Printf("ATEM switcher %q: %s, cameras on inputs 1-%d\n", sw.Name, sw.Host, len(cams))
	return nil
}
