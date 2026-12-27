import { useInfiniteQuery, useQueryClient, type InfiniteData } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ApiError, api, query, type Reply } from '../../api/client.ts'
import { streamAnswer } from '../../api/stream.ts'
import type { ChatCard, ChatPage } from '../../api/types.ts'
import { newId } from '../../lib/uuid.ts'
import { readAllowance } from './allowance.ts'
import { stripDataUrl } from './photo.ts'

const maxCachedPhotos = 5

/** An answer that is still arriving. */
export interface LiveTurn {
  id: string
  question: string
  image?: string
  replyId: string | null
  tool: string | null
  text: string
  cards: ChatCard[]
  /** Set when the turn is over: null for a normal end, or an error code. */
  ended: boolean
  error: string | null
}

const messagesKey = '/ai/messages'

/** Applies one stream event to a live turn. */
export function reduceTurn(turn: LiveTurn, name: string, data: Record<string, unknown>): LiveTurn {
  switch (name) {
    case 'started':
      return { ...turn, replyId: String(data.message_id) }
    case 'tool_started':
      return { ...turn, tool: String(data.tool) }
    case 'text_delta':
      return { ...turn, tool: null, text: turn.text + String(data.text) }
    case 'card':
    case 'confirm_required':
      return { ...turn, tool: null, cards: [...turn.cards, data as unknown as ChatCard] }
    case 'done':
      return { ...turn, ended: true }
    case 'error':
      return { ...turn, ended: true, error: String(data.code) }
    default:
      return turn
  }
}

/** Loads the conversation and runs one question at a time. */
export function useChat(search: string) {
  const client = useQueryClient()
  const [live, setLive] = useState<LiveTurn | null>(null)
  const [photos, setPhotos] = useState<Record<string, string>>({})
  const photoOrder = useRef<string[]>([])
  const stream = useRef<AbortController | null>(null)
  const history = useInfiniteQuery({
    queryKey: [messagesKey, search],
    queryFn: ({ pageParam, signal }) => api.get<ChatPage>(`${messagesKey}${query({ q: search || undefined, cursor: pageParam })}`, signal),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor,
    // An answer started on another page or device keeps running on the server.
    refetchInterval: ({ state }) => (state.data?.pages[0]?.data.items.some((message) => message.status === 'running') ? 2000 : false),
  })
  const messages = useMemo(() => (history.data?.pages.flatMap((page) => page.data.items) ?? []).toReversed(), [history.data])

  // Search results do not carry the allowance, so it always comes from the whole conversation.
  const allowance = readAllowance(client.getQueryData<InfiniteData<Reply<ChatPage>>>([messagesKey, ''])?.pages[0]?.data.allowance)
  const resetsAt = allowance?.resetsAt.getTime()
  const [, setResets] = useState(0)
  // Midnight gives a new allowance, also to a page that stays open.
  useEffect(() => {
    if (!resetsAt) return
    const timer = setTimeout(() => setResets((count) => count + 1), resetsAt - Date.now())
    return () => clearTimeout(timer)
  }, [resetsAt])

  // Leaving the page only stops listening. The server finishes the answer.
  useEffect(() => () => stream.current?.abort(), [])

  const rememberPhoto = useCallback((id: string, dataUrl: string) => {
    const order = photoOrder.current.filter((item) => item !== id)
    order.push(id)
    const evicted = order.length > maxCachedPhotos ? order.shift() : undefined
    photoOrder.current = order
    setPhotos((prev) => {
      const next = { ...prev, [id]: dataUrl }
      if (evicted) delete next[evicted]
      return next
    })
  }, [])

  const ask = useCallback(
    async (question: string, id = newId(), image?: string): Promise<LiveTurn | null> => {
      if (image) rememberPhoto(id, image)
      const controller = new AbortController()
      stream.current = controller
      let turn: LiveTurn = { id, question, image, replyId: null, tool: null, text: '', cards: [], ended: false, error: null }
      setLive(turn)
      try {
        for await (const { name, data } of streamAnswer(id, question, controller.signal, image ? stripDataUrl(image) : undefined)) {
          turn = reduceTurn(turn, name, data)
          setLive(turn)
        }
        if (!turn.ended) turn = { ...turn, ended: true }
      } catch (error) {
        if (controller.signal.aborted) return null
        turn = { ...turn, ended: true, error: error instanceof ApiError ? error.code : 'OFFLINE' }
      }
      setLive(turn)
      // Cards may have changed money, so every screen reloads, this conversation included.
      await client.invalidateQueries()
      if (turn.replyId) setLive((current) => (current?.id === id ? null : current))
      return turn
    },
    [client, rememberPhoto],
  )
  const clear = async () => {
    const reply = await api.delete<{ deleted: boolean }>(messagesKey)
    setLive(null)
    setPhotos({})
    photoOrder.current = []
    // Earlier searches still hold deleted messages.
    client.removeQueries({ queryKey: [messagesKey], type: 'inactive' })
    return reply
  }
  const stop = async () => {
    if (live?.replyId) await api.post(`${messagesKey}/${live.replyId}/stop`)
  }

  return {
    history,
    messages: live ? messages.filter((message) => message.id !== live.id && message.reply_to !== live.id) : messages,
    live,
    photos,
    ask,
    clear,
    stop,
    allowance,
    rememberedFrom: history.data?.pages[0]?.data.remembered_from,
  }
}
