import { useLocalStorage } from '@vueuse/core'

/**
 * Whether storing or clearing presets and broadcast buttons asks first.
 * Shared by every screen and remembered across reloads.
 */
export const confirmChanges = useLocalStorage('camops.confirmPresetStore', true)
