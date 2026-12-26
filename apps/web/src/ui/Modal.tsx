import { X } from 'lucide-react'
import type { FormEvent, ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useLocale } from '../lib/locale.ts'
import { ask } from './confirm.ts'
import { IconButton } from './controls.tsx'
import { useModalDialog } from './layers.ts'

interface ModalProps {
  title: string
  onClose: () => void
  onSubmit?: () => void
  /** Asks before closing when the form holds unsaved edits. */
  dirty?: boolean
  footer?: ReactNode
  children?: ReactNode
  width?: number
}

/** A dialog that keeps focus inside, closes with Escape and submits with Enter. */
export function Modal({ title, onClose, onSubmit, dirty, footer, children, width = 520 }: ModalProps) {
  const { t } = useLocale()
  const ref = useModalDialog()
  const close = async () => {
    if (dirty && !(await ask({ title: t('common.discard'), text: t('common.discardText'), yes: t('common.discardYes'), no: t('common.keepEditing') }))) return
    onClose()
  }
  const submit = (event: FormEvent) => {
    event.preventDefault()
    // Events of a dialog opened from another one bubble through React to the first.
    event.stopPropagation()
    onSubmit?.()
  }
  return createPortal(
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(event) => {
        // Menus inside the dialog also send cancel events.
        if (event.target !== ref.current) return
        event.preventDefault()
        void close()
      }}
      className="m-auto max-h-[calc(100dvh-24px)] w-[calc(100vw-24px)] overflow-y-auto rounded-[28px] bg-white p-6 text-ink"
      style={{ maxWidth: width }}
    >
      <form onSubmit={submit} noValidate className="flex flex-col gap-4">
        <div className="-mt-1 -mr-2 flex items-center justify-between">
          <h2 className="text-lg font-semibold">{title}</h2>
          <IconButton icon={X} label={t('common.close')} onClick={close} />
        </div>
        {children}
        {footer && <div className="flex gap-2.5 pt-1 *:flex-1">{footer}</div>}
      </form>
    </dialog>,
    document.body,
  )
}
