import { useEffect, useRef, useSyncExternalStore } from 'react'

let open: HTMLDialogElement[] = []
const listeners = new Set<() => void>()

function set(next: HTMLDialogElement[]) {
  open = next
  for (const listener of listeners) listener()
}

/** Opens a dialog for as long as the component lives. */
export function useModalDialog() {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    dialog.showModal()
    set([...open, dialog])
    return () => {
      dialog.close()
      set(open.filter((item) => item !== dialog))
    }
  }, [])
  return ref
}

/** Returns the dialog on top. Everything outside of it cannot be clicked. */
export function useTopDialog(): HTMLDialogElement | null {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
    () => open.at(-1) ?? null,
  )
}
