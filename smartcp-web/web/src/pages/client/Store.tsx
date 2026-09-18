import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Check, Search, ShoppingCart, Globe, Plus } from 'lucide-react'
import { fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { cycleLabel } from '@/lib/status'
import { PageHeader } from '@/layouts/Shell'
import { cn } from '@/lib/cn'
import { useCart } from '@/hooks/useCart'
import {
  Badge, Button, Card, CardBody, CardHeader, Input, LoadingBlock,
  Select, Spinner, useToast,
} from '@/components/ui'
import { t } from '@/i18n'

interface CyclePrice {
  cycle: string
  label: string
  recurring: string
  setup: string
  monthly_equivalent: string
}

interface CatalogueProduct {
  id: number
  name: string
  short_description: string
  features: string[] | null
  featured: boolean
  free_domain: string
  pricing: Record<string, CyclePrice>
}

interface CatalogueGroup {
  group: { id: number; name: string; headline: string; tagline: string }
  products: CatalogueProduct[]
}

interface DomainResult {
  domain: string
  tld: string
  available: boolean
  premium: boolean
  register_price: string
  currency: string
  reason?: string
}

export default function ClientStore() {
  const [cycle, setCycle] = useState('annually')
  const cart = useCart()

  const { data, isLoading } = useQuery({
    queryKey: ['store', 'catalogue'],
    queryFn: () => fetchData<CatalogueGroup[]>('/store/catalogue'),
  })

  return (
    <>
      <PageHeader
        title={t('Yeni Sipariş')}
        description={t('Paketlerimizi inceleyin ve alan adınızı bulun.')}
        actions={
          <Link
            to="/panel/cart"
            className={cn(
              'inline-flex h-10 items-center gap-2 rounded-lg px-4 text-sm font-medium transition-colors',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]',
              cart.count > 0
                ? 'bg-[var(--accent)] text-white hover:opacity-90'
                : 'border border-[var(--border)] hover:bg-[var(--muted)]',
            )}
          >
            <ShoppingCart className="size-4" />
            {t('Sepet')}{cart.count > 0 ? ` (${cart.count})` : ''}
          </Link>
        }
      />

      <DomainSearchPanel />

      <TLDPricing />

      <div className="mt-8 mb-4 flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-lg font-semibold">{t('Hosting paketleri')}</h2>
        <div className="w-48">
          <label htmlFor="cycle" className="sr-only">
            {t('Faturalama dönemi')}</label>
          <Select id="cycle" value={cycle} onChange={(event) => setCycle(event.target.value)}>
            <option value="monthly">{t('Aylık')}</option>
            <option value="quarterly">{t('3 Aylık')}</option>
            <option value="semiannually">{t('6 Aylık')}</option>
            <option value="annually">{t('Yıllık')}</option>
            <option value="biennially">{t('2 Yıllık')}</option>
          </Select>
        </div>
      </div>

      {isLoading && (
        <Card>
          <LoadingBlock rows={6} />
        </Card>
      )}

      {data?.map((group) => (
        <section key={group.group.id} className="mb-10">
          {group.group.headline && (
            <div className="mb-4">
              <h3 className="text-base font-semibold">{group.group.headline}</h3>
              {group.group.tagline && (
                <p className="muted-text text-sm">{group.group.tagline}</p>
              )}
            </div>
          )}
          <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
            {(group.products ?? []).map((product) => (
              <PlanCard key={product.id} product={product} cycle={cycle} />
            ))}
          </div>
        </section>
      ))}
    </>
  )
}

