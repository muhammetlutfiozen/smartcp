import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ShoppingCart } from 'lucide-react'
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
  LoadingBlock,
  Select,
  useToast,
} from '@/components/ui'
import { fetchData } from '@/lib/api'
import { money } from '@/lib/format'
import { cycleLabel } from '@/lib/status'
import { useCart } from '@/hooks/useCart'
import { t } from '@/i18n'

interface OptionValue {
  id: number
  name: string
  prices?: { currency_id: number; monthly: string; annually: string }[] | null
}

interface ConfigOption {
  id: number
  name: string
  friendly_name: string
  type: string
  qty_min: number
  qty_max: number
  required: boolean
  values: OptionValue[] | null
}

interface OptionGroup {
  id: number
  name: string
  description: string
  options: ConfigOption[] | null
}

interface Addon {
  id: number
  name: string
  description: string
  billing_cycle: string
}

interface ProductResponse {
  product: {
    id: number
    name: string
    description: string
    short_description: string
    features: string[] | null
    stock_control?: boolean
    domain_option?: string
    prices?: {
      currency_id: number
      setup: string
      monthly: string
      quarterly: string
      semiannually: string
      annually: string
      biennially: string
      triennially: string
    }[]
  }
  config_option_groups: OptionGroup[] | null
  addons: Addon[] | null
  currency: { id: number; code: string }
}

const CYCLE_KEYS = [
  'monthly',
  'quarterly',
  'semiannually',
  'annually',
  'biennially',
  'triennially',
] as const

