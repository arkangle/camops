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
