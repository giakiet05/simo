import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '../../api/client.ts'
import { profileKey } from '../../api/queries.ts'
import type { NoticeGroup, Profile } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { periodRange, type Period } from '../../lib/dates.ts'
import { downloadExport } from '../../lib/download.ts'
import { useLocale } from '../../lib/locale.ts'
import { ask } from '../../ui/confirm.ts'
import { Button, Segmented, SwitchRow } from '../../ui/controls.tsx'
import { DateField, Select } from '../../ui/fields.tsx'
import { Card, PageHeader, Section } from '../../ui/layout.tsx'
import { showToast } from '../../ui/toast.ts'
import { MemorySettings } from './MemorySettings.tsx'

const currencies = ['VND', 'USD', 'EUR', 'JPY', 'KRW', 'GBP', 'AUD', 'SGD', 'THB', 'CNY']
const white = 'h-11 rounded-2xl border-0 bg-white px-4 text-sm font-semibold'

const noticeGroups: { key: NoticeGroup; label: 'notices.kindLimit' | 'notices.kindShort' | 'notices.kindRegular' | 'notices.kindWeek' }[] = [
  { key: 'limit', label: 'notices.kindLimit' },
  { key: 'short', label: 'notices.kindShort' },
  { key: 'regular', label: 'notices.kindRegular' },
  { key: 'week', label: 'notices.kindWeek' },
]

/** Preferences, export and account. */
export function SettingsPage({ profile }: { profile: Profile }) {
  const { t } = useLocale()
  const client = useQueryClient()
  const { run } = useAction()
  const change = (body: Partial<Profile>) => run(() => api.patch('/me', body))
  const muted = profile.muted_notices ?? []
  const toggleNotice = (group: NoticeGroup, enabled: boolean) => {
    const next = enabled ? muted.filter((item) => item !== group) : [...muted, group]
    void change({ muted_notices: next })
  }
  const signOut = async () => {
    if (!(await run(() => api.post('/auth/logout')))) return
    client.clear()
    // Loading the profile again fails with 401, which shows the sign-in page.
    await client.refetchQueries({ queryKey: profileKey })
    window.location.assign('/')
  }
  const wipe = async () => {
    if (!(await ask({ title: t('settings.wipeAsk'), text: t('settings.wipeText'), yes: t('common.delete'), word: t('settings.wipeWord') }))) return
    await run(() => api.post('/me/wipe', { confirm: 'DELETE' }), { done: t('settings.wiped') })
  }
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.settings')} />
      <div className="flex items-center gap-4">
        {profile.avatar_url ? (
          <img src={profile.avatar_url} alt="" referrerPolicy="no-referrer" className="size-15 rounded-full" />
        ) : (
          <span aria-hidden="true" className="flex size-15 items-center justify-center rounded-full bg-brand text-2xl font-semibold text-white">{profile.display_name.charAt(0).toUpperCase()}</span>
        )}
        <div className="min-w-0 flex-1">
          <div className="truncate text-lg font-semibold">{profile.display_name}</div>
          <div className="truncate text-sm text-muted">{profile.email}</div>
        </div>
        <Button kind="soft" onClick={signOut}>{t('settings.signOut')}</Button>
      </div>
      <div className="grid items-start gap-x-7 gap-y-6 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-6">
          <Section title={t('settings.app')}>
            <Card className="flex flex-col gap-2 px-5 py-4">
              <Setting label={t('settings.language')}>
                <Select label={t('settings.language')} value={profile.language} onChange={(language) => change({ language: language as Profile['language'] })} className={white}>
                  <option value="vi">Tiếng Việt</option>
                  <option value="en">English</option>
                </Select>
              </Setting>
              <Setting label={t('settings.currency')}>
                <Select label={t('settings.currency')} value={profile.currency} onChange={(currency) => change({ currency })} className={white}>
                  {[...new Set([profile.currency, ...currencies])].map((currency) => <option key={currency}>{currency}</option>)}
                </Select>
              </Setting>
            </Card>
          </Section>
          <MemorySettings />
          <div id="notices">
            <Section title={t('notices.title')}>
              <Card className="divide-y divide-line px-5 py-1">
                {noticeGroups.map(({ key, label }) => (
                  <SwitchRow
                    key={key}
                    label={t(label)}
                    checked={!muted.includes(key)}
                    onChange={(enabled) => toggleNotice(key, enabled)}
                  />
                ))}
              </Card>
            </Section>
          </div>
        </div>
        <div className="flex min-w-0 flex-col gap-6">
          <ExportSettings />
          <Section title={t('settings.about')}>
            <Card className="px-5 py-3">
              <Setting label={t('settings.version')}><span className="text-muted">{__APP_VERSION__}</span></Setting>
            </Card>
          </Section>
          {profile.can_wipe && <Button kind="danger" size="large" onClick={wipe}>{t('settings.wipe')}</Button>}
        </div>
      </div>
    </div>
  )
}

function Setting({ label, children }: { label: string; children: React.ReactNode }) {
  return <div className="flex min-h-12 items-center justify-between gap-4"><span className="font-medium">{label}</span>{children}</div>
}

type Range = Period | 'allTime' | 'custom'

function ExportSettings() {
  const { t, today } = useLocale()
  const [range, setRange] = useState<Range>('thisMonth')
  const [custom, setCustom] = useState(periodRange('thisMonth', today))
  const [format, setFormat] = useState<'xlsx' | 'pdf' | 'csv'>('xlsx')
  const [busy, setBusy] = useState(false)
  const formats = [{ value: 'xlsx', label: 'Excel' }, { value: 'pdf', label: 'PDF' }, { value: 'csv', label: 'CSV' }] as const
  const download = async () => {
    const dates = range === 'custom' ? custom : range === 'allTime' ? undefined : periodRange(range, today)
    if (dates && dates.from > dates.to) return showToast({ kind: 'error', text: t('err.dateOrder') })
    setBusy(true)
    try {
      await downloadExport(format, dates?.from, dates?.to)
      showToast({ kind: 'ok', text: t('settings.exported', { format: formats.find((item) => item.value === format)?.label ?? '' }) })
    } catch {
      showToast({ kind: 'error', text: t('settings.exportFailed') })
    } finally {
      setBusy(false)
    }
  }
  return (
    <Section title={t('settings.export')}>
      <Card className="flex flex-col gap-2 px-5 py-4">
        <Setting label={t('tx.time')}>
          <Select label={t('tx.time')} value={range} onChange={(value) => setRange(value as Range)} className={white}>
            {(['thisMonth', 'lastMonth', 'thisYear', 'allTime', 'custom'] as const).map((value) => <option key={value} value={value}>{t(`tx.${value}`)}</option>)}
          </Select>
        </Setting>
        {range === 'custom' && (
          <div className="grid grid-cols-2 gap-3 pb-2 **:[input]:bg-white">
            <DateField label={t('common.from')} value={custom.from} onChange={(from) => setCustom({ ...custom, from })} />
            <DateField label={t('common.to')} value={custom.to} onChange={(to) => setCustom({ ...custom, to })} />
          </div>
        )}
        <Setting label={t('settings.format')}><Segmented label={t('settings.format')} options={formats} value={format} onChange={setFormat} className="bg-white" /></Setting>
        <Button size="large" className="mt-2" disabled={busy} onClick={download}>{t('settings.exportFile')}</Button>
      </Card>
    </Section>
  )
}
