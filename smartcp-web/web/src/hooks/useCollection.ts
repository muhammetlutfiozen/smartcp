import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, api } from '@/lib/api'
import { useToast } from '@/components/ui'
import { t } from '@/i18n'

/** useCollection wires one admin CRUD collection to its endpoint. The admin API
 *  is uniform: GET lists, POST saves (create or update by id) and DELETE /:id
 *  removes, so every settings-style screen can share this. */
export function useCollection<T extends { id: number }>(
  key: string,
  path: string,
  query: Record<string, string | number> = {},
) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const invalidate = () => void queryClient.invalidateQueries({ queryKey: ['admin', key] })

  const list = useQuery({
    queryKey: ['admin', key, query],
    queryFn: async () => {
      const envelope = await api.get<T[]>(path, { per_page: 200, ...query })
      return envelope.data ?? []
    },
  })

  const save = useMutation({
    mutationFn: (record: Partial<T>) => api.post<T>(path, record),
    onSuccess: () => {
      toast.success(t('Kaydedildi'))
      invalidate()
    },
    onError: (error) =>
      toast.error(t('Kaydedilemedi'), error instanceof ApiError ? error.message : ''),
  })

  const remove = useMutation({
    mutationFn: (id: number) => api.delete(`${path}/${id}`),
    onSuccess: () => {
      toast.success(t('Silindi'))
      invalidate()
    },
    onError: (error) =>
      toast.error(t('Silinemedi'), error instanceof ApiError ? error.message : ''),
  })

  return { list, save, remove, rows: list.data ?? [], loading: list.isLoading, invalidate }
}
