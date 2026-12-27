import { Camera, ChartNoAxesColumn, Image as ImageIcon, Mic, Search, Sparkles, Square, Target, Trash2, User, Utensils, X } from 'lucide-react'
import { Fragment, useCallback, useDeferredValue, useLayoutEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { ApiError } from '../../api/client.ts'
import type { ChatCard } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { todayIn } from '../../lib/dates.ts'
import { isTextKey, useLocale, type TextKey } from '../../lib/locale.ts'
import { ask as askSure } from '../../ui/confirm.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { Empty, Load, PageHeader } from '../../ui/layout.tsx'
import { showToast } from '../../ui/toast.ts'
import { AllowanceRing } from './AllowanceRing.tsx'
import { CardView, type CardActions } from './cards.tsx'
import { readPhoto } from './photo.ts'
import { useChat, type LiveTurn } from './useChat.ts'
import { useSpeech } from './useSpeech.ts'

const starters = [
  ['ai.start.record', 'ai.start.recordText', Utensils], ['ai.start.analyze', 'ai.start.analyzeText', ChartNoAxesColumn],
  ['ai.start.debt', 'ai.start.debtText', User], ['ai.start.goal', 'ai.start.goalText', Target],
] as const
const tips = ['ai.tip.1', 'ai.tip.2', 'ai.tip.3', 'ai.tip.4'] as const
const maxQuestion = 4000

/** One continuous conversation with the assistant. */
export function AssistantPage() {
  const { t, language, dayTitle, time, timezone } = useLocale()
  const { run } = useAction()
  const [searching, setSearching] = useState(false)
  const [search, setSearch] = useState('')
  const deferred = useDeferredValue(search.trim())
  const { history, messages, live, photos, ask, clear, stop, allowance, rememberedFrom } = useChat(searching ? deferred : '')
  const [text, setText] = useState('')
  const [pendingPhoto, setPendingPhoto] = useState<string | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const bottom = useRef<HTMLDivElement>(null)
  const running = live !== null && !live.ended
  const off = history.error instanceof ApiError && history.error.code === 'AI_UNAVAILABLE'

  const problem = useCallback((denied: boolean) => showToast({ kind: 'error', text: t(denied ? 'ai.micDenied' : 'ai.notHeard') }), [t])
  const speech = useSpeech(language, setText, problem)

  const pickFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    try {
      setPendingPhoto(await readPhoto(file))
    } catch {
      showToast({ kind: 'error', text: t('receipt.badPhoto') })
    }
  }

  const send = (question: string, image?: string | null) => {
    const trimmed = question.trim()
    if ((!trimmed && !image) || running) return
    setSearching(false)
    setSearch('')
    setText('')
    setPendingPhoto(null)
    void ask(trimmed, undefined, image ?? undefined)
  }
  const askClear = async () => {
    if (await askSure({ title: t('ai.clearAsk'), text: t('ai.clearText'), yes: t('common.delete') })) await run(clear, { done: t('ai.cleared') })
  }

  // Follow the answer while it grows, but do not pull back someone reading older messages.
  const last = messages.at(-1)?.id
  const followed = useRef<string | undefined>(undefined)
  useLayoutEffect(() => {
    const near = document.documentElement.scrollHeight - window.innerHeight - window.scrollY < 260
    if (near || followed.current !== (live?.id ?? last)) bottom.current?.scrollIntoView({ block: 'end' })
    followed.current = live?.id ?? last
  }, [live, last])

  const actions: CardActions = { onAsk: send, busy: running }
  return (
    <div className="flex min-h-[calc(100dvh-108px)] flex-col lg:min-h-[calc(100dvh-48px)]">
      <PageHeader title={t('nav.assistant')}>
        {!off && (
          <>
            {allowance && <AllowanceRing allowance={allowance} />}
            {searching ? (
              <label className="flex h-11 items-center gap-2 rounded-[18px] bg-card pl-4">
                <Search aria-hidden="true" size={16} className="text-muted" />
                {/* oxlint-disable-next-line jsx-a11y/no-autofocus -- opened by the user to type */}
                <input type="search" autoFocus aria-label={t('ai.search')} placeholder={t('ai.search')} value={search} onChange={(event) => setSearch(event.target.value)} className="w-44 bg-transparent text-sm outline-none" />
                <IconButton icon={X} size={16} label={t('common.close')} onClick={() => { setSearching(false); setSearch('') }} />
              </label>
            ) : (
              <IconButton icon={Search} label={t('ai.search')} onClick={() => setSearching(true)} />
            )}
            {(messages.length > 0 || live) && <IconButton icon={Trash2} label={t('ai.clear')} disabled={running} onClick={() => void askClear()} />}
          </>
        )}
      </PageHeader>
      <div className="mx-auto flex w-full max-w-190 flex-1 flex-col">
        {off ? (
          <Empty text={t('ai.off')} />
        ) : (
          <Load query={{ ...history, data: history.data && messages }} heights={[60, 160, 60]}>
            {(items) => (
              <div className="flex flex-1 flex-col gap-3 py-4" role="log" aria-label={t('nav.assistant')}>
                {history.hasNextPage && <Button kind="plain" className="self-center" disabled={history.isFetchingNextPage} onClick={() => history.fetchNextPage()}>{t('ai.older')}</Button>}
                {items.length === 0 && !live && (deferred ? <Empty text={t('common.empty')} /> : <Welcome onPick={send} />)}
                {items.map((message, index) => {
                  const day = todayIn(timezone, new Date(message.created_at))
                  const previous = items[index - 1]
                  return (
                    <Fragment key={message.id}>
                      {(!previous || todayIn(timezone, new Date(previous.created_at)) !== day) && <DayLine text={dayTitle(day)} />}
                      {message.id === rememberedFrom && <DayLine text={t('ai.remembers')} accent />}
                      {message.role === 'user' ? (
                        <Question text={message.content} photo={photos[message.id]} hasImage={message.has_image} />
                      ) : (
                        <Answer
                          text={message.content}
                          cards={message.cards}
                          actions={{ ...actions, photo: message.reply_to ? photos[message.reply_to] : undefined }}
                          note={message.status === 'failed' ? t(message.cards.length ? 'ai.partial' : 'ai.failed') : message.status === 'cancelled' ? t('ai.stopped') : undefined}
                          working={message.status === 'running'}
                        />
                      )}
                    </Fragment>
                  )
                })}
                {live && <Live turn={live} actions={{ ...actions, photo: live.image }} onRetry={() => ask(live.question, live.id, live.image)} />}
              </div>
            )}
          </Load>
        )}
        {!off && allowance?.left === 0 && !running && (
          <div className="sticky bottom-0 bg-white pt-2 pb-4">
            <p role="status" className="flex min-h-12 flex-wrap items-center justify-between gap-x-3 rounded-3xl bg-card px-5 py-3">
              <span className="font-medium">{t('ai.allowanceOut')}</span>
              <span className="text-sm text-muted">{t('ai.allowanceBack', { time: time(allowance.resetsAt.getTime()) })}</span>
            </p>
          </div>
        )}
        {!off && (allowance?.left !== 0 || running) && (
          <div className="sticky bottom-0 bg-white pt-2 pb-4">
            {(messages.length > 0 || live) && (
              <div className="mb-2 flex gap-2 overflow-x-auto [scrollbar-width:none]">
                {tips.map((tip) => <button key={tip} type="button" disabled={running} onClick={() => send(t(tip))} className="min-h-11 rounded-[18px] bg-soft px-4 text-sm font-medium whitespace-nowrap text-brand hover:bg-track disabled:opacity-50">{t(tip)}</button>)}
              </div>
            )}
            {pendingPhoto && (
              <div className="mb-2 flex items-center gap-3 rounded-2xl bg-card p-2.5">
                <div className="relative shrink-0">
                  <img src={pendingPhoto} alt={t('receipt.photo')} className="size-14 rounded-xl object-cover" />
                  <button
                    type="button"
                    aria-label={t('receipt.remove')}
                    onClick={() => setPendingPhoto(null)}
                    className="absolute -top-1.5 -right-1.5 flex size-6 items-center justify-center rounded-full bg-ink text-white shadow"
                  >
                    <X aria-hidden="true" size={14} />
                  </button>
                </div>
                <p className="text-xs text-muted">{t('receipt.privacy')}</p>
              </div>
            )}
            <input ref={fileInput} type="file" accept="image/*" className="hidden" onChange={(event) => void pickFile(event)} />
            <form className="flex items-end gap-2" onSubmit={(event: FormEvent) => { event.preventDefault(); send(text, pendingPhoto) }}>
              <IconButton icon={Camera} label={t('receipt.send')} disabled={running} onClick={() => fileInput.current?.click()} className="my-0.5 rounded-full! text-brand" />
              {speech.supported && <IconButton icon={Mic} label={t(speech.listening ? 'ai.listening' : 'ai.speak')} aria-pressed={speech.listening} onClick={speech.toggle} className={`my-0.5 rounded-full! ${speech.listening ? 'animate-pulse bg-brand text-white hover:bg-brand!' : 'text-brand'}`} />}
              <textarea
                aria-label={t('ai.placeholder')}
                placeholder={t(speech.listening ? 'ai.listening' : 'ai.placeholder')}
                rows={1}
                maxLength={maxQuestion}
                value={text}
                onChange={(event) => setText(event.target.value)}
                onKeyDown={(event) => {
                  // Enter during Vietnamese or other composed input finishes the word instead.
                  if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return
                  event.preventDefault()
                  send(text, pendingPhoto)
                }}
                className="field-sizing-content max-h-40 min-h-12 flex-1 resize-none rounded-3xl bg-card px-5 py-3 placeholder:text-muted"
              />
              {running ? (
                <Button kind="danger" size="large" icon={Square} className="min-h-12! rounded-full!" onClick={() => void run(async () => { await stop(); return { data: true } })}>{t('ai.stop')}</Button>
              ) : (
                <Button type="submit" size="large" className="min-h-12! rounded-full!" disabled={!text.trim() && !pendingPhoto}>{t('ai.send')}</Button>
              )}
            </form>
          </div>
        )}
        <div ref={bottom} />
      </div>
    </div>
  )
}

