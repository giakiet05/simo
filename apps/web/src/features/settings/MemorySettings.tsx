import { Bookmark, ChevronRight, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { ApiError, api } from '../../api/client.ts'
import { useMemories } from '../../api/queries.ts'
import type { Memory } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { Card, Empty, Section, Skeleton } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'

/** Lists and edits facts the AI assistant remembers across chats. Hidden when AI is off. */
export function MemorySettings() {
  const { t } = useLocale()
  const navigate = useNavigate()
  const { hash } = useLocation()
  const query = useMemories()
  const [editing, setEditing] = useState<Memory | 'new' | null>(null)

  useEffect(() => {
    if (hash === '#memories') {
      document.getElementById('memories')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }
  }, [hash, query.data])

  if (query.error instanceof ApiError && query.error.code === 'AI_UNAVAILABLE') return null

  const items = query.data?.items ?? []

  return (
    <div id="memories">
      <Section
        title={t('memory.title')}
        action={
          <button
            type="button"
            onClick={() => setEditing('new')}
            className="flex min-h-11 items-center gap-1.5 px-1 font-semibold text-brand"
          >
            <Plus aria-hidden="true" size={20} strokeWidth={2.2} />
            {t('common.add')}
          </button>
        }
      >
        {query.data === undefined ? (
          query.isError ? (
            <Card>
              <Empty text={t('net.loadFailed')}>
                <Button kind="soft" onClick={() => query.refetch()}>{t('common.retry')}</Button>
              </Empty>
            </Card>
          ) : (
            <Skeleton heights={[140]} />
          )
        ) : items.length === 0 ? (
          <Card className="flex flex-col items-center gap-3 px-6 py-8 text-center">
            <span aria-hidden="true" className="flex size-14 items-center justify-center rounded-2xl bg-soft text-brand">
              <Bookmark size={26} />
            </span>
            <p className="font-semibold">{t('memory.empty')}</p>
            <p className="max-w-sm text-sm text-muted">{t('memory.example')}</p>
            <Button kind="soft" onClick={() => navigate('/assistant')}>{t('memory.open')}</Button>
          </Card>
        ) : (
          <Card className="px-5 py-1">
            {items.map((item, index) => (
              <button
                key={item.id}
                type="button"
                onClick={() => setEditing(item)}
                className={`flex min-h-14 w-full items-center gap-3 py-2 text-left hover:text-brand ${index > 0 ? 'border-t border-line' : ''}`}
              >
                <span className="min-w-0 flex-1 leading-snug font-medium wrap-anywhere">{item.content}</span>
                <ChevronRight aria-hidden="true" size={18} className="shrink-0 text-muted" />
              </button>
            ))}
          </Card>
        )}
      </Section>
      {editing !== null && (
        <MemoryDialog
          item={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
        />
      )}
    </div>
  )
}

function MemoryDialog({ item, onClose }: { item: Memory | null; onClose: () => void }) {
  const { t } = useLocale()
  const { run, pending } = useAction()
  const [content, setContent] = useState(item?.content ?? '')
  const trimmed = content.trim()
  const dirty = trimmed !== (item?.content ?? '')

  const save = async () => {
    const result = item
      ? await run(() => api.patch<Memory>(`/ai/memories/${item.id}`, { content: trimmed }), { done: t('memory.saved') })
      : await run(() => api.post<Memory>('/ai/memories', { id: newId(), content: trimmed }), { done: t('memory.saved') })
    if (result) onClose()
  }

  const remove = async () => {
    if (!item) return
    const result = await run(() => api.delete(`/ai/memories/${item.id}`), { done: t('memory.deleted') })
    if (result) onClose()
  }

  return (
    <Modal
      title={item ? t('memory.edit') : t('memory.add')}
      onClose={onClose}
      onSubmit={save}
      dirty={dirty}
      footer={
        <>
          {item && (
            <IconButton
              icon={Trash2}
              label={t('common.delete')}
              disabled={pending}
              onClick={remove}
              className="!flex-none text-danger"
            />
          )}
          <Button type="submit" size="large" disabled={pending || !trimmed}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <textarea
        aria-label={t('common.content')}
        value={content}
        onChange={(event) => setContent(event.target.value)}
        maxLength={200}
        rows={3}
        autoFocus
        className="w-full resize-none rounded-2xl border-0 bg-card px-4 py-3.5 text-base text-ink focus:outline-2 focus:outline-brand"
      />
    </Modal>
  )
}
