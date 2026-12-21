// Button colours shared by presets and broadcast buttons. Tinted outlines in
// the style of the destructive-outline variant; solid fills mark the selected
// button by what last happened to it. Blue is the --info token (main.css).

export const recallClass =
  'border-success/40 text-success hover:bg-success/10 hover:text-success dark:border-success/50 dark:hover:bg-success/10'
export const storeClass =
  'border-info/40 text-info hover:bg-info/10 hover:text-info dark:border-info/50 dark:hover:bg-info/10'

const storedClass =
  'border-info bg-info text-primary-foreground hover:bg-info hover:text-primary-foreground ' +
  'dark:border-info dark:bg-info dark:hover:bg-info'
const clearedClass =
  'border-destructive bg-destructive text-white hover:bg-destructive hover:text-white ' +
  'dark:border-destructive dark:bg-destructive dark:hover:bg-destructive'

// Protect? on the broadcast: yellow while a press waits for its live camera to
// come off program; orange for a scene that moved its other cameras and waits
// on the live one.
const pendingClass =
  'border-warning bg-warning text-warning-foreground hover:bg-warning hover:text-warning-foreground ' +
  'dark:border-warning dark:bg-warning dark:hover:bg-warning'
const partialClass =
  'border-orange-500 bg-orange-500 text-white hover:bg-orange-500 hover:text-white ' +
  'dark:border-orange-500 dark:bg-orange-500 dark:hover:bg-orange-500'

export type LastAction = 'recall' | 'store' | 'clear' | 'pending' | 'partial'

/** Extra classes for the selected button (variant "default", i.e. solid green) by its last action. */
export const selectedClass: Record<LastAction, string> = {
  recall: '',
  store: storedClass,
  clear: clearedClass,
  pending: pendingClass,
  partial: partialClass,
}
