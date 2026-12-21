import { ref } from 'vue'

// Move speeds, shared by every control and the keyboard (usePtzKeys). They're
// saved in the database: preferences.ts loads them and the Settings page's
// Speed panel saves them. The defaults match the database's.
export const speedDefaults = { pan: 12, tilt: 10, zoom: 3, focus: 3 } as const

export const panSpeed = ref<number>(speedDefaults.pan)
export const tiltSpeed = ref<number>(speedDefaults.tilt)
export const zoomSpeed = ref<number>(speedDefaults.zoom)
export const focusSpeed = ref<number>(speedDefaults.focus)

export function resetSpeeds() {
  panSpeed.value = speedDefaults.pan
  tiltSpeed.value = speedDefaults.tilt
  zoomSpeed.value = speedDefaults.zoom
  focusSpeed.value = speedDefaults.focus
}
