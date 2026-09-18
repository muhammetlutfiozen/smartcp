import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { KeyRound, ShieldOff, BadgeCheck } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { dateTime } from '@/lib/format'
import { t } from '@/i18n'
import { PageHeader } from '@/layouts/Shell'
import { DataTable, type Column } from '@/components/DataTable'
import { useList, useListState } from '@/hooks/useList'
import { useAuth } from '@/hooks/useAuth'
import { Badge, Button, Card, Field, Input, Modal, useToast } from '@/components/ui'

interface User {
  id: number
  email: string
  first_name: string
  last_name: string
  email_verified: boolean
  two_factor_enabled: boolean
  last_login_at: string | null
  created_at: string
}

/** Users manages login accounts: the people who sign in, as distinct from the
 *  client accounts they own. */
export default function AdminUsers() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { can } = useAuth()
  const state = useListState('-created_at')
  const { rows, meta, loading } = useList<User>('admin-users', '/admin/users', state)
  const [resetting, setResetting] = useState<User | null>(null)
  const [password, setPassword] = useState('')

  const refresh = () => void queryClient.invalidateQueries({ queryKey: ['admin-users'] })

  const update = useMutation({
    mutationFn: ({ id, body }: { id: number; body: Record<string, unknown> }) =>
      api.post(`/admin/users/${id}`, body),
    onSuccess: () => {
      toast.success(t('Kullanıcı güncellendi'))
      refresh()
    },
    onError: (error) => toast.error(t('Güncellenemedi'), error instanceof ApiError ? error.message : ''),
  })

  const reset = useMutation({
    mutationFn: () => api.post(`/admin/users/${resetting?.id}/password`, { password }),
    onSuccess: () => {
      toast.success(t('Parola güncellendi'))
      setResetting(null)
      setPassword('')
    },
    onError: (error) => toast.error(t('Güncellenemedi'), error instanceof ApiError ? error.message : ''),
  })

  const columns: Column<User>[] = [
    {
      key: 'email', header: t('E-posta'), sortable: true,
      render: (row) => (
        <div>
          <p className="font-medium">{row.email}</p>
          <p className="muted-text text-xs">{[row.first_name, row.last_name].filter(Boolean).join(' ')}</p>
        </div>
      ),
    },
    {
      key: 'flags', header: t('Durum'),
      render: (row) => (
        <div className="flex flex-wrap gap-1">
          <Badge tone={row.email_verified ? 'success' : 'warning'}>
            {row.email_verified ? t('Doğrulandı') : t('Doğrulanmadı')}
          </Badge>
          {row.two_factor_enabled && <Badge tone="info">{t('2FA')}</Badge>}
        </div>
      ),
    },
    { key: 'last_login_at', header: t('Son giriş'), sortable: true, render: (row) => <span className="text-sm">{row.last_login_at ? dateTime(row.last_login_at) : '—'}</span> },
    { key: 'created_at', header: t('Kayıt'), sortable: true, render: (row) => <span className="text-sm">{dateTime(row.created_at)}</span> },
    {
      key: 'actions', header: '', align: 'right',
      render: (row) => can('clients.edit') ? (
        <div className="flex justify-end gap-1">
          {!row.email_verified && (
            <Button variant="ghost" size="sm" title={t('E-postayı doğrulanmış işaretle')} onClick={() => update.mutate({ id: row.id, body: { email_verified: true } })}>
              <BadgeCheck className="size-4" />
            </Button>
          )}
          {row.two_factor_enabled && (
            <Button variant="ghost" size="sm" title={t('İki aşamalı doğrulamayı sıfırla')} onClick={() => update.mutate({ id: row.id, body: { reset_two_factor: true } })}>
              <ShieldOff className="size-4" />
            </Button>
          )}
          <Button variant="ghost" size="sm" title={t('Parola belirle')} onClick={() => setResetting(row)}>
            <KeyRound className="size-4" />
          </Button>
        </div>
      ) : null,
    },
  ]

  return (
    <>
      <PageHeader title={t('Kullanıcıları Yönet')} description={t('Panele giriş yapan hesaplar; bir kullanıcı birden fazla müşteri hesabına erişebilir.')} />
      <Card>
        <div className="border-b border-[var(--border)] p-4">
          <Input type="search" placeholder={t('E-posta veya ad…')} value={state.search} onChange={(event) => state.setSearch(event.target.value)} />
        </div>
        <DataTable columns={columns} rows={rows} loading={loading} meta={meta} onPageChange={state.setPage} sort={state.sort} onSortChange={state.setSort} rowKey={(row) => row.id} empty={{ title: t('Kullanıcı yok') }} dense />
      </Card>

      <Modal open={resetting !== null} onClose={() => setResetting(null)} title={t('Parola belirle')} description={resetting?.email}
        footer={<><Button variant="outline" onClick={() => setResetting(null)}>{t('Vazgeç')}</Button><Button loading={reset.isPending} disabled={password.length < 8} onClick={() => reset.mutate()}>{t('Kaydet')}</Button></>}>
        <Field label={t('Yeni parola')} hint={t('En az 8 karakter. Kullanıcının açık oturumları kapatılır.')}>
          <Input type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="new-password" />
        </Field>
      </Modal>
    </>
  )
}
