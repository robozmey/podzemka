import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { getCities, getMetroSchema } from './api/metro'
import { MetroMap } from './components/MetroMap'
import { AdminCityPanel } from './features/AdminCityPanel'
import { CitySelector } from './components/CitySelector'
import type { City, MetroSchema } from './types/metro'
import './styles/App.css'

function App() {
  const [cities, setCities] = useState<City[]>([])
  const [citySlug, setCitySlug] = useState('saint-petersburg')
  const [schema, setSchema] = useState<MetroSchema | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [adminOpen, setAdminOpen] = useState(false)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)
  const toolbarRef = useRef<HTMLElement>(null)
  const [toolbarHeight, setToolbarHeight] = useState(48)
  const [historyEnabled, setHistoryEnabled] = useState(false)
  const [viewMode, setViewMode] = useState<'schematic' | 'geographic'>('geographic')
  const [theme, setTheme] = useState<'light' | 'dark'>(() =>
    localStorage.getItem('theme') === 'dark' ? 'dark' : 'light'
  )

  const loadCities = (signal?: AbortSignal) => getCities(signal).then((loaded) => {
    setCities(loaded)
    return loaded
  })

  useLayoutEffect(() => {
    const toolbar = toolbarRef.current
    if (!toolbar) return
    const observer = new ResizeObserver(() => setToolbarHeight(toolbar.getBoundingClientRect().height))
    setToolbarHeight(toolbar.getBoundingClientRect().height)
    observer.observe(toolbar)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('theme', theme)
  }, [theme])

  useEffect(() => {
    const controller = new AbortController()
    loadCities(controller.signal)
      .then((loaded) => setCitySlug((current) =>
        loaded.some((city) => city.slug === current) ? current : (loaded[0]?.slug ?? '')
      ))
      .catch((reason: unknown) => {
        if (reason instanceof Error && reason.name !== 'AbortError') setError(reason.message)
      })
    return () => controller.abort()
  }, [])

  useEffect(() => {
    if (!citySlug) return
    const controller = new AbortController()
    setSchema(null)
    setError(null)
    getMetroSchema(citySlug, controller.signal)
      .then(setSchema)
      .catch((reason: unknown) => {
        if (reason instanceof Error && reason.name !== 'AbortError') setError(reason.message)
      })
    return () => controller.abort()
  }, [citySlug])
  
  const handleCityCreated = async (slug: string) => {
    await loadCities()
    setCitySlug(slug)
  }

  return (
    <main className={`app${sidebarCollapsed ? ' app--sidebar-collapsed' : ''}`}
      style={{ '--map-toolbar-height': `${toolbarHeight}px` } as CSSProperties}>
      <nav className="app-tools" aria-label="Инструменты карты">
        <button type="button" className="app-sidebar-toggle"
          aria-label={sidebarCollapsed ? 'Открыть левую панель' : 'Свернуть левую панель'}
          title={sidebarCollapsed ? 'Открыть левую панель' : 'Свернуть левую панель'}
          aria-expanded={!sidebarCollapsed}
          onClick={() => setSidebarCollapsed((collapsed) => !collapsed)}>
          <svg width="16" height="20" viewBox="0 0 16 20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d={sidebarCollapsed ? 'm5 5 5 5-5 5' : 'm10 5-5 5 5 5'} />
          </svg>
        </button>
        <button type="button" className="app-tools__button" aria-pressed={historyEnabled}
          aria-label={historyEnabled ? 'Скрыть таймлайн' : 'Показать таймлайн'}
          title={historyEnabled ? 'Скрыть таймлайн' : 'Показать таймлайн'}
          onClick={() => setHistoryEnabled((enabled) => !enabled)}>
          <svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M3 11a9 9 0 1 1 2.6 7M3 4v7h7M12 7v5l3 2" />
          </svg>
        </button>
      </nav>
        {!sidebarCollapsed && <aside className="app-sidebar" aria-label="Главное меню">
          <div className="app-sidebar__heading">
            <h1>Подземка</h1>
          </div>
          <div className="app-sidebar__map-link" aria-current="page">
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="m3 5 6-2 6 2 6-2v16l-6 2-6-2-6 2V5Zm6-2v16M15 5v16" /></svg>
            Карта метро
          </div>
          <button className="admin-trigger app-sidebar__top-link" type="button" disabled title="Топ метро — скоро">
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 11h4v10H3zM10 3h4v18h-4zM17 7h4v14h-4z" />
            </svg>
            Топ метро
          </button>
          <button className="admin-trigger" type="button" onClick={() => setAdminOpen(true)}>
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="m9 3-1 3-3 1v4l-2 1 2 3v3l3 1 1 2h5l1-2 3-1v-3l2-3-2-1V7l-3-1-1-3H9Z"/><circle cx="11.5" cy="12" r="3"/></svg>
            Администрирование
          </button>
          <div className="app-sidebar__divider" />
          <div className="app-sidebar__theme">
            <button
              type="button"
              className="theme-toggle"
              onClick={() => setTheme((current) => current === 'light' ? 'dark' : 'light')}
              aria-label={theme === 'light' ? 'Включить тёмную тему' : 'Включить светлую тему'}
              title={theme === 'light' ? 'Включить тёмную тему' : 'Включить светлую тему'}
            >
              {theme === 'light' ? (
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M20.985 12.486A9 9 0 0 1 11.514 3.015 9 9 0 1 0 20.985 12.486Z" />
                </svg>
              ) : (
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true">
                  <circle cx="12" cy="12" r="4" />
                  <path d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42 1.42" />
                </svg>
              )}
            </button>
          </div>
        </aside>}
      <section className="app-content" aria-label="Карта метро">
        <header className="map-page__header" ref={toolbarRef}>
          <div className="map-page__toolbar">
            <CitySelector cities={cities} value={citySlug} onChange={setCitySlug} />
            <div className="metro-map__view-switcher" role="group" aria-label="Режим отображения карты">
              <button type="button" className={viewMode === 'geographic' ? 'is-active' : ''}
                disabled={!schema || !schema.stations.length || !schema.stations.every((station) => Number.isFinite(station.lat) && Number.isFinite(station.lon))}
                onClick={() => setViewMode('geographic')}>Географическая карта</button>
              <button type="button" className={viewMode === 'schematic' ? 'is-active' : ''}
                onClick={() => setViewMode('schematic')}>Схема метро</button>
            </div>
          </div>
        </header>
        <AdminCityPanel
          open={adminOpen}
          onClose={() => setAdminOpen(false)}
          onCityCreated={handleCityCreated}
        />

        {error && <p className="message message--error">{error}</p>}
        {!schema && !error && <p className="message">Загрузка схемы...</p>}
        {schema && <MetroMap schema={schema} historyEnabled={historyEnabled} viewMode={viewMode} />}
      </section>
    </main>
  )
}

export default App
