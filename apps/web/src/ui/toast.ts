/** A short message after an action: dark when it worked, red when it failed. */
export interface Toast {
  kind: 'ok' | 'error'
  text: string
  action?: { label: string; run: () => void }
}

const visibleMs = 3000

let current: Toast | null = null
let timer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<() => void>()

function set(toast: Toast | null) {
  current = toast
  for (const listener of listeners) listener()
}

/** Shows a toast, replacing the previous one. */
export function showToast(toast: Toast) {
  clearTimeout(timer)
  timer = setTimeout(() => set(null), visibleMs)
  set(toast)
}

export const hideToast = () => set(null)

/** Store for useSyncExternalStore. */
export const toastStore = {
  get: () => current,
  subscribe(listener: () => void) {
    listeners.add(listener)
    return () => listeners.delete(listener)
  },
}