function PlanCard({ product, cycle }: { product: CatalogueProduct; cycle: string }) {
  const navigate = useNavigate()
  const price = product.pricing[cycle]

  if (!price) {
    return (
      <Card className="p-5">
        <h4 className="font-semibold">{product.name}</h4>
        <p className="muted-text mt-2 text-sm">{t('Bu dönem için fiyat tanımlı değil.')}</p>
      </Card>
    )
  }

  return (
    <Card
      className={cn(
        'flex flex-col transition-shadow hover:shadow-lg',
        product.featured && 'ring-2 ring-[var(--primary)]',
      )}
    >
      <div className="p-5">
        <div className="flex items-start justify-between gap-2">
          <h4 className="text-lg font-semibold">{product.name}</h4>
          {product.featured && <Badge tone="brand">{t('Popüler')}</Badge>}
        </div>
        {product.short_description && (
          <p className="muted-text mt-1 text-sm">{product.short_description}</p>
        )}

        <div className="mt-5">
          <span className="tabular text-3xl font-semibold">{money(price.recurring)}</span>
          <span className="muted-text ml-1.5 text-sm">/ {cycleLabel(cycle)}</span>
          {cycle !== 'monthly' && (
            <p className="muted-text mt-1 text-xs">
              {t('Aylık')}{' '}{money(price.monthly_equivalent)} {t('karşılığı')}</p>
          )}
          {Number(price.setup) > 0 && (
            <p className="muted-text mt-1 text-xs">+ {money(price.setup)} {t('kurulum')}</p>
          )}
        </div>

        {product.features && product.features.length > 0 && (
          <ul className="mt-5 space-y-2">
            {(product.features ?? []).map((feature) => (
              <li key={feature} className="flex items-start gap-2 text-sm">
                <Check className="mt-0.5 size-4 shrink-0 text-[var(--success)]" />
                {feature}
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="mt-auto border-t border-[var(--border)] p-5">
        <Button
          className="w-full justify-center"
          variant={product.featured ? 'accent' : 'primary'}
          onClick={() => navigate(`/panel/store/product/${product.id}`)}
        >
          <ShoppingCart className="size-4" />
          {t('Yapılandır ve seç')}</Button>
      </div>
    </Card>
  )
}

function DomainSearchPanel() {
  const cart = useCart()
  const toast = useToast()
  const [query, setQuery] = useState('')
  const [submitted, setSubmitted] = useState('')

  function addDomain(result: DomainResult) {
    cart.add({
      type: 'domain_register',
      domain: result.domain,
      years: 1,
      label: result.domain,
    })
    toast.success(t('Sepete eklendi'), t('{0} · 1 yıl', { 0: result.domain }))
  }

  const { data, isFetching } = useQuery({
    queryKey: ['domain-search', submitted],
    queryFn: () => fetchData<DomainResult[]>('/domains/search', { q: submitted }),
    enabled: submitted.length > 1,
  })

  return (
    <Card>
      <CardHeader
        title={t('Alan adı arayın')}
        description={t('Hayalinizdeki alan adı müsait mi, hemen kontrol edin.')}
      />
      <CardBody className="space-y-4">
        <form
          className="flex flex-wrap gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            setSubmitted(query.trim())
          }}
        >
          <div className="min-w-[16rem] flex-1">
            <label htmlFor="domain-query" className="sr-only">
              {t('Aranacak alan adı')}</label>
            <Input
              id="domain-query"
              value={query}
              placeholder={t('ornek.com veya ornek')}
              onChange={(event) => setQuery(event.target.value)}
            />
          </div>
          <Button type="submit" loading={isFetching}>
            <Search className="size-4" />
            {t('Ara')}</Button>
        </form>

        {isFetching && (
          <div className="flex items-center gap-2">
            <Spinner />
            <span className="muted-text text-sm">{t('Kayıt firmalarına soruluyor…')}</span>
          </div>
        )}

        {data && data.length > 0 && (
          <ul className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
            {data.map((result) => (
              <li
                key={result.domain}
                className="flex flex-wrap items-center gap-3 px-4 py-3"
              >
                <Globe className="muted-text size-4 shrink-0" />
                <span className="min-w-0 flex-1 truncate font-medium">{result.domain}</span>
                {result.available ? (
                  <>
                    <span className="tabular text-sm">
                      {money(result.register_price, result.currency)}{t('/yıl')}</span>
                    <Badge tone="success">{t('Müsait')}</Badge>
                    <Button size="sm" variant="secondary" onClick={() => addDomain(result)}>
                      <Plus className="size-4" /> {t('Sepete ekle')}</Button>
                  </>
                ) : (
                  <Badge tone="neutral">{result.reason || t('Alınmış')}</Badge>
                )}
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  )
}

interface TLDPrice {
  register: string
  transfer: string
  renew: string
}

interface TLD {
  id: number
  extension: string
  group: string
  allow_register: boolean
  allow_transfer: boolean
  prices: TLDPrice[] | null
}

/** TLDPricing lists what each extension costs, so a customer can compare before
 *  running a search. Extensions with no price row are not on sale and hidden. */
function TLDPricing() {
  const [open, setOpen] = useState(false)

  const { data } = useQuery({
    queryKey: ['store', 'tlds'],
    queryFn: () => fetchData<{ tlds: TLD[]; currency: { code: string } }>('/domains/tlds'),
  })

  const priced = (data?.tlds ?? []).filter(
    (tld) => (tld.prices ?? []).length > 0 && Number.parseFloat(tld.prices![0].register) >= 0,
  )
  if (priced.length === 0) return null

  const currency = data?.currency.code
  const shown = open ? priced : priced.slice(0, 6)

  return (
    <Card className="mt-4">
      <CardHeader
        title={t('Alan adı fiyatları')}
        description={t('Yıllık fiyatlar; yenileme ve transfer ücretleri ayrı gösterilir.')}
      />
      <div className="overflow-x-auto">
        <table className="w-full min-w-max text-sm">
          <thead>
            <tr className="border-b border-[var(--border)] text-left">
              <th className="data-label px-5 py-2.5">{t('Uzantı')}</th>
              <th className="data-label px-5 py-2.5 text-right">{t('Kayıt')}</th>
              <th className="data-label px-5 py-2.5 text-right">{t('Transfer')}</th>
              <th className="data-label px-5 py-2.5 text-right">{t('Yenileme')}</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((tld) => {
              const price = tld.prices![0]
              return (
                <tr key={tld.id} className="border-b border-[var(--border)] last:border-0">
                  <td className="px-5 py-2.5 font-mono font-medium">{tld.extension}</td>
                  <td className="tabular px-5 py-2.5 text-right">
                    {money(price.register, currency)}
                  </td>
                  <td className="tabular px-5 py-2.5 text-right">
                    {Number.parseFloat(price.transfer) >= 0
                      ? money(price.transfer, currency)
                      : '—'}
                  </td>
                  <td className="tabular px-5 py-2.5 text-right">
                    {Number.parseFloat(price.renew) >= 0 ? money(price.renew, currency) : '—'}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      {priced.length > 6 && (
        <div className="border-t border-[var(--border)] p-3 text-center">
          <Button variant="ghost" size="sm" onClick={() => setOpen((value) => !value)}>
            {open ? t('Daha az göster') : t('Tüm {0} uzantıyı göster', { 0: priced.length })}
          </Button>
        </div>
      )}
    </Card>
  )
}
