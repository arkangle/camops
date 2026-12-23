// Mirrors src/internal/api: keep in step with the Go types.

export type Framing = 'ip' | 'raw'
export type OnOff = 'on' | 'off'

export interface Camera {
  slug: string
  name: string
  host: string
  port: number
  framing: Framing
  address: number
  timeout_ms: number
  retries: number
  description: string
  created_at: string
  updated_at: string
}

export interface CameraCreate {
  slug: string
  name: string
  host: string
  port?: number
  framing?: Framing
  address?: number
  timeout_ms?: number
  retries?: number
  description?: string
}

export type CameraPatch = Partial<CameraCreate>

export const focusModes = ['auto', 'manual'] as const
export const wbModes = ['auto', 'indoor', 'outdoor', 'one-push', 'atw', 'manual'] as const
export const aeModes = ['auto', 'manual', 'shutter', 'iris', 'bright'] as const
export const settingNames = ['iris', 'shutter', 'gain', 'bright', 'expcomp', 'rgain', 'bgain'] as const

export type FocusMode = (typeof focusModes)[number]
export type WBMode = (typeof wbModes)[number]
export type AEMode = (typeof aeModes)[number]
export type SettingName = (typeof settingNames)[number]

export type Direction = 'up' | 'down' | 'left' | 'right' | 'up-left' | 'up-right' | 'down-left' | 'down-right'

export interface Status {
  power: OnOff | null
  zoom: number | null
  focus_mode: FocusMode | null
  focus: number | null
  pan: number | null
  tilt: number | null
  wb_mode: WBMode | null
  ae_mode: AEMode | null
  mirror: OnOff | null
  flip: OnOff | null
  unavailable?: Record<string, string>
}

/** Optical tele end of the zoom range (0x4000). */
export const ZOOM_MAX = 16384

/**
 * Top of the focus slider (0x4000, infinity on the emulator). Cameras differ;
 * the slider stretches to fit a position reported above it.
 */
export const FOCUS_MAX = 16384

/** A preset camops has recorded as set (stored or successfully recalled here). */
export interface PresetRecord {
  number: number
  stored_at: string
  recalled_at: string | null
}

// ---- broadcasts ---------------------------------------------------------------

export interface BroadcastSummary {
  id: number
  name: string
  description: string
  camera_count: number
  /** The switcher the broadcast uses; 0 for none. */
  atem_switcher_id: number
  created_at: string
  updated_at: string
}

/** What a button does to one camera: recall a preset, or move to a stored position. */
export interface Shot {
  camera: string
  preset?: number
  pan?: number
  tilt?: number
  zoom?: number
  focus_mode?: FocusMode
  focus?: number
  /** Exposure and white balance set after the move; absent leaves them alone. Filled in when the button is stored. */
  image?: ShotImage
}

/** A shot's saved exposure and white balance; each value only with the mode that uses it. */
export interface ShotImage {
  ae_mode?: AEMode
  iris?: number
  shutter?: number
  gain?: number
  bright?: number
  expcomp?: number
  wb_mode?: WBMode
  rgain?: number
  bgain?: number
}

export interface BroadcastButton {
  id: number
  name: string
  position: number
  shots: Shot[]
}

/** A broadcast's camera, with the key that selects it on the broadcast page. */
export type BroadcastCamera = Camera & {
  /** One character (lower case) or F1–F12; null for none. */
  key: string | null
}

export interface Broadcast {
  id: number
  name: string
  description: string
  /** The switcher the broadcast uses; null for none. */
  atem_switcher: { id: number; name: string } | null
  cameras: BroadcastCamera[]
  buttons: BroadcastButton[]
  created_at: string
  updated_at: string
}

export interface BroadcastBody {
  name: string
  description?: string
  cameras?: string[]
  /** Select key by camera slug; cameras left out have none. Omit to keep the keys. */
  camera_keys?: Record<string, string>
  /** 0 for none. */
  atem_switcher_id?: number
}

export interface ButtonBody {
  name: string
  shots: Shot[]
}

export interface ButtonRun {
  button: BroadcastButton
  /** status: on recall of a stored-position shot, the camera's tile state just after the move (see ptzfParts). */
  results: { camera: string; error?: string; status?: Status }[]
}

// ---- ATEM switcher ---------------------------------------------------------------

export interface AtemSwitcher {
  id: number
  name: string
  host: string
  port: number
  connected: boolean
  /** Switcher model, while connected. */
  product: string
  /** Saved Auto (mix) length in frames; camops sets it on the switcher before each Auto. */
  mix_frames: number
  created_at: string
  updated_at: string
}

export interface AtemSwitcherBody {
  name: string
  host: string
  /** 0 for the default 9910. */
  port?: number
}

export interface AtemInput {
  number: number
  name: string
  short_name: string
  /** Slug of the camera on this input. */
  camera: string | null
}

export interface AtemState {
  id: number
  name: string
  address: string
  /** Saved Auto (mix) length in frames; set even while not connected. */
  mix_frames: number
  /** Which camera is on which input; set even while not connected. */
  cameras: { input: number; camera: string }[]
  connected: boolean
  product: string
  inputs: AtemInput[]
  program: number | null
  preview: number | null
  in_transition: boolean
  /** 0-10000 while in_transition. */
  position: number
  /** Mix transition (Auto) length in frames. */
  /** The switcher's own Auto length in frames, while connected. */
  mix_rate: number
  /** Frames per second of the switcher's video mode; 0 if unknown. */
  frame_rate: number
}

/** Preset buttons the preset grids show: 3×3, 4×3 or 4×4. */
export type PresetCount = 9 | 12 | 16

/** Every camops-wide preference by name; each is its own database row. */
export interface PreferencesBody {
  pan_speed: number
  tilt_speed: number
  zoom_speed: number
  focus_speed: number
  preset_count: PresetCount
}

/** camops-wide preferences, saved in the database and shared by every browser. */
export interface Preferences extends PreferencesBody {
  updated_at: string
}

/** A preference's name: the key in Preferences and its database row. */
export type PreferenceName = keyof PreferencesBody

/** One preference (GET/PUT /preferences/{name}). */
export interface Preference {
  name: PreferenceName
  value: number
  /** Zero time if it has never been saved. */
  updated_at: string
}
