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
  const [tab, setTab] = useState(canExport ? 'disa-aktarim' : 'toplu-eposta')

  return (
    <>
      <PageHeader
        title="Araçlar"
        description="Veri dışa aktarımı ve toplu e-posta gönderimi."
      />
      <Card>
        <Tabs
          tabs={[
            ...(canExport ? [{ id: 'disa-aktarim', label: 'Dışa aktarım' }] : []),
            ...(canMail ? [{ id: 'toplu-eposta', label: 'Toplu e-posta' }] : []),
          ]}
          active={tab}
          onChange={setTab}
        />
        {tab === 'disa-aktarim' && canExport && <ExportPanel />}
        {tab === 'toplu-eposta' && canMail && <CampaignPanel />}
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
      toast.success('Dosya indirildi', `${dataset.label} dışa aktarıldı.`)
    } catch (error) {
      toast.error('Dışa aktarılamadı', error instanceof ApiError ? error.message : '')
    } finally {
      setBusy('')
    }
  }

  return (
    <>
      <CardHeader
        title="CSV dışa aktarım"
        description="Noktalı virgülle ayrılmış, Excel'in Türkçe kurulumuyla uyumlu dosya."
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
              <Download className="size-4" /> İndir
            </Button>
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
      toast.error('Alıcı sayısı alınamadı', error instanceof ApiError ? error.message : ''),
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
        toast.success('Test gönderildi', `${testTo} adresine iletildi.`)
        return
      }
      toast.success(
        'Gönderim başlatıldı',
        `${data.recipients} alıcıya arka planda gönderiliyor.`,
      )
    },
    onError: (error) =>
      toast.error('Gönderilemedi', error instanceof ApiError ? error.message : ''),
  })

  const set = <K extends keyof AudienceFilter>(key: K, value: AudienceFilter[K]) => {
    setFilter((current) => ({ ...current, [key]: value }))
    setAudience(null)
  }

  return (
    <>
      <CardHeader
        title="Toplu e-posta"
        description="Şablon değişkenleri kullanılabilir: {$client_name}, {$client_email}."
      />
      <CardBody className="space-y-6">
        <section className="space-y-3">
          <h3 className="data-label">Alıcı kitlesi</h3>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field label="Müşteri durumu" htmlFor="mm-status">
              <Select
                id="mm-status"
                value={filter.status}
                onChange={(event) => set('status', event.target.value)}
              >
                <option value="active">Aktif</option>
                <option value="inactive">Pasif</option>
                <option value="closed">Kapalı</option>
              </Select>
            </Field>
            <Field label="Müşteri grubu" htmlFor="mm-group">
              <Select
                id="mm-group"
                value={String(filter.group_id)}
                onChange={(event) => set('group_id', Number(event.target.value))}
              >
                <option value="0">Tümü</option>
                {(groups ?? []).map((group) => (
                  <option key={group.id} value={group.id}>
                    {group.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Ülke" htmlFor="mm-country">
              <Select
                id="mm-country"
                value={filter.country}
                onChange={(event) => set('country', event.target.value)}
              >
                <option value="">Tümü</option>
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
              label="Yalnızca aktif hizmeti olanlar"
              checked={filter.has_active_services}
              onChange={(event) => set('has_active_services', event.target.checked)}
            />
            <Checkbox
              label="Yalnızca gecikmiş faturası olanlar"
              checked={filter.has_overdue_invoices}
              onChange={(event) => set('has_overdue_invoices', event.target.checked)}
            />
            <Checkbox
              label="Yalnızca pazarlama izni verenler"
              description="Tanıtım içerikleri için zorunludur."
              checked={filter.opted_in_only}
              onChange={(event) => set('opted_in_only', event.target.checked)}
            />
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Button variant="secondary" size="sm" loading={count.isPending} onClick={() => count.mutate()}>
              <Users className="size-4" /> Alıcı sayısını hesapla
            </Button>
            {audience !== null && (
              <Badge tone={audience > 0 ? 'info' : 'warning'}>{audience} alıcı</Badge>
            )}
          </div>
        </section>

        <section className="space-y-4 border-t border-[var(--border)] pt-5">
          <h3 className="data-label">İleti</h3>
          <Field label="Konu" htmlFor="mm-subject" required>
            <Input
              id="mm-subject"
              value={subject}
              onChange={(event) => setSubject(event.target.value)}
            />
          </Field>
          <Field label="İçerik (HTML)" htmlFor="mm-body" required>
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
          <Field label="Test adresi" htmlFor="mm-test" className="w-full max-w-xs">
            <Input
              id="mm-test"
              type="email"
              value={testTo}
              onChange={(event) => setTestTo(event.target.value)}
              placeholder="siz@ornek.com"
            />
          </Field>
          <Button
            variant="secondary"
            disabled={!subject || !body || !testTo}
            loading={send.isPending && send.variables === true}
            onClick={() => send.mutate(true)}
          >
            Test gönder
          </Button>
          <Button
            variant="accent"
            disabled={!subject || !body || audience === null || audience === 0}
            loading={send.isPending && send.variables === false}
            onClick={() => send.mutate(false)}
          >
            <Send className="size-4" /> Kitleye gönder
          </Button>
          {audience === null && (
            <p className="muted-text text-sm">
              Göndermeden önce alıcı sayısını hesaplayın.
            </p>
          )}
        </section>
      </CardBody>
    </>
  )
}
