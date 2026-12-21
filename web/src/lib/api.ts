import { api as govueApi, ApiError, type ApiOptions } from '@arkangle/govue-web'
import type {
  AEMode,
  AtemSwitcher,
  AtemSwitcherBody,
  AtemState,
  Preference,
  PreferenceName,
  Preferences,
  PreferencesBody,
  Broadcast,
  BroadcastBody,
  BroadcastButton,
  BroadcastSummary,
  ButtonBody,
  ButtonRun,
  Camera,
  CameraCreate,
  CameraPatch,
  Direction,
  FocusMode,
  OnOff,
  PresetRecord,
  SettingName,
  Status,
  WBMode,
} from '@/types'

const PREFIX = '/api/v1'

interface Problem {
  title?: string
  detail?: string
  errors?: { message?: string; location?: string }[]
}

// The API answers with RFC 9457 problem documents; govue's parser only looks
// for `error` / `message`, so rebuild the message from `detail` and `errors`.
function problemMessage(err: ApiError): string {
  const p = (err.body ?? {}) as Problem
  const base = p.detail || p.title || err.message
  const details = (p.errors ?? [])
    .map((e) => [e.location?.replace(/^body\./, ''), e.message].filter(Boolean).join(': '))
    .filter(Boolean)
  return details.length ? `${base} (${details.join('; ')})` : base
}

export async function request<T>(path: string, options: ApiOptions = {}): Promise<T> {
  try {
    return await govueApi<T>(PREFIX + path, options)
  } catch (err) {
    if (err instanceof ApiError) throw new ApiError(err.status, problemMessage(err), err.body)
    throw err
  }
}

const get = <T>(path: string) => request<T>(path)
const put = (path: string, body: unknown) => request<void>(path, { method: 'PUT', body })
const post = <T = void>(path: string, body?: unknown) => request<T>(path, { method: 'POST', body })
const del = (path: string) => request<void>(path, { method: 'DELETE' })

// ---- registry ---------------------------------------------------------------

export const listCameras = () => get<Camera[]>('/cameras')
export const getCamera = (slug: string) => get<Camera>(`/cameras/${slug}`)
export const createCamera = (body: CameraCreate) => post<Camera>('/cameras', body)
export const updateCamera = (slug: string, body: CameraPatch) =>
  request<Camera>(`/cameras/${slug}`, { method: 'PATCH', body })
export const deleteCamera = (slug: string) => del(`/cameras/${slug}`)

// ---- control ----------------------------------------------------------------

/** The control endpoints of one camera. */
export function cameraApi(slug: string) {
  const c = `/cameras/${slug}`
  return {
    status: () => get<Status>(`${c}/status`),

    // Single-area reads, for refreshing only what a command changed.
    getPower: () => get<{ state: OnOff }>(`${c}/power`),
    getPanTilt: () => get<{ pan: number; tilt: number }>(`${c}/pantilt`),
    getZoom: () => get<{ position: number }>(`${c}/zoom`),
    getFocus: () => get<{ mode: FocusMode; position: number }>(`${c}/focus`),
    getExposureMode: () => get<{ mode: AEMode }>(`${c}/exposure/mode`),
    getWBMode: () => get<{ mode: WBMode }>(`${c}/white-balance/mode`),
    getMirror: () => get<{ state: OnOff }>(`${c}/image/mirror`),
    getFlip: () => get<{ state: OnOff }>(`${c}/image/flip`),

    setPower: (state: OnOff) => put(`${c}/power`, { state }),

    panTiltMove: (direction: Direction, pan_speed: number, tilt_speed: number) =>
      post(`${c}/pantilt/move`, { direction, pan_speed, tilt_speed }),
    panTiltStop: () => post(`${c}/pantilt/stop`),
    panTiltHome: () => post(`${c}/pantilt/home`),
    panTiltReset: () => post(`${c}/pantilt/reset`),
    panTiltAbsolute: (pan: number, tilt: number, pan_speed: number, tilt_speed: number) =>
      put(`${c}/pantilt`, { pan, tilt, pan_speed, tilt_speed }),
    panTiltRelative: (pan: number, tilt: number, pan_speed: number, tilt_speed: number) =>
      post(`${c}/pantilt/relative`, { pan, tilt, pan_speed, tilt_speed }),

    zoomDrive: (direction: 'tele' | 'wide', speed: number) => post(`${c}/zoom/drive`, { direction, speed }),
    zoomStop: () => post(`${c}/zoom/stop`),
    setZoom: (position: number) => put(`${c}/zoom`, { position }),

    setFocusMode: (mode: FocusMode | 'toggle') => put(`${c}/focus/mode`, { mode }),
    focusDrive: (direction: 'far' | 'near', speed: number) => post(`${c}/focus/drive`, { direction, speed }),
    focusStop: () => post(`${c}/focus/stop`),
    setFocus: (position: number) => put(`${c}/focus/position`, { position }),
    focusOnePush: () => post(`${c}/focus/one-push`),
    focusInfinity: () => post(`${c}/focus/infinity`),

    listPresets: () => get<PresetRecord[]>(`${c}/presets`),
    presetStore: (n: number) => put(`${c}/presets/${n}`, undefined),
    presetRecall: (n: number) => post(`${c}/presets/${n}/recall`),
    presetClear: (n: number) => del(`${c}/presets/${n}`),

    setExposureMode: (mode: AEMode) => put(`${c}/exposure/mode`, { mode }),
    getBacklight: () => get<{ state: OnOff }>(`${c}/exposure/backlight`),
    setBacklight: (state: OnOff) => put(`${c}/exposure/backlight`, { state }),
    setExposureComp: (state: OnOff) => put(`${c}/exposure/compensation`, { state }),

    setWBMode: (mode: WBMode) => put(`${c}/white-balance/mode`, { mode }),
    wbOnePush: () => post(`${c}/white-balance/one-push`),

    setMirror: (state: OnOff) => put(`${c}/image/mirror`, { state }),
    setFlip: (state: OnOff) => put(`${c}/image/flip`, { state }),

    getSetting: (name: SettingName) => get<{ value: number }>(`${c}/settings/${name}`),
    setSetting: (name: SettingName, value: number) => put(`${c}/settings/${name}`, { value }),
    stepSetting: (name: SettingName, op: 'up' | 'down' | 'reset') => post(`${c}/settings/${name}/${op}`),

    ifClear: () => post(`${c}/system/if-clear`),
    addressSet: () => post(`${c}/system/address-set`),
    cancel: (socket: number) => post(`${c}/system/cancel`, { socket }),
    resetSequence: () => post(`${c}/system/reset-sequence`),

    raw: (hex: string) => post<{ reply: string }>(`${c}/raw`, { hex }),
  }
}

