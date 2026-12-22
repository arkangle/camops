import { useEventBus, useLocalStorage } from '@vueuse/core'
import type { CameraApi } from '@/lib/api'
import type { SettingName } from '@/types'

export const plusMinusTargets = [
  { value: 'zoom', label: 'Zoom' },
  { value: 'focus', label: 'Focus' },
  { value: 'iris', label: 'Iris' },
  { value: 'shutter', label: 'Shutter' },
  { value: 'gain', label: 'Gain' },
  { value: 'bright', label: 'Bright' },
  { value: 'expcomp', label: 'Exp Comp' },
  { value: 'rgain', label: 'R Gain' },
  { value: 'bgain', label: 'B Gain' },
] as const
export type PlusMinusTarget = (typeof plusMinusTargets)[number]['value']

/** The targets the keys step one press at a time (a camera setting), not drive while held. */
export type SteppedTarget = Exclude<PlusMinusTarget, 'zoom' | 'focus'>
const stepped: readonly string[] = ['iris', 'shutter', 'gain', 'bright', 'expcomp', 'rgain', 'bgain'] satisfies SteppedTarget[]
// An unknown stored value counts as not stepped, so the keys fall back to zoom.
export const isStepped = (t: PlusMinusTarget): t is SteppedTarget => stepped.includes(t)

/** What the - / + keys drive. Per browser, remembered across reloads. */
export const plusMinusTarget = useLocalStorage<PlusMinusTarget>('camops.plusMinusTarget', 'zoom')

/** Moves plusMinusTarget to the next choice (by = -1: the previous one), wrapping round. */
export function cyclePlusMinus(by: 1 | -1 = 1) {
  const n = plusMinusTargets.length
  const i = plusMinusTargets.findIndex((t) => t.value === plusMinusTarget.value) // -1 if unknown: k goes to Zoom
  plusMinusTarget.value = plusMinusTargets[(((i < 0 ? (by > 0 ? -1 : 0) : i) + by) % n + n) % n].value
}

/**
 * Told after a key steps a setting, so a Settings list showing that camera
 * (the same api object) can re-read it.
 */
export const settingStepped = useEventBus<{ api: CameraApi; name: SettingName }>('camops.settingStepped')
