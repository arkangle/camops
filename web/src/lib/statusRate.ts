import { useLocalStorage } from '@vueuse/core'

/** Live-status poll intervals in ms; 0 turns polling off. */
export const statusRates = [
  { ms: 0, label: 'Off' },
  { ms: 1000, label: '1s' },
  { ms: 2000, label: '2s' },
  { ms: 5000, label: '5s' },
  { ms: 10000, label: '10s' },
  { ms: 30000, label: '30s' },
] as const

// Each status read is 9 VISCA inquiries, so default to a loose rate. Shared by
// every camera page and remembered across reloads.
export const statusRate = useLocalStorage<number>('camops.statusRate', 5000)
