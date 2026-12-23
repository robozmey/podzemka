import type { City, MetroSchema, Station, MetroLine } from '../types/metro'

export type MetroTopOptions = {
  search?: string
  direction?: 'asc' | 'desc'
  sort: 'stations' | 'lines' | 'name'
  minStations?: number
  maxStations?: number
  limit: number
  offset: number
}

export type MetroTopResult = {
  items: (City & { station_count: number; line_count: number })[]
  total: number
  limit: number
  offset: number
}

type WikidataEntitiesResponse = {
  entities: Record<string, {
    sitelinks?: {
      ruwiki?: {
        title?: string
      }
      enwiki?: {
        title?: string
      }
    }
  }>
}

export async function getRuwikiLinks(
  wikidataIds: string[],
  signal?: AbortSignal,
): Promise<Record<string, string>> {
  const ids = [...new Set(wikidataIds.filter((id) => /^Q[1-9]\d*$/.test(id)))]
  const links: Record<string, string> = {}

  for (let index = 0; index < ids.length; index += 50) {
    const batch = ids.slice(index, index + 50)
    const query = new URLSearchParams({
      action: 'wbgetentities',
      ids: batch.join('|'),
      props: 'sitelinks',
      sitefilter: 'ruwiki|enwiki',
      format: 'json',
      origin: '*',
    })
    const response = await fetch(`https://www.wikidata.org/w/api.php?${query}`, { signal })
    if (!response.ok) {
      throw new Error(`Wikidata вернул HTTP ${response.status}`)
    }

    const data = await response.json() as WikidataEntitiesResponse
    for (const id of batch) {
      const sitelinks = data.entities[id]?.sitelinks
      const ruwikiTitle = sitelinks?.ruwiki?.title
      if (ruwikiTitle) {
        links[id] = `https://ru.ruwiki.ru/wiki/${encodeURIComponent(ruwikiTitle.replace(/ /g, '_'))}`
        continue
      }

      const enwikiTitle = sitelinks?.enwiki?.title
      if (enwikiTitle) {
        links[id] = `https://en.wikipedia.org/wiki/${encodeURIComponent(enwikiTitle.replace(/ /g, '_'))}`
      }
    }
  }

  return links
}

export async function getMetroTop(options: MetroTopOptions, signal?: AbortSignal): Promise<MetroTopResult> {
  const query = new URLSearchParams({ sort: options.sort, limit: String(options.limit), offset: String(options.offset) })
  if (options.direction !== undefined) query.set('direction', options.direction)
  if (options.search) query.set('search', options.search)
  if (options.minStations !== undefined) query.set('min_stations', String(options.minStations))
  if (options.maxStations !== undefined) query.set('max_stations', String(options.maxStations))
  const response = await fetch(`/api/metro/top?${query}`, { signal })
  if (!response.ok) await throwApiError(response, 'Не удалось загрузить рейтинг метро')
  return response.json() as Promise<MetroTopResult>
}

export type CatalogCity = {
  name: string
  country: string
}

export type CityPreview = {
  name: string
  slug: string
  stationsCount: number
  linesCount: number
  schema: Pick<MetroSchema, 'stations' | 'lines'> & {
    stations: Station[]
    lines: MetroLine[]
  }
}

async function throwApiError(response: Response, fallback: string): Promise<never> {
  const body = await response.json().catch(() => null) as { error?: string } | null
  throw new Error(body?.error ?? fallback)
}

export async function verifyAdminToken(token: string, signal?: AbortSignal): Promise<void> {
  const response = await fetch('/api/admin/session', {
    headers: { Authorization: `Bearer ${token}` },
    signal,
  })
  if (!response.ok) {
    await throwApiError(response, 'Нет доступа к администрированию')
  }
}

export async function previewCityByName(
  name: string,
  token: string,
  signal?: AbortSignal,
): Promise<CityPreview> {
  const response = await fetch('/api/admin/cities/preview', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ name }),
    signal,
  })
  if (!response.ok) {
    await throwApiError(response, 'Не удалось найти станции города')
  }
  return response.json() as Promise<CityPreview>
}

export async function previewCityFile(
  name: string,
  file: File,
  token: string,
  signal?: AbortSignal,
): Promise<CityPreview> {
  const formData = new FormData()
  formData.append('name', name)
  formData.append('file', file)
  const timeout = new AbortController()
  const timeoutId = window.setTimeout(() => timeout.abort(), 180_000)
  if (signal) signal.addEventListener('abort', () => timeout.abort(), { once: true })
  try {
    const response = await fetch('/api/cities/preview-import', {
      method: 'POST',
      headers: { Authorization: `Bearer ${token}` },
      body: formData,
      signal: timeout.signal,
    })
    if (!response.ok) {
      await throwApiError(response, 'Не удалось проверить JSON-файл')
    }
    return response.json() as Promise<CityPreview>
  } finally {
    window.clearTimeout(timeoutId)
  }
}

export async function createCity(
  city: { name: string; slug: string },
  schema: CityPreview['schema'],
  token: string,
  signal?: AbortSignal,
): Promise<void> {
  const response = await fetch('/api/cities', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ ...city, ...schema }),
    signal,
  })
  if (!response.ok) {
    await throwApiError(response, 'Не удалось создать город')
  }
}

export async function getMetroSchema(
  citySlug: string,
  signal?: AbortSignal,
): Promise<MetroSchema> {
  const response = await fetch(`/api/cities/${citySlug}/metro/schema`, { signal })

  if (!response.ok) {
    throw new Error('Не удалось загрузить схему метро')
  }

  return response.json() as Promise<MetroSchema>
}

export async function getCities(signal?: AbortSignal): Promise<City[]> {
  const response = await fetch('/api/cities', { signal })

  if (!response.ok) {
    throw new Error('Не удалось загрузить список городов')
  }

  return response.json() as Promise<City[]>
}

export async function getCatalogCities(signal?: AbortSignal): Promise<CatalogCity[]> {
  const response = await fetch('/api/catalog/cities', { signal })

  if (!response.ok) {
    throw new Error('Не удалось загрузить каталог городов')
  }

  return response.json() as Promise<CatalogCity[]>
}
