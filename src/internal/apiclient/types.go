package apiclient

import "time"

// The API's JSON shapes; keep in step with src/internal/api (and web/src/types.ts).

// Camera is a camera's registry entry.
type Camera struct {
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Framing     string    `json:"framing"`
	Address     int       `json:"address"`
	TimeoutMs   int       `json:"timeout_ms"`
	Retries     int       `json:"retries"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Status is a camera's live state; nil fields could not be read.
type Status struct {
	Power       *string           `json:"power"`
	Zoom        *int              `json:"zoom"`
	FocusMode   *string           `json:"focus_mode"`
	Focus       *int              `json:"focus"`
	Pan         *int              `json:"pan"`
	Tilt        *int              `json:"tilt"`
	WBMode      *string           `json:"wb_mode"`
	AEMode      *string           `json:"ae_mode"`
	Mirror      *string           `json:"mirror"`
	Flip        *string           `json:"flip"`
	Unavailable map[string]string `json:"unavailable,omitempty"`
}

// ZoomMax is the optical tele end of the zoom range (0x4000).
const ZoomMax = 16384

// Value lists, as the web UI offers them.
var (
	FocusModes   = []string{"auto", "manual"}
	WBModes      = []string{"auto", "indoor", "outdoor", "one-push", "atw", "manual"}
	AEModes      = []string{"auto", "manual", "shutter", "iris", "bright"}
	SettingNames = []string{"iris", "shutter", "gain", "bright", "expcomp", "rgain", "bgain"}
)

// PresetRecord is a preset camops has recorded as set.
type PresetRecord struct {
	Number     int        `json:"number"`
	StoredAt   time.Time  `json:"stored_at"`
	RecalledAt *time.Time `json:"recalled_at"`
}

// BroadcastSummary is a broadcast in the list.
type BroadcastSummary struct {
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	CameraCount    int       `json:"camera_count"`
	AtemSwitcherID int64     `json:"atem_switcher_id"` // 0 for none
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Shot is what a button does to one camera: recall a preset, or move to a
// stored position.
type Shot struct {
	Camera    string  `json:"camera"`
	Preset    *int    `json:"preset,omitempty"`
	Pan       *int    `json:"pan,omitempty"`
	Tilt      *int    `json:"tilt,omitempty"`
	Zoom      *int    `json:"zoom,omitempty"`
	FocusMode *string `json:"focus_mode,omitempty"`
	Focus     *int    `json:"focus,omitempty"`
}

// Button is a named broadcast button.
type Button struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Shots    []Shot `json:"shots"`
}

// Broadcast is a saved multi-camera setup.
type Broadcast struct {
	ID           int                `json:"id"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	AtemSwitcher *BroadcastSwitcher `json:"atem_switcher"` // nil for none
	Cameras      []Camera           `json:"cameras"`
	Buttons      []Button           `json:"buttons"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// BroadcastSwitcher names the switcher a broadcast uses.
type BroadcastSwitcher struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ButtonRun is the result of recalling or storing a button.
type ButtonRun struct {
	Button  Button `json:"button"`
	Results []struct {
		Camera string `json:"camera"`
		Error  string `json:"error,omitempty"`
	} `json:"results"`
}

// AtemInput is one switcher input.
type AtemInput struct {
	Number    int     `json:"number"`
	Name      string  `json:"name"`
	ShortName string  `json:"short_name"`
	Camera    *string `json:"camera"` // slug of the camera on this input
}

// AtemState is a switcher's program, preview and inputs.
type AtemState struct {
	ID           int64       `json:"id"`
	Name         string      `json:"name"`
	Connected    bool        `json:"connected"`
	Address      string      `json:"address"`
	Product      string      `json:"product"`
	Inputs       []AtemInput `json:"inputs"`
	Program      *int        `json:"program"`
	Preview      *int        `json:"preview"`
	InTransition bool        `json:"in_transition"`
	Position     int         `json:"position"` // 0-10000 while in transition
	MixRate      int         `json:"mix_rate"` // Auto length in frames
	FrameRate    float64     `json:"frame_rate"`
}

// Tally says whether a camera is on program ("program"), preview ("preview")
// or neither (""), by its switcher input.
func (s *AtemState) Tally(slug string) string {
	if s == nil || !s.Connected {
		return ""
	}
	for _, in := range s.Inputs {
		if in.Camera == nil || *in.Camera != slug {
			continue
		}
		if s.Program != nil && in.Number == *s.Program {
			return "program"
		}
		if s.Preview != nil && in.Number == *s.Preview {
			return "preview"
		}
		return ""
	}
	return ""
}
