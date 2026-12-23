package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"camops/internal/db"
	"camops/internal/visca"
)

// BroadcastSummary is a broadcast in the list.
type BroadcastSummary struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name" example:"Sunday service"`
	Description    string    `json:"description"`
	CameraCount    int       `json:"camera_count"`
	AtemSwitcherID int64     `json:"atem_switcher_id" doc:"The switcher the broadcast uses; 0 for none"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// BroadcastCamera is one of a broadcast's cameras, with the key that selects
// it on the broadcast page.
type BroadcastCamera struct {
	Camera
	Key *string `json:"key" doc:"Key that selects the camera: one character (lower case) or F1-F12; null for none" example:"1"`
}

// Broadcast is a broadcast with its cameras (in tile order) and buttons.
type Broadcast struct {
	ID           int64              `json:"id"`
	Name         string             `json:"name" example:"Sunday service"`
	Description  string             `json:"description"`
	AtemSwitcher *BroadcastSwitcher `json:"atem_switcher" doc:"The switcher the broadcast uses; null for none"`
	Cameras      []BroadcastCamera  `json:"cameras"`
	Buttons      []Button           `json:"buttons"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// BroadcastSwitcher names the switcher a broadcast uses.
type BroadcastSwitcher struct {
	ID   int64  `json:"id"`
	Name string `json:"name" example:"Main"`
}

// Button is a named shot list: recalling it moves every camera in its shots.
type Button struct {
	ID       int64  `json:"id"`
	Name     string `json:"name" example:"Wide"`
	Position int    `json:"position"`
	Shots    []Shot `json:"shots"`
}

// Shot is what one button does to one camera: recall a preset, or move to a
// stored pan/tilt/zoom (and optionally focus).
type Shot struct {
	Camera    string     `json:"camera" doc:"Camera slug" example:"cam-1"`
	Preset    *int       `json:"preset,omitempty" minimum:"0" maximum:"254" doc:"Recall this camera preset; omit to use the stored position"`
	Pan       *int       `json:"pan,omitempty" minimum:"-32768" maximum:"32767"`
	Tilt      *int       `json:"tilt,omitempty" minimum:"-32768" maximum:"32767"`
	Zoom      *int       `json:"zoom,omitempty" minimum:"0" maximum:"65535"`
	FocusMode *string    `json:"focus_mode,omitempty" enum:"auto,manual" doc:"Focus mode to set; omit to leave focus alone"`
	Focus     *int       `json:"focus,omitempty" minimum:"0" maximum:"65535" doc:"Focus position, used with manual focus"`
	Image     *ShotImage `json:"image,omitempty" doc:"Exposure and white balance to set after the move; omit to leave them alone. Storing the button fills it in."`
}

// BroadcastCreate is the body of POST /broadcasts.
type BroadcastCreate struct {
	Name           string            `json:"name" minLength:"1" maxLength:"200"`
	Description    string            `json:"description,omitempty" maxLength:"2000"`
	Cameras        []string          `json:"cameras,omitempty" doc:"Camera slugs, in tile order"`
	CameraKeys     map[string]string `json:"camera_keys,omitempty" doc:"Select key by camera slug: one character or F1-F12. Cameras left out have none."`
	AtemSwitcherID int64             `json:"atem_switcher_id,omitempty" minimum:"0" doc:"The switcher to use; 0 or omitted for none"`
}

