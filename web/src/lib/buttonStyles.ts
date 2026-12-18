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

export type LastAction = 'recall' | 'store' | 'clear'

/** Extra classes for the selected button (variant "default", i.e. solid green) by its last action. */
export const selectedClass: Record<LastAction, string> = { recall: '', store: storedClass, clear: clearedClass }
