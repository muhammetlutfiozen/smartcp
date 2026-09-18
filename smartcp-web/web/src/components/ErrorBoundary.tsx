import { Component, type ErrorInfo, type ReactNode } from 'react'
import { AlertTriangle } from 'lucide-react'
import { Button } from '@/components/ui'
import { t } from '@/i18n'

interface Props {
  children: ReactNode
  /** resetKey remounts the boundary when it changes, so navigating to another
   *  page after a crash gives that page a clean start. */
  resetKey?: string
}

interface State {
  error: Error | null
}

/** ErrorBoundary keeps one broken screen from taking the whole panel with it.
 *  Without it a render error leaves a blank page and no way to navigate. */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: Error): State {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(t('Sayfa hatası'), error, info.componentStack)
  }

  componentDidUpdate(previous: Props) {
    if (previous.resetKey !== this.props.resetKey && this.state.error) {
      this.setState({ error: null })
    }
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <div className="mx-auto max-w-lg px-6 py-16 text-center">
        <div className="mx-auto mb-4 flex size-12 items-center justify-center rounded-full bg-[var(--danger-bg)] text-[var(--danger)]">
          <AlertTriangle className="size-6" />
        </div>
        <h2 className="text-lg font-semibold">{t('Bu sayfa görüntülenirken bir hata oluştu')}</h2>
        <p className="muted-text mt-2 text-sm">
          {t('Sorun kaydedildi. Sayfayı yenileyebilir ya da başka bir bölüme geçebilirsiniz.')}</p>
        <p className="mt-3 rounded-lg bg-[var(--surface-2)] px-3 py-2 text-left font-mono text-xs">
          {this.state.error.message}
        </p>
        <div className="mt-5 flex justify-center gap-2">
          <Button variant="outline" onClick={() => this.setState({ error: null })}>
            {t('Tekrar dene')}</Button>
          <Button onClick={() => window.location.reload()}>{t('Sayfayı yenile')}</Button>
        </div>
      </div>
    )
  }
}
