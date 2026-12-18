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

// Default Off: status is read when a page or tile opens, after commands, and
// on Refresh. Shared by every page and remembered across reloads. The key was
// renamed from 'camops.statusRate' (default 5s, which browsers had saved) so
// everyone starts at Off once.
export const statusRate = useLocalStorage<number>('camops.statusRate2', 0)

// How often the switcher's program/preview (tally) is re-read; separate from
// the cameras' rate. Default Off, like the cameras: it is read when a page
// opens, after each switch, and on Refresh. The key was renamed from
// 'camops.atemRate' (default 1s, which browsers had saved) so everyone starts
// at Off once.
export const atemRate = useLocalStorage<number>('camops.atemRate2', 0)
