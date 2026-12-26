/** A question the user must answer before something happens. */
export interface Question {
  title: string
  text?: string
  yes: string
  no?: string
  /** The user has to type this word first. */
  word?: string
}

interface Pending extends Question {
  answer: (yes: boolean) => void
}

let current: Pending | null = null
const listeners = new Set<() => void>()

function set(question: Pending | null) {
  current = question
  for (const listener of listeners) listener()
}

/** Asks a question and resolves to the answer. */
export function ask(question: Question): Promise<boolean> {
  current?.answer(false)
  return new Promise((resolve) => {
    set({
      ...question,
      answer: (yes) => {
        set(null)
        resolve(yes)
      },
    })
  })
}

/** Store for useSyncExternalStore. */
export const questionStore = {
  get: () => current,
  subscribe(listener: () => void) {
    listeners.add(listener)
    return () => listeners.delete(listener)
  },
}
