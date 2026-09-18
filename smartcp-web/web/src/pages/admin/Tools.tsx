import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Download, Send, Users } from 'lucide-react'
import { PageHeader } from '@/layouts/Shell'
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  Checkbox,
  Field,
  Input,
  Select,
  Tabs,
  Textarea,
  useToast,
} from '@/components/ui'
import { ApiError, api, download, fetchData } from '@/lib/api'
import { COUNTRIES } from '@/lib/countries'
import { useAuth } from '@/hooks/useAuth'
import { t } from '@/i18n'

interface Dataset {
  key: string
  label: string
}

interface ClientGroup {
  id: number
  name: string
}

interface AudienceFilter {
  status: string
  group_id: number
  country: string
  has_active_services: boolean
  has_overdue_invoices: boolean
  opted_in_only: boolean
}

interface CampaignResult {
  recipients: number
  sent: number
  failed: number
  preview: boolean
}

const BLANK_FILTER: AudienceFilter = {
  status: 'active',
  group_id: 0,
  country: '',
  has_active_services: false,
  has_overdue_invoices: false,
  opted_in_only: true,
}

export default function AdminTools() {
  const { can } = useAuth()
  const canExport = can('tools.export')
  const canMail = can('tools.mass_mail')
  const [tab, setTab] = useState(canExport ? 'exports' : 'mass-mail')

  return (
    <>
      <PageHeader
        title={t('Araçlar')}
        description={t('Veri dışa aktarımı ve toplu e-posta gönderimi.')}
      />
      <Card>
        <Tabs
          tabs={[
            ...(canExport ? [{ id: 'exports', label: t('Dışa aktarım') }] : []),
            ...(canMail ? [{ id: 'mass-mail', label: t('Toplu e-posta') }] : []),
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'exports' && canExport && <ExportPanel />}
        {tab === 'mass-mail' && canMail && <CampaignPanel />}
      </Card>
    </>
  )
}

function ExportPanel() {
  const toast = useToast()
  const [busy, setBusy] = useState('')

  const { data } = useQuery({
    queryKey: ['admin', 'exports'],
    queryFn: () => fetchData<Dataset[]>('/admin/exports'),
  })

  async function run(dataset: Dataset) {
    setBusy(dataset.key)
    try {
      await download(`/admin/exports/${dataset.key}`)
      toast.success(t('Dosya indirildi'), t('{0} dışa aktarıldı.', { 0: dataset.label }))
    } catch (error) {
      toast.error(t('Dışa aktarılamadı'), error instanceof ApiError ? error.message : '')
    } finally {
      setBusy('')
    }
  }

  return (
    <>
      <CardHeader
        title={t('CSV dışa aktarım')}
        description={t('Noktalı virgülle ayrılmış, Excel\'in Türkçe kurulumuyla uyumlu dosya.')}
      />
      <CardBody className="grid gap-3 sm:grid-cols-2">
        {(data ?? []).map((dataset) => (
          <div
            key={dataset.key}
            className="flex items-center justify-between gap-3 rounded-lg border border-[var(--border)] p-4"
          >
            <span className="font-medium">{dataset.label}</span>
            <Button
              variant="secondary"
              size="sm"
              loading={busy === dataset.key}
              onClick={() => run(dataset)}
            >
              <Download className="size-4" /> {t('İndir')}</Button>
          </div>
        ))}
      </CardBody>
    </>
  )
}

function CampaignPanel() {
  const toast = useToast()
  const [filter, setFilter] = useState<AudienceFilter>({ ...BLANK_FILTER })
  const [subject, setSubject] = useState('')
  const [body, setBody] = useState('')
  const [testTo, setTestTo] = useState('')
  const [audience, setAudience] = useState<number | null>(null)

  const { data: groups } = useQuery({
    queryKey: ['admin', 'client-groups'],
    queryFn: () => fetchData<ClientGroup[]>('/admin/client-groups'),
  })

  const count = useMutation({
    mutationFn: () => api.post<{ recipients: number }>('/admin/campaigns/audience', filter),
    onSuccess: ({ data }) => setAudience(data.recipients),
    onError: (error) =>
      toast.error(t('Alıcı sayısı alınamadı'), error instanceof ApiError ? error.message : ''),
  })

  const send = useMutation({
    mutationFn: (testOnly: boolean) =>
      api.post<CampaignResult>('/admin/campaigns/send', {
        subject,
        body,
        filter,
        test_only: testOnly,
        test_to: testOnly ? testTo : '',
      }),
    onSuccess: ({ data }) => {
      if (data.preview) {
        toast.success(t('Test gönderildi'), `${testTo} adresine iletildi.`)
        return
      }
      toast.success(
        t('Gönderim başlatıldı'),
        t('{0} alıcıya arka planda gönderiliyor.', { 0: data.recipients }),
      )
    },
    onError: (error) =>
      toast.error(t('Gönderilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const set = <K extends keyof AudienceFilter>(key: K, value: AudienceFilter[K]) => {
    setFilter((current) => ({ ...current, [key]: value }))
    setAudience(null)
  }

  return (
    <>
      <CardHeader
        title={t('Toplu e-posta')}
        description={t('Şablon değişkenleri kullanılabilir: {$client_name}, {$client_email}.')}
      />
      <CardBody className="space-y-6">
        <section className="space-y-3">
          <h3 className="data-label">{t('Alıcı kitlesi')}</h3>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field label={t('Müşteri durumu')} htmlFor="mm-status">
              <Select
                id="mm-status"
                value={filter.status}
                onChange={(event) => set('status', event.target.value)}
              >
                <option value="active">{t('Aktif')}</option>
                <option value="inactive">{t('Pasif')}</option>
                <option value="closed">{t('Kapalı')}</option>
              </Select>
            </Field>
            <Field label={t('Müşteri grubu')} htmlFor="mm-group">
              <Select
                id="mm-group"
                value={String(filter.group_id)}
                onChange={(event) => set('group_id', Number(event.target.value))}
              >
                <option value="0">{t('Tümü')}</option>
                {(groups ?? []).map((group) => (
                  <option key={group.id} value={group.id}>
                    {group.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t('Ülke')} htmlFor="mm-country">
              <Select
                id="mm-country"
                value={filter.country}
                onChange={(event) => set('country', event.target.value)}
              >
                <option value="">{t('Tümü')}</option>
                {COUNTRIES.map((country) => (
                  <option key={country.code} value={country.code}>
                    {country.name}
                  </option>
                ))}
              </Select>
            </Field>
          </div>

          <div className="grid gap-2 sm:grid-cols-3">
            <Checkbox
              label={t('Yalnızca aktif hizmeti olanlar')}
              checked={filter.has_active_services}
              onChange={(event) => set('has_active_services', event.target.checked)}
            />
            <Checkbox
              label={t('Yalnızca gecikmiş faturası olanlar')}
              checked={filter.has_overdue_invoices}
              onChange={(event) => set('has_overdue_invoices', event.target.checked)}
            />
            <Checkbox
              label={t('Yalnızca pazarlama izni verenler')}
              description={t('Tanıtım içerikleri için zorunludur.')}
              checked={filter.opted_in_only}
              onChange={(event) => set('opted_in_only', event.target.checked)}
            />
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Button variant="secondary" size="sm" loading={count.isPending} onClick={() => count.mutate()}>
              <Users className="size-4" /> {t('Alıcı sayısını hesapla')}</Button>
            {audience !== null && (
              <Badge tone={audience > 0 ? 'info' : 'warning'}>{audience} {t('alıcı')}</Badge>
            )}
          </div>
        </section>

        <section className="space-y-4 border-t border-[var(--border)] pt-5">
          <h3 className="data-label">{t('İleti')}</h3>
          <Field label={t('Konu')} htmlFor="mm-subject" required>
            <Input
              id="mm-subject"
              value={subject}
              onChange={(event) => setSubject(event.target.value)}
            />
          </Field>
          <Field label={t('İçerik (HTML)')} htmlFor="mm-body" required>
            <Textarea
              id="mm-body"
              rows={12}
              className="font-mono text-xs"
              value={body}
              onChange={(event) => setBody(event.target.value)}
            />
          </Field>
        </section>

        <section className="flex flex-wrap items-end gap-3 border-t border-[var(--border)] pt-5">
          <Field label={t('Test adresi')} htmlFor="mm-test" className="w-full max-w-xs">
            <Input
              id="mm-test"
              type="email"
              value={testTo}
              onChange={(event) => setTestTo(event.target.value)}
              placeholder={t('siz@ornek.com')}
            />
          </Field>
          <Button
            variant="secondary"
            disabled={!subject || !body || !testTo}
            loading={send.isPending && send.variables === true}
            onClick={() => send.mutate(true)}
          >
            {t('Test gönder')}</Button>
          <Button
            variant="accent"
            disabled={!subject || !body || audience === null || audience === 0}
            loading={send.isPending && send.variables === false}
            onClick={() => send.mutate(false)}
          >
            <Send className="size-4" /> {t('Kitleye gönder')}</Button>
          {audience === null && (
            <p className="muted-text text-sm">
              {t('Göndermeden önce alıcı sayısını hesaplayın.')}</p>
          )}
        </section>
      </CardBody>
    </>
  )
}
