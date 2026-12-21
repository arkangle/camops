import { useLocalStorage } from '@vueuse/core'

/**
 * Whether storing or clearing presets and broadcast buttons asks first.
 * Shared by every screen and remembered across reloads.
 */
export const confirmChanges = useLocalStorage('camops.confirmPresetStore', true)

/** Whether broadcast camera columns also list each camera's set presets. Remembered across reloads. */
export const includePresets = useLocalStorage('camops.includePresets', false)

/** With includePresets: show every preset slot (the Settings page's count) per camera, not just stored ones. Remembered across reloads. */
export const fullPresets = useLocalStorage('camops.fullPresets', false)
