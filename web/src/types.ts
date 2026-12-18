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
  /** ATEM switcher input the camera feeds; 0 for none. */
  atem_input: number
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
  atem_input?: number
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
}

export interface BroadcastButton {
  id: number
  name: string
  position: number
  shots: Shot[]
}

export interface Broadcast {
  id: number
  name: string
  description: string
  cameras: Camera[]
  buttons: BroadcastButton[]
  created_at: string
  updated_at: string
}

export interface BroadcastBody {
  name: string
  description?: string
  cameras?: string[]
}

export interface ButtonBody {
  name: string
  shots: Shot[]
}

export interface ButtonRun {
  button: BroadcastButton
  results: { camera: string; error?: string }[]
}

// ---- ATEM switcher ---------------------------------------------------------------

export interface AtemSettings {
  host: string
  port: number
}

export interface AtemInput {
  number: number
  name: string
  short_name: string
  /** Slug of the camera on this input. */
  camera: string | null
}

export interface AtemState {
  configured: boolean
  connected: boolean
  address: string
  product: string
  inputs: AtemInput[]
  program: number | null
  preview: number | null
  in_transition: boolean
  /** 0-10000 while in_transition. */
  position: number
  /** Mix transition (Auto) length in frames. */
  mix_rate: number
  /** Frames per second of the switcher's video mode; 0 if unknown. */
  frame_rate: number
}
