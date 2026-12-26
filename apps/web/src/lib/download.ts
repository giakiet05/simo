import { query, send } from '../api/client.ts'

/** Downloads an export and hands it to the browser as a file. */
export async function downloadExport(format: string, from?: string, to?: string): Promise<void> {
  const response = await send('GET', `/exports${query({ format, from, to })}`)
  const name = /filename="?([^";]+)/.exec(response.headers.get('Content-Disposition') ?? '')?.[1] ?? `simo.${format}`
  const url = URL.createObjectURL(await response.blob())
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  // The browser has to start reading before the address is released.
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
