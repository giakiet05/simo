import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useSyncExternalStore } from 'react'
import { connection } from './client.ts'

/** Reloads visible data when another device changes it. */
export function useLiveUpdates() {
  const client = useQueryClient()
  useEffect(() => {
    const source = new EventSource('/api/v1/events')
    let opened = false
    const reload = () => void client.invalidateQueries()
    source.addEventListener('changed', reload)
    source.addEventListener('open', () => {
      // Changes during a lost connection were never announced.
      if (opened) reload()
      opened = true
    })
    window.addEventListener('online', reload)
    return () => {
      source.close()
      window.removeEventListener('online', reload)
    }
  }, [client])
}

/** Tells whether the server cannot be reached right now. */
export function useOffline(): boolean {
  return useSyncExternalStore(
    (listener) => {
      connection.listeners.add(listener)
      return () => connection.listeners.delete(listener)
    },
    () => connection.offline,
  )
}
