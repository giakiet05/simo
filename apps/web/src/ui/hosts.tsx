import { Check, CircleAlert } from 'lucide-react'
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { createPortal } from 'react-dom'
import { useLocale } from '../lib/locale.ts'
import { questionStore, type Question } from './confirm.ts'
import { Button } from './controls.tsx'
import { TextField } from './fields.tsx'
import { useModalDialog, useTopDialog } from './layers.ts'
import { hideToast, toastStore } from './toast.ts'

/** Shows the current toast above everything, including open dialogs. */
export function Toaster() {
  const toast = useSyncExternalStore(toastStore.subscribe, toastStore.get)
  const dialog = useTopDialog()
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!toast) return
    const element = ref.current
    // Opening the popover last puts it above a dialog opened earlier.
    element?.showPopover()
    return () => element?.hidePopover()
  }, [toast, dialog])
  if (!toast) return null
  const failed = toast.kind === 'error'
  const Icon = failed ? CircleAlert : Check
  // Inside the top dialog the undo button stays clickable.
  return createPortal(
    <div
      ref={ref}
      popover="manual"
      role={failed ? 'alert' : 'status'}
      className={`fixed inset-auto bottom-6 left-1/2 m-0 w-max max-w-[calc(100vw-32px)] -translate-x-1/2 rounded-[18px] text-sm font-medium text-white shadow-[0_8px_24px_rgba(22,33,31,.24)] ${failed ? 'bg-error' : 'bg-ink'}`}
    >
      <div className="flex min-h-13 items-center gap-2.5 pr-5 pl-4">
        <Icon aria-hidden="true" size={20} strokeWidth={2.4} className={`shrink-0 ${failed ? '' : 'text-mint'}`} />
        <span className="py-2">{toast.text}</span>
        {toast.action && (
          <button
            type="button"
            className={`-mr-3 ml-3 min-h-11 px-3 font-semibold whitespace-nowrap ${failed ? '' : 'text-mint'}`}
            onClick={() => {
              hideToast()
              toast.action?.run()
            }}
          >
            {toast.action.label}
          </button>
        )}
      </div>
    </div>,
    dialog ?? document.body,
  )
}

/** Shows questions raised with ask(). */
export function ConfirmHost() {
  const question = useSyncExternalStore(questionStore.subscribe, questionStore.get)
  return question && <ConfirmDialog key={question.title} question={question} onAnswer={question.answer} />
}

function ConfirmDialog({ question, onAnswer }: { question: Question; onAnswer: (yes: boolean) => void }) {
  const { t } = useLocale()
  const ref = useModalDialog()
  const [typed, setTyped] = useState('')
  const ready = !question.word || typed.trim().toLocaleUpperCase() === question.word
  return (
    <dialog
      ref={ref}
      aria-label={question.title}
      onCancel={(event) => {
        event.preventDefault()
        onAnswer(false)
      }}
      className="m-auto w-[calc(100vw-24px)] max-w-105 rounded-[28px] bg-white p-6 text-ink"
    >
      <h2 className="text-lg font-semibold">{question.title}</h2>
      {question.text && <p className="mt-2 text-muted">{question.text}</p>}
      {question.word && (
        <div className="mt-4">
          <TextField label={t('settings.wipeType', { word: question.word })} value={typed} onChange={setTyped} />
        </div>
      )}
      <div className="mt-5 flex gap-2.5 *:flex-1">
        <Button kind="soft" size="large" onClick={() => onAnswer(false)}>{question.no ?? t('common.keep')}</Button>
        <Button kind="danger" size="large" disabled={!ready} onClick={() => onAnswer(true)}>{question.yes}</Button>
      </div>
    </dialog>
  )
}