function DayLine({ text, accent = false }: { text: string; accent?: boolean }) {
  return <div className={`flex items-center gap-4 text-sm before:h-px before:flex-1 after:h-px after:flex-1 ${accent ? 'text-brand before:bg-brand after:bg-brand' : 'text-muted before:bg-line after:bg-line'}`}>{text}</div>
}

function Question({ text, photo, hasImage }: { text: string; photo?: string; hasImage?: boolean }) {
  const { t } = useLocale()
  return (
    <div className="flex max-w-[85%] flex-col items-end gap-1.5 self-end">
      {photo ? (
        <img src={photo} alt={t('receipt.photo')} className="max-h-56 rounded-2xl border border-line object-cover" />
      ) : hasImage ? (
        <span className="inline-flex items-center gap-1.5 rounded-2xl bg-soft px-3 py-1.5 text-xs font-medium text-brand">
          <ImageIcon aria-hidden="true" size={14} />
          {t('receipt.photo')}
        </span>
      ) : null}
      {text && <p className="rounded-[20px] rounded-br-md bg-brand px-4 py-2.5 whitespace-pre-wrap text-white">{text}</p>}
    </div>
  )
}

/** Shows **bold** and line breaks. The assistant is told not to use other formatting. */
function Rich({ text }: { text: string }) {
  return text.split(/(\*\*[^*]+\*\*)/g).map((part, index) =>
    // oxlint-disable-next-line react/no-array-index-key -- parts have no other identity
    part.startsWith('**') && part.endsWith('**') ? <strong key={index} className="font-semibold">{part.slice(2, -2)}</strong> : part,
  )
}

