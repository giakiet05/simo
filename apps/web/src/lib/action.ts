import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useState } from 'react'
import { ApiError, OfflineError, api, type Reply } from '../api/client.ts'
import { showToast } from '../ui/toast.ts'
import { isTextKey, useLocale, type Locale } from './locale.ts'

/** Translates a failure into words for the user. */
export function errorText(error: unknown, { t }: Pick<Locale, 't'>): string {
  if (error instanceof OfflineError) return t('net.notSaved')
  if (error instanceof ApiError) {
    const detail = error.details[0]
    const names = detail ? [`err.${detail.field}.${detail.code}`, `err.${detail.code}`] : []
    for (const name of [...names, `err.${error.code}`]) if (isTextKey(name)) return t(name)
  }
  return t('err.generic')
}

interface Options<T> {
  /** Words shown when the change is done. */
  done?: string | ((data: T) => string)
  /** Errors the caller handles itself. */
  except?: (error: ApiError) => boolean
}

/**
 * Runs changes: blocks double clicks, reloads data, confirms with a toast that offers
 * undo, and explains failures without losing what the user typed.
 */
export function useAction() {
  const client = useQueryClient()
  const locale = useLocale()
  const [pending, setPending] = useState(false)

  const run = useCallback(
    async <T>(request: () => Promise<Reply<T>>, options: Options<T> = {}): Promise<T | undefined> => {
      setPending(true)
      try {
        const { data, undoId } = await request()
        // Not awaited: the form can close while the lists reload.
        void client.invalidateQueries()
        if (options.done) {
          const text = typeof options.done === 'function' ? options.done(data) : options.done
          const undo = async () => {
            try {
              await api.post(`/undo/${undoId}`)
              void client.invalidateQueries()
              showToast({ kind: 'ok', text: locale.t('ai.undone') })
            } catch (error) {
              showToast({ kind: 'error', text: errorText(error, locale) })
            }
          }
          showToast({ kind: 'ok', text, action: undoId ? { label: locale.t('common.undo'), run: undo } : undefined })
        }
        return data
      } catch (error) {
        if (error instanceof ApiError && options.except?.(error)) throw error
        showToast({ kind: 'error', text: errorText(error, locale) })
        return undefined
      } finally {
        setPending(false)
      }
    },
    [client, locale],
  )
  return { run, pending }
}