export default function ClientProductConfigure() {
  const { id } = useParams()
  const navigate = useNavigate()
  const toast = useToast()
  const cart = useCart()

  const [cycle, setCycle] = useState('annually')
  const [domain, setDomain] = useState('')
  const [options, setOptions] = useState<Record<number, string>>({})
  const [addons, setAddons] = useState<number[]>([])

  const { data, isLoading } = useQuery({
    queryKey: ['store', 'product', id],
    queryFn: () => fetchData<ProductResponse>(`/store/products/${id}`),
    enabled: !!id,
  })

  // Preselect the first value of each option so a required dropdown is never
  // submitted empty.
  useEffect(() => {
    if (!data?.config_option_groups) return
    const defaults: Record<number, string> = {}
    for (const group of data.config_option_groups) {
      for (const option of group.options ?? []) {
        if (option.type === 'quantity') defaults[option.id] = String(option.qty_min || 0)
        else if (option.type === 'yesno') defaults[option.id] = ''
        else if ((option.values ?? []).length > 0) {
          defaults[option.id] = String((option.values ?? [])[0].id)
        }
      }
    }
    setOptions(defaults)
  }, [data])

  if (isLoading || !data) {
    return (
      <Card>
        <LoadingBlock rows={8} />
      </Card>
    )
  }

  const { product, currency } = data
  const priceRow = (product.prices ?? []).find((row) => row.currency_id === currency.id)
  const available = CYCLE_KEYS.filter(
    (key) => priceRow && Number.parseFloat(priceRow[key]) >= 0,
  )
  const activeCycle = available.includes(cycle as (typeof CYCLE_KEYS)[number])
    ? cycle
    : (available[0] ?? 'annually')
  const price = priceRow ? priceRow[activeCycle as (typeof CYCLE_KEYS)[number]] : '0'

  function addToCart(goToCart: boolean) {
    cart.add({
      type: 'product',
      product_id: product.id,
      billing_cycle: activeCycle,
      quantity: 1,
      domain: domain.trim(),
      config_options: options,
      addons,
      label: product.name,
    })
    toast.success(t('Sepete eklendi'), product.name)
    navigate(goToCart ? '/panel/cart' : '/panel/store')
  }

  return (
    <>
      <PageHeader
        title={product.name}
        description={product.short_description}
        breadcrumb={
          <Link to="/panel/store" className="hover:underline">
            {t('← Mağaza')}</Link>
        }
      />

      <div className="grid gap-6 lg:grid-cols-[1fr_20rem]">
        <div className="space-y-6">
          <Card>
            <CardHeader title={t('Faturalama dönemi')} />
            <CardBody className="space-y-3">
              {available.length === 0 ? (
                <p className="muted-text text-sm">
                  {t('Bu ürün için tanımlı fiyat yok. Lütfen bizimle iletişime geçin.')}</p>
              ) : (
                <div className="grid gap-2 sm:grid-cols-2">
                  {available.map((key) => (
                    <label
                      key={key}
                      className={
                        activeCycle === key
                          ? 'flex cursor-pointer items-center justify-between rounded-lg border-2 border-[var(--primary)] px-4 py-3'
                          : 'flex cursor-pointer items-center justify-between rounded-lg border border-[var(--border)] px-4 py-3 hover:bg-[var(--muted)]'
                      }
                    >
                      <span className="flex items-center gap-2 text-sm font-medium">
                        <input
                          type="radio"
                          name="cycle"
                          className="accent-[var(--primary)]"
                          checked={activeCycle === key}
                          onChange={() => setCycle(key)}
                        />
                        {cycleLabel(key)}
                      </span>
                      <span className="tabular text-sm">
                        {money(priceRow?.[key] ?? '0', currency.code)}
                      </span>
                    </label>
                  ))}
                </div>
              )}
            </CardBody>
          </Card>

          <Card>
            <CardHeader
              title={t('Alan adı')}
              description={t('Bu hizmete bağlanacak alan adı. Henüz alan adınız yoksa mağazadan arayabilirsiniz.')}
            />
            <CardBody>
              <Field label={t('Alan adı')} htmlFor="cfg-domain">
                <Input
                  id="cfg-domain"
                  value={domain}
                  placeholder="ornek.com"
                  onChange={(event) => setDomain(event.target.value)}
                />
              </Field>
            </CardBody>
          </Card>

          {(data.config_option_groups ?? []).map((group) => (
            <Card key={group.id}>
              <CardHeader title={group.name} description={group.description} />
              <CardBody className="grid gap-4 sm:grid-cols-2">
                {(group.options ?? []).map((option) => {
                  const label = option.friendly_name || option.name
                  const fieldID = `opt-${option.id}`
                  if (option.type === 'quantity') {
                    return (
                      <Field key={option.id} label={label} htmlFor={fieldID}>
                        <Input
                          id={fieldID}
                          type="number"
                          min={option.qty_min}
                          max={option.qty_max || undefined}
                          value={options[option.id] ?? option.qty_min}
                          onChange={(event) =>
                            setOptions({ ...options, [option.id]: event.target.value })
                          }
                        />
                      </Field>
                    )
                  }
                  if (option.type === 'yesno') {
                    return (
                      <div key={option.id} className="flex items-end">
                        <Checkbox
                          label={label}
                          checked={options[option.id] === 'on'}
                          onChange={(event) =>
                            setOptions({
                              ...options,
                              [option.id]: event.target.checked ? 'on' : '',
                            })
                          }
                        />
                      </div>
                    )
                  }
                  if (option.type === 'text' || option.type === 'textarea') {
                    return (
                      <Field key={option.id} label={label} htmlFor={fieldID}>
                        <Input
                          id={fieldID}
                          value={options[option.id] ?? ''}
                          onChange={(event) =>
                            setOptions({ ...options, [option.id]: event.target.value })
                          }
                        />
                      </Field>
                    )
                  }
                  return (
                    <Field
                      key={option.id}
                      label={label}
                      htmlFor={fieldID}
                      required={option.required}
                    >
                      <Select
                        id={fieldID}
                        value={options[option.id] ?? ''}
                        onChange={(event) =>
                          setOptions({ ...options, [option.id]: event.target.value })
                        }
                      >
                        {!option.required && <option value="">{t('Seçmeyin')}</option>}
                        {(option.values ?? []).map((value) => (
                          <option key={value.id} value={value.id}>
                            {value.name}
                          </option>
                        ))}
                      </Select>
                    </Field>
                  )
                })}
              </CardBody>
            </Card>
          ))}

          {(data.addons ?? []).length > 0 && (
            <Card>
              <CardHeader title={t('Ek hizmetler')} description={t('İsteğe bağlı ekstralar.')} />
              <CardBody className="space-y-2">
                {(data.addons ?? []).map((addon) => (
                  <div
                    key={addon.id}
                    className="flex flex-wrap items-center gap-3 rounded-lg border border-[var(--border)] p-3"
                  >
                    <Checkbox
                      label={addon.name}
                      description={addon.description}
                      checked={addons.includes(addon.id)}
                      onChange={(event) =>
                        setAddons((current) =>
                          event.target.checked
                            ? [...current, addon.id]
                            : current.filter((value) => value !== addon.id),
                        )
                      }
                    />
                    <Badge tone="neutral">{cycleLabel(addon.billing_cycle)}</Badge>
                  </div>
                ))}
              </CardBody>
            </Card>
          )}
        </div>

        <div className="space-y-4">
          <Card className="lg:sticky lg:top-20">
            <CardHeader title={t('Özet')} />
            <CardBody className="space-y-3">
              <div className="flex justify-between text-sm">
                <span className="muted-text">{t('Paket')}</span>
                <span className="font-medium">{product.name}</span>
              </div>
              <div className="flex justify-between text-sm">
                <span className="muted-text">{t('Dönem')}</span>
                <span>{cycleLabel(activeCycle)}</span>
              </div>
              <div className="flex justify-between border-t border-[var(--border)] pt-3">
                <span className="font-semibold">{t('Dönem ücreti')}</span>
                <span className="tabular font-semibold">{money(price, currency.code)}</span>
              </div>
              {priceRow && Number.parseFloat(priceRow.setup) > 0 && (
                <p className="muted-text text-xs">
                  + {money(priceRow.setup, currency.code)} {t('kurulum ücreti')}</p>
              )}
              <p className="muted-text text-xs">
                {t('Ek hizmetler ve vergiler sepette hesaplanır.')}</p>

              <div className="space-y-2 pt-2">
                <Button
                  className="w-full justify-center"
                  disabled={available.length === 0}
                  onClick={() => addToCart(true)}
                >
                  <ShoppingCart className="size-4" /> {t('Sepete ekle ve devam et')}</Button>
                <Button
                  variant="secondary"
                  className="w-full justify-center"
                  disabled={available.length === 0}
                  onClick={() => addToCart(false)}
                >
                  {t('Sepete ekle, alışverişe devam')}</Button>
              </div>
            </CardBody>
          </Card>
        </div>
      </div>
    </>
  )
}
