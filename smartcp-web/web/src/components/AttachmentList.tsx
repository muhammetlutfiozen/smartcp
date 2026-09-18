import { useState } from 'react'
import { Paperclip } from 'lucide-react'
import { ApiError, download } from '@/lib/api'
import { useToast } from '@/components/ui'
import { t } from '@/i18n'

export interface Attachment {
  id: number
  filename: string
  size: number
  mime_type: string
}

function readableSize(bytes: number): string {
  if (!bytes) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

/** AttachmentList renders the files on a ticket message. Downloads go through
 *  the authenticated API, so a plain link would not work. */
export function AttachmentList({
  attachments,
  scope = 'client',
}: {
  attachments: Attachment[] | null | undefined
  scope?: 'client' | 'admin'
}) {
  const toast = useToast()
  const [busy, setBusy] = useState(0)

  const files = attachments ?? []
  if (files.length === 0) return null

  async function fetchFile(file: Attachment) {
    setBusy(file.id)
    try {
      await download(`/${scope === 'admin' ? 'admin' : 'client'}/files/${file.id}`)
    } catch (error) {
      toast.error(t('Dosya indirilemedi'), error instanceof ApiError ? error.message : '')
    } finally {
      setBusy(0)
    }
  }

  return (
    <div className="flex flex-wrap gap-2 border-t border-[var(--border)] px-5 py-3">
      {files.map((file) => (
        <button
          key={file.id}
          type="button"
          disabled={busy === file.id}
          onClick={() => fetchFile(file)}
          className="flex items-center gap-1.5 rounded-full border border-[var(--border)] px-3 py-1 text-xs transition-colors hover:bg-[var(--muted)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] disabled:opacity-60"
        >
          <Paperclip className="size-3" />
          <span className="max-w-48 truncate">{file.filename}</span>
          {file.size > 0 && <span className="muted-text">{readableSize(file.size)}</span>}
        </button>
      ))}
    </div>
  )
}
