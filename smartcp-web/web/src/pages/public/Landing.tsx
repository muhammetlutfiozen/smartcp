import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as icons from 'lucide-react'
import {
  ArrowRight,
  Check,
  ChevronDown,
  Globe,
  Menu,
  Quote,
  Search,
  Sparkles,
  X,
} from 'lucide-react'
import { fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { cycleLabel } from '@/lib/status'
import { cn } from '@/lib/cn'
import { ThemeToggle } from '@/layouts/Shell'
import { Button, Input, Spinner } from '@/components/ui'

interface Block {
  id: number
  kind: string
  title: string
  body: string
  icon: string
  meta: string
  link: string
}

interface CyclePrice {
  cycle: string
  recurring: string
  setup: string
  monthly_equivalent: string
}

interface Plan {
  id: number
  name: string
  short_description: string
  features: string[] | null
  featured: boolean
  pricing: Record<string, CyclePrice>
}

interface PlanGroup {
  group: { id: number; name: string; headline: string; tagline: string }
  products: Plan[]
}

interface LandingPage {
  enabled: boolean
  company: {
    name: string
    logo_url: string
    support_email: string
    phone: string
    address: string
  }
  copy: Record<string, string>
  features: Block[] | null
  faq: Block[] | null
  testimonials: Block[] | null
  stats: Block[] | null
  plans: PlanGroup[] | null
  currency: { code: string }
}

interface DomainResult {
  domain: string
  available: boolean
  register_price: string
  currency: string
  reason?: string
}

const CYCLES = [
  { key: 'monthly', label: 'Aylık' },
  { key: 'annually', label: 'Yıllık' },
] as const

/** icon resolves a lucide icon by the name the operator typed, falling back to
 *  a neutral mark so a typo never breaks the page. */
function BlockIcon({ name, className }: { name: string; className?: string }) {
  const Resolved = (icons as unknown as Record<string, React.ComponentType<{ className?: string }>>)[
    name
  ]
  const Component = Resolved ?? Sparkles
  return <Component className={className} />
}

export default function Landing() {
  const [cycle, setCycle] = useState<'monthly' | 'annually'>('annually')
  const [menuOpen, setMenuOpen] = useState(false)

  const { data, isLoading } = useQuery({
    queryKey: ['landing'],
    queryFn: () => fetchData<LandingPage>('/site/landing'),
  })

  // The marketing page is the site's public face: give it its own title even
  // though the app is a single document.
  useEffect(() => {
    if (!data) return
    const title = data.copy.meta_title || `${data.company.name} — ${data.copy.hero_title}`
    document.title = title
    const description = data.copy.meta_description || data.copy.hero_text
    let tag = document.querySelector('meta[name="description"]')
    if (!tag) {
      tag = document.createElement('meta')
      tag.setAttribute('name', 'description')
      document.head.append(tag)
    }
    tag.setAttribute('content', description ?? '')
  }, [data])

  if (isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <Spinner className="size-7" />
      </div>
    )
  }
  if (!data) return null

  const { company, copy } = data
  const nav = [
    { href: '#ozellikler', label: 'Özellikler' },
    ...(copy.plans_visible !== 'false' ? [{ href: '#paketler', label: 'Paketler' }] : []),
    ...(copy.domain_search_visible !== 'false'
      ? [{ href: '#alan-adi', label: 'Alan adı' }]
      : []),
    { href: '#sss', label: 'S.S.S.' },
  ]

  return (
    <div className="min-h-screen bg-[var(--bg)] text-[var(--fg)]">
      <a href="#icerik" className="skip-link">
        Ana içeriğe atla
      </a>

      {/* ---------------------------------------------------------------- */}
      {/* Header                                                            */}
      {/* ---------------------------------------------------------------- */}
      <header className="sticky top-0 z-40 border-b border-[var(--border)] bg-[var(--bg)]/85 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-6xl items-center gap-4 px-4">
          <Link to="/" className="flex items-center gap-2 font-semibold">
            {company.logo_url ? (
              <img src={company.logo_url} alt="" className="h-8 w-auto" />
            ) : (
              <span className="flex size-8 items-center justify-center rounded-lg bg-[var(--primary)] text-sm font-bold text-white">
                {company.name.slice(0, 1)}
              </span>
            )}
            <span className="truncate">{company.name}</span>
          </Link>

          <nav aria-label="Site menüsü" className="ml-4 hidden gap-1 md:flex">
            {nav.map((item) => (
              <a
                key={item.href}
                href={item.href}
                className="rounded-lg px-3 py-2 text-sm font-medium text-[var(--muted-fg)] transition-colors hover:bg-[var(--muted)] hover:text-[var(--fg)]"
              >
                {item.label}
              </a>
            ))}
          </nav>

          <div className="ml-auto flex items-center gap-2">
            <ThemeToggle />
            <Link
              to="/login"
              className="hidden rounded-lg px-3 py-2 text-sm font-medium hover:bg-[var(--muted)] sm:block"
            >
              Giriş yap
            </Link>
            <Link
              to="/register"
              className="hidden rounded-lg bg-[var(--primary)] px-4 py-2 text-sm font-medium text-white transition-opacity hover:opacity-90 sm:block"
            >
              Kayıt ol
            </Link>
            <Button
              variant="ghost"
              size="icon"
              className="md:hidden"
              aria-expanded={menuOpen}
              aria-label="Menüyü aç"
              onClick={() => setMenuOpen((value) => !value)}
            >
              {menuOpen ? <X className="size-5" /> : <Menu className="size-5" />}
            </Button>
          </div>
        </div>

        {menuOpen && (
          <nav
            aria-label="Site menüsü"
            className="border-t border-[var(--border)] px-4 py-3 md:hidden"
          >
            {nav.map((item) => (
              <a
                key={item.href}
                href={item.href}
                onClick={() => setMenuOpen(false)}
                className="block rounded-lg px-3 py-2.5 text-sm font-medium hover:bg-[var(--muted)]"
              >
                {item.label}
              </a>
            ))}
            <div className="mt-2 flex gap-2 border-t border-[var(--border)] pt-3">
              <Link
                to="/login"
                className="flex-1 rounded-lg border border-[var(--border)] px-3 py-2.5 text-center text-sm font-medium"
              >
                Giriş yap
              </Link>
              <Link
                to="/register"
                className="flex-1 rounded-lg bg-[var(--primary)] px-3 py-2.5 text-center text-sm font-medium text-white"
              >
                Kayıt ol
              </Link>
            </div>
          </nav>
        )}
      </header>

      <main id="icerik">
        {/* -------------------------------------------------------------- */}
        {/* Hero                                                            */}
        {/* -------------------------------------------------------------- */}
        <section className="relative overflow-hidden border-b border-[var(--border)]">
          {/* A soft radial wash keeps the hero from reading as a flat block. */}
          <div
            aria-hidden
            className="pointer-events-none absolute inset-0 opacity-70"
            style={{
              background:
                'radial-gradient(60rem 30rem at 50% -20%, color-mix(in oklab, var(--primary) 22%, transparent), transparent 70%)',
            }}
          />
          <div className="relative mx-auto max-w-4xl px-4 py-20 text-center sm:py-28">
            {copy.hero_tagline && (
              <span className="inline-flex items-center gap-1.5 rounded-full border border-[var(--border)] bg-[var(--card)] px-3 py-1 text-xs font-medium">
                <Sparkles className="size-3.5 text-[var(--accent)]" />
                {copy.hero_tagline}
              </span>
            )}
            <h1 className="mt-5 text-balance text-4xl font-semibold leading-[1.1] tracking-tight sm:text-5xl md:text-6xl">
              {copy.hero_title}
            </h1>
            <p className="mx-auto mt-5 max-w-2xl text-pretty text-base leading-relaxed text-[var(--muted-fg)] sm:text-lg">
              {copy.hero_text}
            </p>

            <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
              <a
                href={copy.hero_cta_link || '#paketler'}
                className="inline-flex h-12 items-center gap-2 rounded-xl bg-[var(--primary)] px-6 text-sm font-semibold text-white transition-opacity hover:opacity-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] focus-visible:ring-offset-2"
              >
                {copy.hero_cta_label}
                <ArrowRight className="size-4" />
              </a>
              {copy.hero_secondary_label && (
                <a
                  href={copy.hero_secondary_link || '#alan-adi'}
                  className="inline-flex h-12 items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--card)] px-6 text-sm font-semibold transition-colors hover:bg-[var(--muted)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
                >
                  <Globe className="size-4" />
                  {copy.hero_secondary_label}
                </a>
              )}
            </div>

            {(data.stats ?? []).length > 0 && (
              <dl className="mx-auto mt-14 grid max-w-3xl grid-cols-2 gap-6 sm:grid-cols-4">
                {(data.stats ?? []).map((stat) => (
                  <div key={stat.id}>
                    <dt className="text-2xl font-semibold tabular-nums sm:text-3xl">
                      {stat.title}
                    </dt>
                    <dd className="mt-1 text-sm text-[var(--muted-fg)]">{stat.body}</dd>
                  </div>
                ))}
              </dl>
            )}
          </div>
        </section>

        {/* -------------------------------------------------------------- */}
        {/* Features                                                        */}
        {/* -------------------------------------------------------------- */}
        {(data.features ?? []).length > 0 && (
          <section id="ozellikler" className="mx-auto max-w-6xl px-4 py-20 sm:py-24">
            <div className="mx-auto max-w-2xl text-center">
              <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl">
                {copy.features_title}
              </h2>
              {copy.features_text && (
                <p className="mt-3 text-[var(--muted-fg)]">{copy.features_text}</p>
              )}
            </div>

            <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {(data.features ?? []).map((feature) => (
                <article
                  key={feature.id}
                  className="rounded-2xl border border-[var(--border)] bg-[var(--card)] p-6 transition-shadow hover:shadow-lg"
                >
                  <span className="flex size-11 items-center justify-center rounded-xl bg-[var(--primary)]/10 text-[var(--primary)]">
                    <BlockIcon name={feature.icon} className="size-5" />
                  </span>
                  <h3 className="mt-4 font-semibold">{feature.title}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-[var(--muted-fg)]">
                    {feature.body}
                  </p>
                </article>
              ))}
            </div>
          </section>
        )}

        {/* -------------------------------------------------------------- */}
        {/* Plans — priced from the live catalogue                           */}
        {/* -------------------------------------------------------------- */}
        {copy.plans_visible !== 'false' && (data.plans ?? []).length > 0 && (
          <section
            id="paketler"
            className="border-y border-[var(--border)] bg-[var(--card)]/40 py-20 sm:py-24"
          >
            <div className="mx-auto max-w-6xl px-4">
              <div className="mx-auto max-w-2xl text-center">
                <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl">
                  {copy.plans_title}
                </h2>
                {copy.plans_text && (
                  <p className="mt-3 text-[var(--muted-fg)]">{copy.plans_text}</p>
                )}
              </div>

              <div
                role="tablist"
                aria-label="Faturalama dönemi"
                className="mx-auto mt-8 flex w-fit rounded-xl border border-[var(--border)] bg-[var(--card)] p-1"
              >
                {CYCLES.map((item) => (
                  <button
                    key={item.key}
                    role="tab"
                    aria-selected={cycle === item.key}
                    onClick={() => setCycle(item.key)}
                    className={cn(
                      'rounded-lg px-5 py-2 text-sm font-medium transition-colors',
                      cycle === item.key
                        ? 'bg-[var(--primary)] text-white'
                        : 'text-[var(--muted-fg)] hover:text-[var(--fg)]',
                    )}
                  >
                    {item.label}
                  </button>
                ))}
              </div>

              {(data.plans ?? []).map((group) => (
                <div key={group.group.id} className="mt-12">
                  {group.group.headline && (
                    <h3 className="mb-6 text-center text-lg font-semibold">
                      {group.group.headline}
                    </h3>
                  )}
                  <div className="grid gap-5 md:grid-cols-2 lg:grid-cols-3">
                    {(group.products ?? []).map((plan) => {
                      const price = plan.pricing?.[cycle]
                      if (!price) return null
                      return (
                        <article
                          key={plan.id}
                          className={cn(
                            'relative flex flex-col rounded-2xl border bg-[var(--card)] p-6',
                            plan.featured
                              ? 'border-[var(--primary)] shadow-lg ring-1 ring-[var(--primary)]'
                              : 'border-[var(--border)]',
                          )}
                        >
                          {plan.featured && (
                            <span className="absolute -top-3 left-6 rounded-full bg-[var(--primary)] px-3 py-1 text-xs font-semibold text-white">
                              En çok tercih edilen
                            </span>
                          )}
                          <h4 className="text-lg font-semibold">{plan.name}</h4>
                          {plan.short_description && (
                            <p className="mt-1 text-sm text-[var(--muted-fg)]">
                              {plan.short_description}
                            </p>
                          )}

                          <p className="mt-6 flex items-baseline gap-1.5">
                            <span className="text-4xl font-semibold tabular-nums">
                              {money(price.recurring, data.currency.code)}
                            </span>
                            <span className="text-sm text-[var(--muted-fg)]">
                              / {cycleLabel(cycle)}
                            </span>
                          </p>
                          {cycle !== 'monthly' && (
                            <p className="mt-1 text-xs text-[var(--muted-fg)]">
                              aylık {money(price.monthly_equivalent, data.currency.code)} karşılığı
                            </p>
                          )}

                          {(plan.features ?? []).length > 0 && (
                            <ul className="mt-6 flex-1 space-y-2.5">
                              {(plan.features ?? []).map((feature) => (
                                <li key={feature} className="flex items-start gap-2 text-sm">
                                  <Check className="mt-0.5 size-4 shrink-0 text-[var(--success)]" />
                                  {feature}
                                </li>
                              ))}
                            </ul>
                          )}

                          <Link
                            to={`/panel/store/product/${plan.id}`}
                            className={cn(
                              'mt-6 inline-flex h-11 items-center justify-center rounded-xl px-5 text-sm font-semibold transition-opacity hover:opacity-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]',
                              plan.featured
                                ? 'bg-[var(--primary)] text-white'
                                : 'border border-[var(--border)] hover:bg-[var(--muted)]',
                            )}
                          >
                            Paketi seç
                          </Link>
                        </article>
                      )
                    })}
                  </div>
                </div>
              ))}
            </div>
          </section>
        )}

        {/* -------------------------------------------------------------- */}
        {/* Domain search                                                   */}
        {/* -------------------------------------------------------------- */}
        {copy.domain_search_visible !== 'false' && (
          <DomainSection title={copy.domain_title} text={copy.domain_text} />
        )}

        {/* -------------------------------------------------------------- */}
        {/* Testimonials                                                    */}
        {/* -------------------------------------------------------------- */}
        {(data.testimonials ?? []).length > 0 && (
          <section className="border-y border-[var(--border)] bg-[var(--card)]/40 py-20 sm:py-24">
            <div className="mx-auto grid max-w-6xl gap-5 px-4 md:grid-cols-3">
              {(data.testimonials ?? []).map((item) => (
                <figure
                  key={item.id}
                  className="rounded-2xl border border-[var(--border)] bg-[var(--card)] p-6"
                >
                  <Quote className="size-6 text-[var(--primary)]/40" />
                  <blockquote className="mt-3 text-sm leading-relaxed">{item.title}</blockquote>
                  {item.meta && (
                    <figcaption className="mt-4 text-xs font-medium text-[var(--muted-fg)]">
                      {item.meta}
                    </figcaption>
                  )}
                </figure>
              ))}
            </div>
          </section>
        )}

        {/* -------------------------------------------------------------- */}
        {/* FAQ                                                             */}
        {/* -------------------------------------------------------------- */}
        {(data.faq ?? []).length > 0 && (
          <section id="sss" className="mx-auto max-w-3xl px-4 py-20 sm:py-24">
            <h2 className="text-center text-3xl font-semibold tracking-tight sm:text-4xl">
              {copy.faq_title}
            </h2>
            <div className="mt-10 divide-y divide-[var(--border)] rounded-2xl border border-[var(--border)] bg-[var(--card)]">
              {(data.faq ?? []).map((item) => (
                <details key={item.id} className="group px-6 py-4">
                  <summary className="flex cursor-pointer list-none items-center justify-between gap-4 font-medium">
                    {item.title}
                    <ChevronDown className="size-4 shrink-0 text-[var(--muted-fg)] transition-transform group-open:rotate-180" />
                  </summary>
                  <p className="mt-3 text-sm leading-relaxed text-[var(--muted-fg)]">
                    {item.body}
                  </p>
                </details>
              ))}
            </div>
          </section>
        )}

        {/* -------------------------------------------------------------- */}
        {/* Closing call to action                                          */}
        {/* -------------------------------------------------------------- */}
        <section className="mx-auto max-w-6xl px-4 pb-20 sm:pb-24">
          <div className="relative overflow-hidden rounded-3xl border border-[var(--border)] bg-[var(--card)] px-6 py-14 text-center">
            <div
              aria-hidden
              className="pointer-events-none absolute inset-0"
              style={{
                background:
                  'radial-gradient(40rem 20rem at 50% 120%, color-mix(in oklab, var(--accent) 20%, transparent), transparent 70%)',
              }}
            />
            <div className="relative">
              <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl">
                {copy.cta_title}
              </h2>
              {copy.cta_text && (
                <p className="mx-auto mt-3 max-w-xl text-[var(--muted-fg)]">{copy.cta_text}</p>
              )}
              <Link
                to="/register"
                className="mt-8 inline-flex h-12 items-center gap-2 rounded-xl bg-[var(--accent)] px-6 text-sm font-semibold text-white transition-opacity hover:opacity-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
              >
                {copy.cta_label}
                <ArrowRight className="size-4" />
              </Link>
            </div>
          </div>
        </section>
      </main>

      {/* ---------------------------------------------------------------- */}
      {/* Footer                                                            */}
      {/* ---------------------------------------------------------------- */}
      <footer className="border-t border-[var(--border)] bg-[var(--card)]/40">
        <div className="mx-auto grid max-w-6xl gap-8 px-4 py-12 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <p className="font-semibold">{company.name}</p>
            {copy.footer_text && (
              <p className="mt-2 text-sm text-[var(--muted-fg)]">{copy.footer_text}</p>
            )}
          </div>

          <nav aria-label="Hizmetler">
            <p className="text-sm font-semibold">Hizmetler</p>
            <ul className="mt-3 space-y-2 text-sm text-[var(--muted-fg)]">
              <li>
                <a href="#paketler" className="hover:text-[var(--fg)]">
                  Hosting paketleri
                </a>
              </li>
              <li>
                <a href="#alan-adi" className="hover:text-[var(--fg)]">
                  Alan adı kaydı
                </a>
              </li>
              <li>
                <Link to="/panel/store" className="hover:text-[var(--fg)]">
                  Mağaza
                </Link>
              </li>
            </ul>
          </nav>

          <nav aria-label="Destek">
            <p className="text-sm font-semibold">Destek</p>
            <ul className="mt-3 space-y-2 text-sm text-[var(--muted-fg)]">
              <li>
                <Link to="/panel/knowledgebase" className="hover:text-[var(--fg)]">
                  Bilgi bankası
                </Link>
              </li>
              <li>
                <Link to="/panel/network-status" className="hover:text-[var(--fg)]">
                  Ağ durumu
                </Link>
              </li>
              <li>
                <Link to="/panel/tickets" className="hover:text-[var(--fg)]">
                  Destek talebi
                </Link>
              </li>
            </ul>
          </nav>

          <div>
            <p className="text-sm font-semibold">İletişim</p>
            <ul className="mt-3 space-y-2 text-sm text-[var(--muted-fg)]">
              {company.support_email && (
                <li>
                  <a href={`mailto:${company.support_email}`} className="hover:text-[var(--fg)]">
                    {company.support_email}
                  </a>
                </li>
              )}
              {company.phone && (
                <li>
                  <a
                    href={`tel:${company.phone.replace(/\s/g, '')}`}
                    className="hover:text-[var(--fg)]"
                  >
                    {company.phone}
                  </a>
                </li>
              )}
              {company.address && <li className="whitespace-pre-line">{company.address}</li>}
            </ul>
          </div>
        </div>

        <div className="border-t border-[var(--border)] px-4 py-5">
          <p className="mx-auto max-w-6xl text-center text-xs text-[var(--muted-fg)]">
            © {new Date().getFullYear()} {company.name}. Tüm hakları saklıdır.
          </p>
        </div>
      </footer>
    </div>
  )
}

