import { useEffect, useRef, useState } from 'react'
import { getMetroTop, type MetroTopOptions, type MetroTopResult } from '../api/metro'
import { MetroSortSelect } from '../components/MetroSortSelect'
import './TopMetroPage.css'

const sortOptions = [
  { value: 'stations:desc', label: 'Станции: по убыванию' },
  { value: 'stations:asc', label: 'Станции: по возрастанию' },
  { value: 'lines:desc', label: 'Линии: по убыванию' },
  { value: 'lines:asc', label: 'Линии: по возрастанию' },
  { value: 'name:asc', label: 'Города: от А до Я' },
  { value: 'name:desc', label: 'Города: от Я до А' },
]

export function TopMetroPage() {
  const [filtersOpen, setFiltersOpen] = useState(false)
  const [view, setView] = useState<'list' | 'cards'>('list')
  const [options, setOptions] = useState<MetroTopOptions>({ sort: 'stations', direction: 'desc', limit: 20, offset: 0 })
  const [minimum, setMinimum] = useState('')
  const [maximum, setMaximum] = useState('')
  const [search, setSearch] = useState('')
  const [filterError, setFilterError] = useState('')
  const [result, setResult] = useState<MetroTopResult | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const filterButton = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const value = search.trim()
      setOptions(current => (current.search ?? '') === value ? current : { ...current, search: value, offset: 0 })
    }, 350)
    return () => window.clearTimeout(timer)
  }, [search])

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    setResult(null)
    getMetroTop(options, controller.signal).then(data => {
      if (!controller.signal.aborted) setResult(data)
    }).catch((reason: unknown) => {
      if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : 'Не удалось загрузить рейтинг метро')
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false)
    })
    return () => controller.abort()
  }, [options, retry])

  useEffect(() => {
    const min = minimum === '' ? undefined : Number(minimum)
    const max = maximum === '' ? undefined : Number(maximum)
    if ([minimum, maximum].some(value => value !== '' && !/^\d+$/.test(value)) ||
        [min, max].some(value => value !== undefined && (!Number.isSafeInteger(value) || value < 0))) {
      setFilterError('Введите целое неотрицательное число станций.')
      return
    }
    if (min !== undefined && max !== undefined && min > max) {
      setFilterError('Минимум не должен превышать максимум.')
      return
    }
    setFilterError('')
    const timer = window.setTimeout(() => {
      setOptions(current => current.minStations === min && current.maxStations === max
        ? current
        : { ...current, minStations: min, maxStations: max, offset: 0 })
    }, 350)
    return () => window.clearTimeout(timer)
  }, [minimum, maximum])

  return (
    <div
      className={`top-page${filtersOpen ? ' top-page--filters-open' : ''}`}
      onKeyDown={(event) => {
        if (event.key === 'Escape' && !event.defaultPrevented && filtersOpen) {
          setFiltersOpen(false)
          filterButton.current?.focus()
        }
      }}
    >
      <div className="top-page__sr-only">
        <h1 id="top-metro-title">Топ метро</h1>
        <span className="top-page__count" role="status">{result ? `${result.total} ${result.total % 10 === 1 && result.total % 100 !== 11 ? 'город' : [2, 3, 4].includes(result.total % 10) && ![12, 13, 14].includes(result.total % 100) ? 'города' : 'городов'}` : loading ? 'Загрузка…' : '—'}</span>
      </div>
      <div className="top-page__toolbar">
        <label className="top-page__search">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5" /><path d="m16 16 4 4" /></svg>
          <input type="search" aria-label="Поиск города" placeholder="Поиск города" value={search} onChange={event => setSearch(event.target.value)} />
        </label>
        <div className="top-page__view-switcher" role="group" aria-label="Вид отображения городов">
          <button type="button" aria-label="Список" title="Список" aria-pressed={view === 'list'} onClick={() => setView('list')}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true"><path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01" /></svg>
          </button>
          <button type="button" aria-label="Карточки" title="Карточки" aria-pressed={view === 'cards'} onClick={() => setView('cards')}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1" /><rect x="14" y="3" width="7" height="7" rx="1" /><rect x="3" y="14" width="7" height="7" rx="1" /><rect x="14" y="14" width="7" height="7" rx="1" /></svg>
          </button>
        </div>
        <MetroSortSelect sort={options.sort} direction={options.direction}
          onChange={(sort, direction) => setOptions(current => ({ ...current, sort, direction, offset: 0 }))}
          icon={<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M8 3v18m-4-4 4 4 4-4M16 21V3m-4 4 4-4 4 4" /></svg>} />
        <button type="button" ref={filterButton} className="top-page__filter" aria-expanded={filtersOpen}
          aria-controls="top-metro-filters" onClick={() => setFiltersOpen(open => !open)}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16M8 3v6m8 0v6M9 15v6" /></svg>
          Фильтры{(options.minStations !== undefined || options.maxStations !== undefined) && <span className="top-page__filter-dot" aria-label="Фильтры активны" />}
        </button>
      </div>
      <aside className="top-page__filters-panel" id="top-metro-filters" aria-label="Фильтры" hidden={!filtersOpen}>
        <h2 className="top-page__filter-heading">Фильтры</h2>
        <div className="top-page__filter-form">
          <h2>Число станций</h2>
          <div className="top-page__filter-fields">
          <div className="top-page__station-range">
            <input id="top-min-stations" type="text" inputMode="numeric" aria-label="Минимум станций" title="Минимум станций" value={minimum}
              onChange={event => setMinimum(event.target.value)} placeholder="От" aria-invalid={Boolean(filterError)} aria-describedby={filterError ? 'top-filter-error' : undefined} />
            <input id="top-max-stations" type="text" inputMode="numeric" aria-label="Максимум станций" title="Максимум станций" value={maximum}
              onChange={event => setMaximum(event.target.value)} placeholder="До" aria-invalid={Boolean(filterError)} aria-describedby={filterError ? 'top-filter-error' : undefined} />
          </div>
          {filterError && <p id="top-filter-error" role="alert">{filterError}</p>}
          <button type="button" onClick={() => {
            setMinimum(''); setMaximum(''); setFilterError('')
            setOptions(current => ({ ...current, minStations: undefined, maxStations: undefined, offset: 0 }))
          }}>Сбросить</button>
          </div>
        </div>
      </aside>
      <section className="top-page__results" aria-labelledby="top-metro-title" aria-busy={loading}>
        <p className="top-page__sr-only">
          {sortOptions.find(option => option.value === `${options.sort}:${options.direction}`)?.label}
          {options.minStations !== undefined && ` · От ${options.minStations} станций`}
          {options.maxStations !== undefined && ` · До ${options.maxStations} станций`}
        </p>
        {loading && <p role="status">Загрузка рейтинга…</p>}
        {error && <div role="alert"><p>{error}</p><button type="button" onClick={() => setRetry(value => value + 1)}>Повторить</button></div>}
        {result && <>
          {result.items.length === 0 ? <p className="top-page__empty">По выбранным условиям городов нет.</p> : <ol className={`top-page__list${view === 'cards' ? ' top-page__list--cards' : ''}`} start={result.offset + 1}>
            {result.items.map((city, index) => <li key={city.id}>
              <a className="top-page__city" href={`/?${new URLSearchParams({ city: city.slug })}`}>
                <span className="top-page__rank" aria-label="Место">{result.offset + index + 1}</span>
                <span className="top-page__city-info"><strong>{city.name}</strong><span>Метрополитен</span></span>
                <span className="top-page__metrics"><span><b>{city.station_count}</b> станций</span><span><b>{city.line_count}</b> линий</span></span>
                <svg className="top-page__chevron" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m9 5 7 7-7 7" /></svg>
              </a>
            </li>)}
          </ol>}
          {result.total > result.limit && <nav className="top-page__pagination" aria-label="Страницы рейтинга">
            <button type="button" disabled={options.offset === 0} onClick={() => setOptions(current => ({ ...current, offset: Math.max(0, current.offset - current.limit) }))}>Назад</button>
            <span>Страница {Math.floor(result.offset / result.limit) + 1} из {Math.max(1, Math.ceil(result.total / result.limit))}</span>
            <button type="button" disabled={result.offset + result.limit >= result.total} onClick={() => setOptions(current => ({ ...current, offset: current.offset + current.limit }))}>Далее</button>
          </nav>}
        </>}
      </section>
    </div>
  )
}