// BroadcastPatch is the body of PATCH /broadcasts/{id}; omitted fields are kept.
type BroadcastPatch struct {
	Name           *string            `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Description    *string            `json:"description,omitempty" maxLength:"2000"`
	Cameras        *[]string          `json:"cameras,omitempty" doc:"Camera slugs, in tile order. Shots on cameras left out are deleted."`
	CameraKeys     *map[string]string `json:"camera_keys,omitempty" doc:"Select key by camera slug, replacing every key; cameras left out have none. Omit to keep each remaining camera's key."`
	AtemSwitcherID *int64             `json:"atem_switcher_id,omitempty" minimum:"0" doc:"The switcher to use; 0 for none"`
}

// ButtonBody is the body of POST and PATCH on buttons.
type ButtonBody struct {
	Name  string `json:"name" minLength:"1" maxLength:"100"`
	Shots []Shot `json:"shots" doc:"At most one shot per camera; every camera must be in the broadcast"`
}

// ShotResult reports one camera's outcome of a recall or store.
type ShotResult struct {
	Camera string  `json:"camera"`
	Error  string  `json:"error,omitempty"`
	Status *Status `json:"status,omitempty" doc:"On recall of a stored-position shot: the camera's tile state (pan, tilt, zoom, focus, exposure and white balance modes), read right after the move was acknowledged. Omitted for preset shots, whose move is still running, and if the read failed."`
}

// ButtonRun is the response of recall and store.
type ButtonRun struct {
	Button  Button       `json:"button"`
	Results []ShotResult `json:"results"`
}

// BroadcastInput is embedded in per-broadcast requests.
type BroadcastInput struct {
	ID int64 `path:"id" doc:"Broadcast id"`
}

// ButtonInput is embedded in per-button requests.
type ButtonInput struct {
	ID  int64 `path:"id" doc:"Broadcast id"`
	BID int64 `path:"bid" doc:"Button id"`
}

func ptrInt(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func ptrInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func toText(p *string) pgtype.Text {
	if p == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *p, Valid: true}
}

// switcherID checks a broadcast's switcher exists and maps 0 to none.
func switcherID(ctx context.Context, q *db.Queries, id int64) (pgtype.Int8, error) {
	if id == 0 {
		return pgtype.Int8{}, nil
	}
	if _, err := q.GetAtemSwitcher(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return pgtype.Int8{}, huma.Error422UnprocessableEntity(fmt.Sprintf("switcher %d not found", id))
	} else if err != nil {
		return pgtype.Int8{}, err
	}
	return pgtype.Int8{Int64: id, Valid: true}, nil
}

func toShot(r db.ListBroadcastShotsRow) Shot {
	sh := Shot{Camera: r.CameraSlug, Preset: ptrInt(r.Preset), Pan: ptrInt(r.Pan), Tilt: ptrInt(r.Tilt),
		Zoom: ptrInt(r.Zoom), Focus: ptrInt(r.Focus), Image: rowShotImage(r)}
	if r.FocusMode.Valid {
		m := r.FocusMode.String
		sh.FocusMode = &m
	}
	return sh
}

// getBroadcast loads a broadcast row, mapping a miss to 404.
func (s *Server) getBroadcast(ctx context.Context, q *db.Queries, id int64) (db.Broadcast, error) {
	b, err := q.GetBroadcast(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, huma.Error404NotFound(fmt.Sprintf("broadcast %d not found", id))
	}
	return b, err
}

// getButton loads a button of a broadcast, mapping a miss to 404.
func (s *Server) getButton(ctx context.Context, q *db.Queries, id, bid int64) (db.BroadcastButton, error) {
	b, err := q.GetBroadcastButton(ctx, db.GetBroadcastButtonParams{ID: bid, BroadcastID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return b, huma.Error404NotFound(fmt.Sprintf("button %d not found in broadcast %d", bid, id))
	}
	return b, err
}

// loadBroadcast assembles a broadcast with its cameras, buttons and shots.
func (s *Server) loadBroadcast(ctx context.Context, id int64) (Broadcast, error) {
	b, err := s.getBroadcast(ctx, s.q, id)
	if err != nil {
		return Broadcast{}, err
	}
	cams, err := s.q.ListBroadcastCameras(ctx, id)
	if err != nil {
		return Broadcast{}, err
	}
	buttons, err := s.q.ListBroadcastButtons(ctx, id)
	if err != nil {
		return Broadcast{}, err
	}
	shots, err := s.q.ListBroadcastShots(ctx, id)
	if err != nil {
		return Broadcast{}, err
	}
	out := Broadcast{ID: b.ID, Name: b.Name, Description: b.Description, CreatedAt: b.CreatedAt.Time,
		UpdatedAt: b.UpdatedAt.Time, Cameras: make([]BroadcastCamera, 0, len(cams)), Buttons: make([]Button, 0, len(buttons))}
	for _, c := range cams {
		bc := BroadcastCamera{Camera: toCamera(c.Camera)}
		if c.Key.Valid {
			bc.Key = &c.Key.String
		}
		out.Cameras = append(out.Cameras, bc)
	}
	if b.AtemSwitcherID.Valid {
		sw, err := s.q.GetAtemSwitcher(ctx, b.AtemSwitcherID.Int64)
		if err != nil {
			return Broadcast{}, err
		}
		out.AtemSwitcher = &BroadcastSwitcher{ID: sw.ID, Name: sw.Name}
	}
	byButton := map[int64][]Shot{}
	for _, r := range shots {
		byButton[r.ButtonID] = append(byButton[r.ButtonID], toShot(r))
	}
	for _, bt := range buttons {
		sh := byButton[bt.ID]
		if sh == nil {
			sh = []Shot{}
		}
		out.Buttons = append(out.Buttons, Button{ID: bt.ID, Name: bt.Name, Position: int(bt.Position), Shots: sh})
	}
	return out, nil
}

// loadButton returns one button of a loaded broadcast.
func (s *Server) loadButton(ctx context.Context, id, bid int64) (Button, error) {
	b, err := s.loadBroadcast(ctx, id)
	if err != nil {
		return Button{}, err
	}
	for _, bt := range b.Buttons {
		if bt.ID == bid {
			return bt, nil
		}
	}
	return Button{}, huma.Error404NotFound(fmt.Sprintf("button %d not found in broadcast %d", bid, id))
}

// inTx runs fn in a transaction.
func (s *Server) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return fn(s.q.WithTx(tx)) })
}

// setCameras replaces a broadcast's cameras (in order) with their select
// keys (slug -> key), and drops shots on cameras no longer in it.
func (s *Server) setCameras(ctx context.Context, q *db.Queries, id int64, slugs []string, keys map[string]string) error {
	keys, err := checkCameraKeys(slugs, keys)
	if err != nil {
		return err
	}
	if err := q.ClearBroadcastCameras(ctx, id); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, slug := range slugs {
		if seen[slug] {
			return huma.Error422UnprocessableEntity("camera " + slug + " is listed twice")
		}
		seen[slug] = true
		cam, err := q.GetCameraBySlug(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return huma.Error422UnprocessableEntity("camera " + slug + " not found")
		} else if err != nil {
			return err
		}
		k, has := keys[slug]
		if err := q.AddBroadcastCamera(ctx, db.AddBroadcastCameraParams{BroadcastID: id, CameraID: cam.ID, Position: int32(i),
			Key: pgtype.Text{String: k, Valid: has}}); err != nil {
			return err
		}
	}
	return q.DeleteShotsNotInBroadcast(ctx, id)
}

// setShots replaces a button's shots after validating them against the
// broadcast's cameras.
func (s *Server) setShots(ctx context.Context, q *db.Queries, broadcastID, buttonID int64, shots []Shot) error {
	cams, err := q.ListBroadcastCameras(ctx, broadcastID)
	if err != nil {
		return err
	}
	ids := map[string]int64{}
	for _, c := range cams {
		ids[c.Camera.Slug] = c.Camera.ID
	}
	if err := q.ClearButtonShots(ctx, buttonID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, sh := range shots {
		camID, ok := ids[sh.Camera]
		if !ok {
			return huma.Error422UnprocessableEntity("camera " + sh.Camera + " is not in this broadcast")
		}
		if seen[sh.Camera] {
			return huma.Error422UnprocessableEntity("camera " + sh.Camera + " has more than one shot")
		}
		seen[sh.Camera] = true
		if sh.Preset == nil && (sh.Pan == nil || sh.Tilt == nil || sh.Zoom == nil) {
			return huma.Error422UnprocessableEntity("shot for " + sh.Camera + " needs a preset, or pan, tilt and zoom")
		}
		img := shotImageRow(trimImage(sh.Image))
		if err := q.AddButtonShot(ctx, db.AddButtonShotParams{ButtonID: buttonID, CameraID: camID,
			Preset: ptrInt32(sh.Preset), Pan: ptrInt32(sh.Pan), Tilt: ptrInt32(sh.Tilt), Zoom: ptrInt32(sh.Zoom),
			FocusMode: toText(sh.FocusMode), Focus: ptrInt32(sh.Focus),
			AeMode: img.AeMode, Iris: img.Iris, Shutter: img.Shutter, Gain: img.Gain, Bright: img.Bright,
			Expcomp: img.Expcomp, WbMode: img.WbMode, Rgain: img.Rgain, Bgain: img.Bgain}); err != nil {
			return err
		}
	}
	return nil
}

// eachShot runs fn for every shot concurrently (one camera each) and collects
// the per-camera outcome.
func (s *Server) eachShot(ctx context.Context, shots []Shot, fn func(db.Camera, Shot, *ShotResult) error) []ShotResult {
	results := make([]ShotResult, len(shots))
	var wg sync.WaitGroup
	for i, sh := range shots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i].Camera = sh.Camera
			cam, err := s.camera(ctx, sh.Camera)
			if err == nil {
				err = fn(cam, sh, &results[i])
			}
			if err != nil {
				results[i].Error = httpError(err, "").Error()
			}
		}()
	}
	wg.Wait()
	return results
}

// recallShot moves one camera to a shot, then sets its saved exposure and
// white balance (if any). For a position shot it then reads the camera's tile
// state into res, so the page needn't read it again.
func (s *Server) recallShot(ctx context.Context, cam db.Camera, sh Shot, res *ShotResult) error {
	if sh.Preset != nil {
		if err := s.presetRecall(ctx, cam, *sh.Preset); err != nil {
			return err
		}
		return s.sendAll(ctx, cam, imageCommands(sh.Image))
	}
	cmds := []visca.Command{
		visca.PanTiltAbsolute(defaultPanSpeed, defaultTiltSpeed, int16(*sh.Pan), int16(*sh.Tilt)),
		visca.ZoomDirect(uint16(*sh.Zoom)),
	}
	if sh.FocusMode != nil {
		if *sh.FocusMode == visca.FocusManual.String() {
			cmds = append(cmds, visca.FocusModeCmd(visca.FocusManual))
			if sh.Focus != nil {
				cmds = append(cmds, visca.FocusDirect(uint16(*sh.Focus)))
			}
		} else {
			cmds = append(cmds, visca.FocusModeCmd(visca.FocusAuto))
		}
	}
	cmds = append(cmds, imageCommands(sh.Image)...)
	return s.pool.With(ctx, cam, func(c *visca.Client) error {
		if err := doAll(ctx, c, cmds); err != nil {
			return err
		}
		// The move is done; a failed read only leaves the status out.
		if st, err := readStatus(ctx, c, tileStatus...); err == nil {
			res.Status = &st
		}
		return nil
	})
}

// sendAll sends cmds to a camera in order, stopping at the first refusal.
func (s *Server) sendAll(ctx context.Context, cam db.Camera, cmds []visca.Command) error {
	if len(cmds) == 0 {
		return nil
	}
	return s.pool.With(ctx, cam, func(c *visca.Client) error { return doAll(ctx, c, cmds) })
}

func doAll(ctx context.Context, c *visca.Client, cmds []visca.Command) error {
	for _, cmd := range cmds {
		if err := c.Do(ctx, cmd); err != nil {
			return err
		}
	}
	return nil
}

// storeShotImage reads a camera's exposure and white balance into its shot.
func (s *Server) storeShotImage(ctx context.Context, buttonID int64, cam db.Camera) error {
	var img *ShotImage
	if err := s.pool.With(ctx, cam, func(c *visca.Client) (err error) { img, err = readShotImage(ctx, c); return err }); err != nil {
		return err
	}
	p := shotImageRow(img)
	p.ButtonID, p.CameraID = buttonID, cam.ID
	return s.q.SetShotImage(ctx, p)
}

// storeShot saves a camera's current state into a shot: a preset shot stores
// the camera preset; a position shot reads pan/tilt/zoom/focus into the
// button. Both then save the exposure and white balance.
func (s *Server) storeShot(ctx context.Context, buttonID int64, cam db.Camera, sh Shot) error {
	if sh.Preset != nil {
		if err := s.presetStore(ctx, cam, *sh.Preset); err != nil {
			return err
		}
		return s.storeShotImage(ctx, buttonID, cam)
	}
	var p db.SetShotPositionParams
	err := s.pool.With(ctx, cam, func(c *visca.Client) error {
		pan, tilt, err := c.PanTiltPosition(ctx)
		if err != nil {
			return err
		}
		zoom, err := c.ZoomPosition(ctx)
		if err != nil {
			return err
		}
		pn, tl, zm := int32(pan), int32(tilt), int32(zoom)
		p = db.SetShotPositionParams{ButtonID: buttonID, CameraID: cam.ID, Pan: &pn, Tilt: &tl, Zoom: &zm}
		// Focus is optional: a camera that won't report it leaves it unset.
		var ve *visca.Error
		mode, err := c.FocusMode(ctx)
		if errors.As(err, &ve) {
			return nil
		} else if err != nil {
			return err
		}
		p.FocusMode = pgtype.Text{String: mode.String(), Valid: true}
		if mode == visca.FocusManual {
			pos, err := c.FocusPosition(ctx)
			if err != nil && !errors.As(err, &ve) {
				return err
			}
			if err == nil {
				f := int32(pos)
				p.Focus = &f
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.q.SetShotPosition(ctx, p); err != nil {
		return err
	}
	return s.storeShotImage(ctx, buttonID, cam)
}

func (s *Server) registerBroadcasts(api huma.API) {
	reg := func(id, method, path, summary, desc string, errs ...int) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: Prefix + "/broadcasts" + path,
			Tags: []string{"Broadcasts"}, Summary: summary, Description: desc, Errors: errs}
	}
	type broadcastOutput struct{ Body Broadcast }
	type buttonOutput struct{ Body Button }
	nf, ue := http.StatusNotFound, http.StatusUnprocessableEntity

	huma.Register(api, reg("list-broadcasts", http.MethodGet, "", "List broadcasts", ""),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []BroadcastSummary }, error) {
			rows, err := s.q.ListBroadcasts(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]BroadcastSummary, 0, len(rows))
			for _, r := range rows {
				out = append(out, BroadcastSummary{ID: r.ID, Name: r.Name, Description: r.Description,
					CameraCount: int(r.CameraCount), AtemSwitcherID: r.AtemSwitcherID.Int64, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time})
			}
			return &struct{ Body []BroadcastSummary }{out}, nil
		})

	o := reg("create-broadcast", http.MethodPost, "", "Create a broadcast", "", ue)
	o.DefaultStatus = http.StatusCreated
	huma.Register(api, o, func(ctx context.Context, in *struct{ Body BroadcastCreate }) (*broadcastOutput, error) {
		var id int64
		err := s.inTx(ctx, func(q *db.Queries) error {
			sw, err := switcherID(ctx, q, in.Body.AtemSwitcherID)
			if err != nil {
				return err
			}
			b, err := q.CreateBroadcast(ctx, db.CreateBroadcastParams{Name: in.Body.Name, Description: in.Body.Description, AtemSwitcherID: sw})
			if err != nil {
				return err
			}
			id = b.ID
			return s.setCameras(ctx, q, id, in.Body.Cameras, in.Body.CameraKeys)
		})
		if err != nil {
			return nil, err
		}
		b, err := s.loadBroadcast(ctx, id)
		return &broadcastOutput{b}, err
	})

	huma.Register(api, reg("get-broadcast", http.MethodGet, "/{id}", "Get a broadcast", "With its cameras, buttons and shots.", nf),
		func(ctx context.Context, in *BroadcastInput) (*broadcastOutput, error) {
			b, err := s.loadBroadcast(ctx, in.ID)
			return &broadcastOutput{b}, err
		})

	huma.Register(api, reg("update-broadcast", http.MethodPatch, "/{id}", "Update a broadcast",
		"Changes only the fields given. Setting cameras deletes buttons' shots on cameras left out.", nf, ue),
		func(ctx context.Context, in *struct {
			BroadcastInput
			Body BroadcastPatch
		}) (*broadcastOutput, error) {
			err := s.inTx(ctx, func(q *db.Queries) error {
				b, err := s.getBroadcast(ctx, q, in.ID)
				if err != nil {
					return err
				}
				p := db.UpdateBroadcastParams{ID: b.ID, Name: b.Name, Description: b.Description, AtemSwitcherID: b.AtemSwitcherID}
				set(&p.Name, in.Body.Name)
				set(&p.Description, in.Body.Description)
				if in.Body.AtemSwitcherID != nil {
					if p.AtemSwitcherID, err = switcherID(ctx, q, *in.Body.AtemSwitcherID); err != nil {
						return err
					}
				}
				if _, err := q.UpdateBroadcast(ctx, p); err != nil {
					return err
				}
				if in.Body.Cameras == nil && in.Body.CameraKeys == nil {
					return nil
				}
				// Whichever of cameras and keys is left out stays as it is.
				cams, err := q.ListBroadcastCameras(ctx, b.ID)
				if err != nil {
					return err
				}
				slugs := make([]string, 0, len(cams))
				keys := map[string]string{}
				for _, c := range cams {
					slugs = append(slugs, c.Camera.Slug)
					if c.Key.Valid {
						keys[c.Camera.Slug] = c.Key.String
					}
				}
				if in.Body.Cameras != nil {
					slugs = *in.Body.Cameras
					// Kept keys of cameras that were dropped don't count.
					for slug := range keys {
						if !slices.Contains(slugs, slug) {
							delete(keys, slug)
						}
					}
				}
				if in.Body.CameraKeys != nil {
					keys = *in.Body.CameraKeys
				}
				return s.setCameras(ctx, q, b.ID, slugs, keys)
			})
			if err != nil {
				return nil, err
			}
			b, err := s.loadBroadcast(ctx, in.ID)
			return &broadcastOutput{b}, err
		})

	huma.Register(api, reg("delete-broadcast", http.MethodDelete, "/{id}", "Delete a broadcast", "", nf),
		func(ctx context.Context, in *BroadcastInput) (*Empty, error) {
			n, err := s.q.DeleteBroadcast(ctx, in.ID)
			if err == nil && n == 0 {
				err = huma.Error404NotFound(fmt.Sprintf("broadcast %d not found", in.ID))
			}
			return nil, err
		})

	o = reg("create-button", http.MethodPost, "/{id}/buttons", "Add a button", "Added after the existing buttons.", nf, ue)
	o.DefaultStatus = http.StatusCreated
	huma.Register(api, o, func(ctx context.Context, in *struct {
		BroadcastInput
		Body ButtonBody
	}) (*buttonOutput, error) {
		var bid int64
		err := s.inTx(ctx, func(q *db.Queries) error {
			if _, err := s.getBroadcast(ctx, q, in.ID); err != nil {
				return err
			}
			bt, err := q.CreateBroadcastButton(ctx, db.CreateBroadcastButtonParams{BroadcastID: in.ID, Name: in.Body.Name})
			if err != nil {
				return err
			}
			bid = bt.ID
			return s.setShots(ctx, q, in.ID, bid, in.Body.Shots)
		})
		if err != nil {
			return nil, err
		}
		bt, err := s.loadButton(ctx, in.ID, bid)
		return &buttonOutput{bt}, err
	})

	huma.Register(api, reg("update-button", http.MethodPatch, "/{id}/buttons/{bid}", "Update a button",
		"Replaces the button's name and shots.", nf, ue),
		func(ctx context.Context, in *struct {
			ButtonInput
			Body ButtonBody
		}) (*buttonOutput, error) {
			err := s.inTx(ctx, func(q *db.Queries) error {
				if _, err := s.getButton(ctx, q, in.ID, in.BID); err != nil {
					return err
				}
				if _, err := q.UpdateBroadcastButton(ctx, db.UpdateBroadcastButtonParams{ID: in.BID, Name: in.Body.Name}); err != nil {
					return err
				}
				return s.setShots(ctx, q, in.ID, in.BID, in.Body.Shots)
			})
			if err != nil {
				return nil, err
			}
			bt, err := s.loadButton(ctx, in.ID, in.BID)
			return &buttonOutput{bt}, err
		})

	huma.Register(api, reg("delete-button", http.MethodDelete, "/{id}/buttons/{bid}", "Delete a button", "", nf),
		func(ctx context.Context, in *ButtonInput) (*Empty, error) {
			n, err := s.q.DeleteBroadcastButton(ctx, db.DeleteBroadcastButtonParams{ID: in.BID, BroadcastID: in.ID})
			if err == nil && n == 0 {
				err = huma.Error404NotFound(fmt.Sprintf("button %d not found in broadcast %d", in.BID, in.ID))
			}
			return nil, err
		})

	huma.Register(api, reg("order-buttons", http.MethodPut, "/{id}/buttons/order", "Reorder buttons",
		"Sets the button order; buttons not listed keep their place after the listed ones.", nf),
		func(ctx context.Context, in *struct {
			BroadcastInput
			Body struct {
				IDs []int64 `json:"ids" doc:"Button ids in the new order"`
			}
		}) (*broadcastOutput, error) {
			err := s.inTx(ctx, func(q *db.Queries) error {
				if _, err := s.getBroadcast(ctx, q, in.ID); err != nil {
					return err
				}
				buttons, err := q.ListBroadcastButtons(ctx, in.ID)
				if err != nil {
					return err
				}
				order := make([]int64, 0, len(buttons))
				listed := map[int64]bool{}
				for _, id := range in.Body.IDs {
					if !listed[id] {
						listed[id] = true
						order = append(order, id)
					}
				}
				for _, b := range buttons {
					if !listed[b.ID] {
						order = append(order, b.ID)
					}
				}
				for i, id := range order {
					if err := q.SetBroadcastButtonPosition(ctx, db.SetBroadcastButtonPositionParams{ID: id, BroadcastID: in.ID, Position: int32(i)}); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			b, err := s.loadBroadcast(ctx, in.ID)
			return &broadcastOutput{b}, err
		})

	huma.Register(api, reg("recall-button", http.MethodPost, "/{id}/buttons/{bid}/recall", "Recall a button",
		"Moves every camera in the button's shots at once, or with camera, only those cameras. "+
			"Answers 200 with each moved camera's outcome, even if some fail.", nf, http.StatusUnprocessableEntity),
		func(ctx context.Context, in *struct {
			ButtonInput
			Camera []string `query:"camera" doc:"Only recall these cameras' shots (repeat for several)"`
		}) (*struct{ Body ButtonRun }, error) {
			bt, err := s.loadButton(ctx, in.ID, in.BID)
			if err != nil {
				return nil, err
			}
			shots := bt.Shots
			if len(in.Camera) > 0 {
				shots = nil
				for _, slug := range in.Camera {
					i := slices.IndexFunc(bt.Shots, func(sh Shot) bool { return sh.Camera == slug })
					if i < 0 {
						return nil, huma.Error422UnprocessableEntity("button " + bt.Name + " doesn't move camera " + slug)
					}
					if !slices.ContainsFunc(shots, func(sh Shot) bool { return sh.Camera == slug }) {
						shots = append(shots, bt.Shots[i])
					}
				}
			}
			res := s.eachShot(ctx, shots, func(cam db.Camera, sh Shot, r *ShotResult) error { return s.recallShot(ctx, cam, sh, r) })
			return &struct{ Body ButtonRun }{ButtonRun{Button: bt, Results: res}}, nil
		})

	huma.Register(api, reg("store-button", http.MethodPost, "/{id}/buttons/{bid}/store", "Store a button",
		"Saves each camera's current state: preset shots store the camera preset; position shots save the camera's "+
			"pan/tilt/zoom/focus into the button. Answers 200 with each camera's outcome, even if some fail.", nf),
		func(ctx context.Context, in *ButtonInput) (*struct{ Body ButtonRun }, error) {
			bt, err := s.loadButton(ctx, in.ID, in.BID)
			if err != nil {
				return nil, err
			}
			res := s.eachShot(ctx, bt.Shots, func(cam db.Camera, sh Shot, _ *ShotResult) error { return s.storeShot(ctx, bt.ID, cam, sh) })
			if bt, err = s.loadButton(ctx, in.ID, in.BID); err != nil {
				return nil, err
			}
			return &struct{ Body ButtonRun }{ButtonRun{Button: bt, Results: res}}, nil
		})
}
