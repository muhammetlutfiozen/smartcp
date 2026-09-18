import { Link } from 'react-router-dom'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { Badge, Card, Select } from '@/components/ui'
import { date, money } from '@/lib/format'
import { cycleLabel, status } from '@/lib/status'

interface ServiceAddon {
  id: number
  status: string
  billing_cycle: string
  recurring: string
  next_due_date: string | null
  addon?: { name: string }
  service?: { id: number; domain: string; currency: string; client?: { id: number; first_name: string; last_name: string; company_name: string } }
}

/** ServiceAddons lists every addon sold on top of a service. */
export default function AdminServiceAddons() {
  const state = useListState('-id')
  const { rows, meta, loading } = useList<ServiceAddon>('admin-service-addons', '/admin/service-addons', state)

  const columns: Column<ServiceAddon>[] = [
    { key: 'addon', header: t('Eklenti'), render: (row) => <span className="font-medium">{row.addon?.name ?? '—'}</span> },
    {
      key: 'service', header: t('Hizmet'),
      render: (row) => row.service ? <Link className="text-[var(--primary)] hover:underline" to={`/admin/services/${row.service.id}`}>{row.service.domain || `#${row.service.id}`}</Link> : '—',
    },
    {
      key: 'client', header: t('Müşteri'),
      render: (row) => {
        const client = row.service?.client
        if (!client) return '—'
        const name = client.company_name || [client.first_name, client.last_name].filter(Boolean).join(' ')
        return <Link className="hover:underline" to={`/admin/clients/${client.id}`}>{name}</Link>
      },
    },
    { key: 'billing_cycle', header: t('Dönem'), render: (row) => <span className="text-sm">{cycleLabel(row.billing_cycle)}</span> },
    { key: 'recurring', header: t('Tutar'), align: 'right', render: (row) => <span className="tabular text-sm">{money(row.recurring, row.service?.currency)}</span> },
    { key: 'next_due_date', header: t('Sonraki ödeme'), sortable: true, render: (row) => <span className="text-sm">{row.next_due_date ? date(row.next_due_date) : '—'}</span> },
    { key: 'status', header: t('Durum'), sortable: true, render: (row) => { const info = status('service', row.status); return <Badge tone={info.tone} dot>{info.label}</Badge> } },
  ]

  return (
    <>
      <PageHeader title={t('Hizmet Eklentileri')} description={t('Hizmetlere satılan ek paketler.')} />
      <Card>
        <div className="flex gap-3 border-b border-[var(--border)] p-4">
          <Select value={state.filters.status ?? ''} onChange={(event) => state.setFilter('status', event.target.value)} className="w-48">
            <option value="">{t('Tüm durumlar')}</option>
            <option value="active">{t('Aktif')}</option>
            <option value="pending">{t('Beklemede')}</option>
            <option value="suspended">{t('Askıda')}</option>
            <option value="terminated">{t('Sonlandırıldı')}</option>
            <option value="cancelled">{t('İptal')}</option>
          </Select>
        </div>
        <DataTable columns={columns} rows={rows} loading={loading} meta={meta} onPageChange={state.setPage} sort={state.sort} onSortChange={state.setSort} rowKey={(row) => row.id} empty={{ title: t('Eklenti yok') }} dense />
      </Card>
    </>
  )
}
