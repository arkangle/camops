import { ref } from 'vue'

// Move speeds, shared by the panels' sliders and the keyboard (usePtzKeys),
// so keys move at the speed the sliders show even when they're off screen.
export const panSpeed = ref(12)
export const tiltSpeed = ref(10)
export const zoomSpeed = ref(3)