function Answer({ text, cards, actions, note, working }: { text: string; cards: ChatCard[]; actions: CardActions; note?: string; working?: boolean }) {
  const { t } = useLocale()
  return (
    <div className="flex flex-col items-start gap-3">
      {text && <p className="max-w-[85%] rounded-[20px] rounded-bl-md bg-card px-4 py-2.5 whitespace-pre-wrap"><Rich text={text} /></p>}
      {cards.map((card, index) => <CardView key={card.action_id ?? `${card.type}${index}`} card={card} {...actions} />)}
      {working && <Working text={t('ai.thinking')} />}
      {note && <p className="text-sm text-muted">{note}</p>}
    </div>
  )
}

function Working({ text }: { text: string }) {
  return <p role="status" className="flex items-center gap-2.5 text-sm text-muted"><Sparkles aria-hidden="true" size={17} className="shimmer text-brand" />{text}</p>
}

const analysis = /^stats_|_(forecast|anomalies|detect|plan|simulate)$|^calculate$/

/** Says in general words what a tool does. */
function stepText(tool: string | null, hasImage?: boolean): TextKey {
  if (!tool) return hasImage ? 'receipt.reading' : 'ai.thinking'
  if (tool === 'receipt_create') return 'receipt.reading'
  if (tool.endsWith('_view')) return 'ai.step.view'
  return analysis.test(tool) ? 'ai.step.analyze' : 'ai.step.write'
}

function Live({ turn, actions, onRetry }: { turn: LiveTurn; actions: CardActions; onRetry: () => void }) {
  const { t } = useLocale()
  const key = `err.${turn.error}`
  const failure = turn.error === 'OFFLINE' ? t('net.offline') : isTextKey(key) ? t(key) : t('ai.failed')
  return (
    <>
      <Question text={turn.question} photo={turn.image} hasImage={Boolean(turn.image)} />
      <Answer text={turn.text} cards={turn.cards} actions={actions} />
      {!turn.ended && <Working text={t(stepText(turn.tool, Boolean(turn.image)))} />}
      {turn.error && (
        <div role="alert" className="flex items-center gap-3 self-end text-sm font-medium text-error">
          {turn.replyId ? failure : `${t('ai.notSent')}. ${failure}`}
          <Button kind="danger" onClick={onRetry}>{t('common.retry')}</Button>
        </div>
      )}
    </>
  )
}

function Welcome({ onPick }: { onPick: (question: string) => void }) {
  const { t } = useLocale()
  return (
    <div className="m-auto w-full max-w-130 py-8 text-center">
      <span className="mx-auto flex size-18 items-center justify-center rounded-full bg-soft text-brand"><Sparkles aria-hidden="true" size={32} /></span>
      <h2 className="mt-4 mb-7 text-xl font-semibold">{t('ai.hello')}</h2>
      <div className="grid gap-3 text-left sm:grid-cols-2">
        {starters.map(([title, example, Icon]) => (
          <button key={title} type="button" onClick={() => onPick(t(example))} className="min-h-30 rounded-3xl bg-card p-4 text-left hover:bg-soft">
            <Icon aria-hidden="true" size={22} className="text-brand" />
            <span className="mt-2 block font-semibold">{t(title)}</span>
            <span className="block text-sm text-muted">{t(example)}</span>
          </button>
        ))}
      </div>
    </div>
  )
}