export type CameraApi = ReturnType<typeof cameraApi>

// ---- broadcasts ---------------------------------------------------------------

export const listBroadcasts = () => get<BroadcastSummary[]>('/broadcasts')
export const getBroadcast = (id: number) => get<Broadcast>(`/broadcasts/${id}`)
export const createBroadcast = (body: BroadcastBody) => post<Broadcast>('/broadcasts', body)
export const updateBroadcast = (id: number, body: Partial<BroadcastBody>) =>
  request<Broadcast>(`/broadcasts/${id}`, { method: 'PATCH', body })
export const deleteBroadcast = (id: number) => del(`/broadcasts/${id}`)

export const createButton = (id: number, body: ButtonBody) => post<BroadcastButton>(`/broadcasts/${id}/buttons`, body)
export const updateButton = (id: number, bid: number, body: ButtonBody) =>
  request<BroadcastButton>(`/broadcasts/${id}/buttons/${bid}`, { method: 'PATCH', body })
export const deleteButton = (id: number, bid: number) => del(`/broadcasts/${id}/buttons/${bid}`)
export const orderButtons = (id: number, ids: number[]) =>
  request<Broadcast>(`/broadcasts/${id}/buttons/order`, { method: 'PUT', body: { ids } })
/** Recalls a button; with cameras, only those cameras' shots. */
export const recallButton = (id: number, bid: number, cameras?: string[]) =>
  post<ButtonRun>(
    `/broadcasts/${id}/buttons/${bid}/recall` +
      (cameras?.length ? '?' + cameras.map((c) => `camera=${encodeURIComponent(c)}`).join('&') : ''),
  )
export const storeButton = (id: number, bid: number) => post<ButtonRun>(`/broadcasts/${id}/buttons/${bid}/store`)

// ---- ATEM switcher ---------------------------------------------------------------

const sw = (id: number) => `/atem/switchers/${id}`
export const listSwitchers = () => get<AtemSwitcher[]>('/atem/switchers')
export const getSwitcher = (id: number) => get<AtemSwitcher>(sw(id))
export const createSwitcher = (body: AtemSwitcherBody) =>
  request<AtemSwitcher>('/atem/switchers', { method: 'POST', body })
export const updateSwitcher = (id: number, body: AtemSwitcherBody) =>
  request<AtemSwitcher>(sw(id), { method: 'PUT', body })
export const deleteSwitcher = (id: number) => del(sw(id))
export const getAtem = (id: number) => get<AtemState>(`${sw(id)}/state`)
/** Puts a camera on a switcher input; an empty slug frees the input. */
export const setAtemCamera = (id: number, input: number, camera: string) =>
  request<AtemState>(`${sw(id)}/inputs/${input}`, { method: 'PUT', body: { camera } })
export const atemPreview = (id: number, input: number) => post<AtemState>(`${sw(id)}/preview/${input}`)
export const atemProgram = (id: number, input: number) => post<AtemState>(`${sw(id)}/program/${input}`)
export const atemCut = (id: number) => post<AtemState>(`${sw(id)}/cut`)
export const atemAuto = (id: number) => post<AtemState>(`${sw(id)}/auto`)
export const atemMixRate = (id: number, frames: number) =>
  request<AtemState>(`${sw(id)}/mix-rate`, { method: 'PUT', body: { frames } })

// ---- preferences ------------------------------------------------------------

export const getPreferences = () => get<Preferences>('/preferences')
/** Saves the preferences given, together; returns them all. */
export const patchPreferences = (body: Partial<PreferencesBody>) =>
  request<Preferences>('/preferences', { method: 'PATCH', body })
export const getPreference = (name: PreferenceName) => get<Preference>(`/preferences/${name}`)
export const setPreference = (name: PreferenceName, value: number) =>
  request<Preference>(`/preferences/${name}`, { method: 'PUT', body: { value } })
