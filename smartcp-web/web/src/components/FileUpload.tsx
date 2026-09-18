import { useRef, useState } from 'react'
import { Paperclip, X } from 'lucide-react'
import { ApiError, tokens } from '@/lib/api'
import { Button, Spinner, useToast } from '@/components/ui'
import { t } from '@/i18n'

export interface UploadedAttachment {
  id: number
  filename: string
  size: number
}

/** upload posts one file as multipart/form-data. The shared api helper always
 *  sends JSON, so this endpoint needs its own fetch. */
async function upload(file: File, scope: 'client' | 'admin'): Promise<UploadedAttachment> {
  const body = new FormData()
  body.append('file', file)

  const headers: Record<string, string> = {}
  const access = tokens.access
  if (access) headers.Authorization = `Bearer ${access}`

  const response = await fetch(`/api/v1/${scope}/files`, { method: 'POST', headers, body })
  const text = await response.text()
  const parsed = text ? JSON.parse(text) : null
  if (!response.ok) {
    throw new ApiError(response.status, parsed, response.statusText)
  }
  return parsed.data as UploadedAttachment
}

function readableSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

/** FileUpload collects ticket attachments before the ticket or reply is sent.
 *  Each file is stored immediately and linked by id when the form submits. */
export function FileUpload({
  attachments,
  onChange,
  id = 'file-upload',
  scope = 'client',
}: {
  attachments: UploadedAttachment[]
  onChange: (attachments: UploadedAttachment[]) => void
  id?: string
  scope?: 'client' | 'admin'
}) {
  const toast = useToast()
  const inputRef = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)

  async function handleFiles(files: FileList | null) {
    if (!files || files.length === 0) return
    setBusy(true)
    const added: UploadedAttachment[] = []
    for (const file of Array.from(files)) {
      try {
        added.push(await upload(file, scope))
      } catch (error) {
        toast.error(
          t('{0} yüklenemedi', { 0: file.name }),
          error instanceof ApiError ? error.message : '',
        )
      }
    }
    if (added.length > 0) onChange([...attachments, ...added])
    setBusy(false)
    if (inputRef.current) inputRef.current.value = ''
  }

  return (
    <div className="space-y-2">
      <input
        ref={inputRef}
        id={id}
        type="file"
        multiple
        className="sr-only"
        onChange={(event) => handleFiles(event.target.files)}
      />
      <Button
        type="button"
        variant="secondary"
        size="sm"
        disabled={busy}
        onClick={() => inputRef.current?.click()}
      >
        {busy ? <Spinner className="size-4" /> : <Paperclip className="size-4" />}
        {t('Dosya ekle')}</Button>

      {attachments.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {attachments.map((attachment) => (
            <li
              key={attachment.id}
              className="flex items-center gap-2 rounded-full border border-[var(--border)] px-3 py-1 text-xs"
            >
              <Paperclip className="size-3" />
              <span className="max-w-40 truncate">{attachment.filename}</span>
              <span className="muted-text">{readableSize(attachment.size)}</span>
              <button
                type="button"
                aria-label={t('{0} ekini kaldır', { 0: attachment.filename })}
                onClick={() =>
                  onChange(attachments.filter((item) => item.id !== attachment.id))
                }
                className="text-[var(--danger)]"
              >
                <X className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
