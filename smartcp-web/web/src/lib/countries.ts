/** COUNTRIES lists the markets the platform sells into, with Türkiye first. */
export const COUNTRIES = [
  { code: 'TR', name: 'Türkiye' },
  { code: 'DE', name: 'Almanya' },
  { code: 'US', name: 'Amerika Birleşik Devletleri' },
  { code: 'AZ', name: 'Azerbaycan' },
  { code: 'AE', name: 'Birleşik Arap Emirlikleri' },
  { code: 'GB', name: 'Birleşik Krallık' },
  { code: 'FR', name: 'Fransa' },
  { code: 'NL', name: 'Hollanda' },
  { code: 'GB', name: 'İngiltere' },
  { code: 'IT', name: 'İtalya' },
  { code: 'CA', name: 'Kanada' },
  { code: 'CY', name: 'Kıbrıs' },
  { code: 'RU', name: 'Rusya' },
  { code: 'ES', name: 'İspanya' },
  { code: 'SE', name: 'İsveç' },
  { code: 'CH', name: 'İsviçre' },
].filter((country, index, all) => all.findIndex((c) => c.code === country.code) === index)