/** DomainSection is the availability search visitors use before signing up. */
function DomainSection({ title, text }: { title?: string; text?: string }) {
  const [query, setQuery] = useState('')
  const [submitted, setSubmitted] = useState('')

  const { data, isFetching } = useQuery({
    queryKey: ['landing', 'domain-search', submitted],
    queryFn: () => fetchData<DomainResult[]>('/domains/search', { q: submitted }),
    enabled: submitted.length > 1,
  })

  return (
    <section id="alan-adi" className="mx-auto max-w-3xl px-4 py-20 sm:py-24">
      <div className="text-center">
        <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl">{title}</h2>
        {text && <p className="mt-3 text-[var(--muted-fg)]">{text}</p>}
      </div>

      <form
        className="mx-auto mt-8 flex max-w-xl gap-2"
        onSubmit={(event) => {
          event.preventDefault()
          setSubmitted(query.trim())
        }}
      >
        <div className="relative flex-1">
          <label htmlFor="landing-domain" className="sr-only">
            Aranacak alan adı
          </label>
          <Globe className="pointer-events-none absolute left-3.5 top-1/2 size-4 -translate-y-1/2 text-[var(--muted-fg)]" />
          <Input
            id="landing-domain"
            className="h-12 pl-10"
            value={query}
            placeholder="ornek.com veya ornek"
            onChange={(event) => setQuery(event.target.value)}
          />
        </div>
        <Button type="submit" className="h-12 px-6" loading={isFetching}>
          <Search className="size-4" />
          Ara
        </Button>
      </form>

      {data && data.length > 0 && (
        <ul className="mx-auto mt-6 max-w-xl divide-y divide-[var(--border)] overflow-hidden rounded-2xl border border-[var(--border)] bg-[var(--card)]">
          {data.map((result) => (
            <li key={result.domain} className="flex flex-wrap items-center gap-3 px-4 py-3">
              <span className="min-w-0 flex-1 truncate font-medium">{result.domain}</span>
              {result.available ? (
                <>
                  <span className="text-sm tabular-nums">
                    {money(result.register_price, result.currency)}/yıl
                  </span>
                  <Link
                    to="/register"
                    className="rounded-lg bg-[var(--primary)] px-3 py-1.5 text-xs font-semibold text-white"
                  >
                    Satın al
                  </Link>
                </>
              ) : (
                <span className="text-sm text-[var(--muted-fg)]">
                  {result.reason || 'Alınmış'}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
