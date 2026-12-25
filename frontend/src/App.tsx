import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type MouseEvent } from 'react'
import { getCities, getMetroSchema } from './api/metro'
import { MetroMap } from './components/MetroMap'
import { CitySelector } from './components/CitySelector'
import { AdminCityPage } from './features/AdminCityPage'
import { TopMetroPage } from './pages/TopMetroPage'
import type { City, MetroSchema } from './types/metro'
import { hasStationOpeningDates } from './components/stationHistory'
import './styles/App.css'

const sections = {
  map: { path: '/', label: 'Карта метро' },
  top: { path: '/top/', label: 'Топ метро' },
  admin: { path: '/admin/', label: 'Администрирование' },
} as const

type Section = keyof typeof sections
const mobileScreen = '(max-width: 700px)'

function currentSection(): Section {
  const [, segment] = window.location.pathname.split('/')
  return segment === 'top' || segment === 'admin' ? segment : 'map'
}

function cityFromUrl() {
  return new URLSearchParams(window.location.search).get('city') || 'saint-petersburg'
}

function sectionHref(section: Section, city: string) {
  const path = sections[section].path
  return city ? `${path}?${new URLSearchParams({ city })}` : path
}

function App() {
  const [section, setSection] = useState(currentSection)
  const isMap = section === 'map'
  const isTop = section === 'top'
  const [cities, setCities] = useState<City[]>([])
  const [citySlug, setCitySlug] = useState(cityFromUrl)
  const [schema, setSchema] = useState<MetroSchema | null>(null)
  const hasOpeningDates = schema != null && hasStationOpeningDates(schema.stations)
  const [error, setError] = useState<string | null>(null)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)
  const [isMobile, setIsMobile] = useState(() => window.matchMedia(mobileScreen).matches)
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const sidebarToggleRef = useRef<HTMLButtonElement>(null)
  const sidebarCloseRef = useRef<HTMLButtonElement>(null)
  const drawerWasOpen = useRef(false)
  const toolbarRef = useRef<HTMLElement>(null)
  const [toolbarHeight, setToolbarHeight] = useState(48)
  const [historyEnabled, setHistoryEnabled] = useState(false)
  const [isFullscreen, setIsFullscreen] = useState(Boolean(document.fullscreenElement))
  const [fullscreenError, setFullscreenError] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'schematic' | 'geographic'>('geographic')
  const [theme, setTheme] = useState<'light' | 'dark'>(() =>
    localStorage.getItem('theme') === 'dark' ? 'dark' : 'light'
  )
  const drawerOpen = isMobile && mobileMenuOpen
  const railCollapsed = !isMobile && sidebarCollapsed
  const sidebarToggleLabel = sidebarCollapsed ? 'Развернуть левую панель' : 'Свернуть левую панель'

  useEffect(() => {
    const breakpoint = window.matchMedia(mobileScreen)
    function syncBreakpoint() {
      setIsMobile(breakpoint.matches)
      if (!breakpoint.matches) setMobileMenuOpen(false)
    }
    syncBreakpoint()
    breakpoint.addEventListener('change', syncBreakpoint)
    return () => breakpoint.removeEventListener('change', syncBreakpoint)
  }, [])

  useLayoutEffect(() => {
    if (drawerOpen) {
      sidebarCloseRef.current?.focus()
    } else if (drawerWasOpen.current) {
      sidebarToggleRef.current?.focus()
    }
    drawerWasOpen.current = drawerOpen
  }, [drawerOpen])

  useEffect(() => {
    function syncLocation() {
      setSection(currentSection())
      setCitySlug(cityFromUrl())
      setMobileMenuOpen(false)
    }
    window.addEventListener('popstate', syncLocation)
    return () => window.removeEventListener('popstate', syncLocation)
  }, [])

  useEffect(() => {
    document.title = section === 'map' ? 'Подземка' : `${sections[section].label} — Подземка`
  }, [section])

  function navigate(nextSection: Section, city = citySlug, replace = false) {
    const href = sectionHref(nextSection, city)
    if (replace) {
      window.history.replaceState(null, '', href)
    } else {
      window.history.pushState(null, '', href)
    }
    setSection(nextSection)
    setCitySlug(city)
    if (nextSection !== section) window.scrollTo(0, 0)
  }

  function handleSectionLink(event: MouseEvent<HTMLAnchorElement>, nextSection: Section) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return
    event.preventDefault()
    setMobileMenuOpen(false)
    if (nextSection !== section) navigate(nextSection)
  }

  function handleSidebarKeyDown(event: KeyboardEvent<HTMLElement>) {
    if (!drawerOpen) return
    if (event.key === 'Escape') {
      event.preventDefault()
      setMobileMenuOpen(false)
    }
    if (event.key === 'Tab') {
      const controls = event.currentTarget.querySelectorAll<HTMLElement>('a[href], button:not([disabled])')
      const edge = event.shiftKey ? controls[0] : controls[controls.length - 1]
      if (event.target === edge) {
        event.preventDefault()
        const next = event.shiftKey ? controls[controls.length - 1] : controls[0]
        next?.focus()
      }
    }
  }

  useEffect(() => {
    const handleFullscreenChange = () => setIsFullscreen(Boolean(document.fullscreenElement))
    document.addEventListener('fullscreenchange', handleFullscreenChange)
    return () => document.removeEventListener('fullscreenchange', handleFullscreenChange)
  }, [])

  const toggleFullscreen = async () => {
    setMobileMenuOpen(false)
    setFullscreenError(null)
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen()
      } else {
        await document.documentElement.requestFullscreen()
      }
    } catch {
      setFullscreenError('Не удалось переключить полноэкранный режим. Попробуйте ещё раз.')
    }
  }

  useLayoutEffect(() => {
    const toolbar = toolbarRef.current
    if (!toolbar) return
    const observer = new ResizeObserver(() => setToolbarHeight(toolbar.getBoundingClientRect().height))
    setToolbarHeight(toolbar.getBoundingClientRect().height)
    observer.observe(toolbar)
    return () => observer.disconnect()
  }, [isMap])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('theme', theme)
  }, [theme])

  useEffect(() => {
    if (!isMap) return
    const controller = new AbortController()
    getCities(controller.signal)
      .then((loaded) => {
        setCities(loaded)
        setCitySlug((current) =>
          loaded.some((city) => city.slug === current) ? current : (loaded[0]?.slug ?? '')
        )
      })
      .catch((reason: unknown) => {
        if (reason instanceof Error && reason.name !== 'AbortError') setError(reason.message)
      })
    return () => controller.abort()
  }, [isMap])

  useEffect(() => {
    if (!isMap || !citySlug) return
    const controller = new AbortController()
    setSchema(null)
    setError(null)
    getMetroSchema(citySlug, controller.signal)
      .then(setSchema)
      .catch((reason: unknown) => {
        if (reason instanceof Error && reason.name !== 'AbortError') setError(reason.message)
      })
    return () => controller.abort()
  }, [citySlug, isMap])
  return (
    <div className={`app${railCollapsed ? ' app--sidebar-collapsed' : ''}${drawerOpen ? ' app--mobile-menu-open' : ''}${isTop ? ' app--top-page' : ''}${isMap ? ' app--map-page' : ''}`}
      style={{ '--map-toolbar-height': `${toolbarHeight}px` } as CSSProperties}>
      {isMobile && (
        <button ref={sidebarToggleRef} type="button" className="app-tools__button app-mobile-menu-toggle"
          aria-label="Открыть главное меню"
          aria-controls="main-sidebar"
          aria-expanded={drawerOpen}
          aria-haspopup="dialog"
          inert={drawerOpen}
          onClick={() => setMobileMenuOpen(true)}>
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
            <path d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </button>
      )}
      {isMap && hasOpeningDates && (
        <div className="app-tools" role="group" aria-label="Инструменты карты" inert={drawerOpen}>
          <button type="button" className="app-tools__button" aria-pressed={historyEnabled}
            aria-label={historyEnabled ? 'Скрыть таймлайн' : 'Показать таймлайн'}
            title={historyEnabled ? 'Скрыть таймлайн' : 'Показать таймлайн'}
            onClick={() => setHistoryEnabled((enabled) => !enabled)}>
            <svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 11a9 9 0 1 1 2.6 7M3 4v7h7M12 7v5l3 2" />
            </svg>
          </button>
        </div>
      )}
      {drawerOpen && <div className="app-sidebar-backdrop" aria-hidden="true" onClick={() => setMobileMenuOpen(false)} />}
      <aside className="app-sidebar" id="main-sidebar" aria-label="Главное меню"
        role={drawerOpen ? 'dialog' : undefined} aria-modal={drawerOpen || undefined}
        inert={isMobile && !drawerOpen} onKeyDown={handleSidebarKeyDown}>
        <div className="app-sidebar__heading">
          <span className="app-sidebar__brand">Подземка</span>
          {isMobile ? (
            <button ref={sidebarCloseRef} type="button" className="theme-toggle" aria-label="Закрыть главное меню"
              onClick={() => setMobileMenuOpen(false)}>
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
                <path d="m6 6 12 12M18 6 6 18" />
              </svg>
            </button>
          ) : (
            <button ref={sidebarToggleRef} type="button" className="theme-toggle app-sidebar__collapse"
              aria-label={sidebarToggleLabel} title={sidebarToggleLabel}
              aria-expanded={!sidebarCollapsed} aria-controls="main-sidebar"
              onClick={() => setSidebarCollapsed((collapsed) => !collapsed)}>
              <svg width="16" height="20" viewBox="0 0 16 20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d={sidebarCollapsed ? 'm5 5 5 5-5 5' : 'm10 5-5 5 5 5'} />
              </svg>
            </button>
          )}
        </div>
        <nav className="app-sidebar__navigation" aria-label="Разделы">
          <a className="app-sidebar__link" href={sectionHref('map', citySlug)}
            aria-label={sections.map.label} title={railCollapsed ? sections.map.label : undefined}
            aria-current={isMap ? 'page' : undefined} onClick={(event) => handleSectionLink(event, 'map')}>
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="m3 5 6-2 6 2 6-2v16l-6 2-6-2-6 2V5Zm6-2v16M15 5v16" /></svg>
            <span className="app-sidebar__link-label">{sections.map.label}</span>
          </a>
          <a className="app-sidebar__link" href={sectionHref('top', citySlug)}
            aria-label={sections.top.label} title={railCollapsed ? sections.top.label : undefined}
            aria-current={section === 'top' ? 'page' : undefined} onClick={(event) => handleSectionLink(event, 'top')}>
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 11h4v10H3zM10 3h4v18h-4zM17 7h4v14h-4z" />
            </svg>
            <span className="app-sidebar__link-label">{sections.top.label}</span>
          </a>
          <a className="app-sidebar__link" href={sectionHref('admin', citySlug)}
            aria-label={sections.admin.label} title={railCollapsed ? sections.admin.label : undefined}
            aria-current={section === 'admin' ? 'page' : undefined} onClick={(event) => handleSectionLink(event, 'admin')}>
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.8-3.8a6 6 0 0 1-7.9 7.9l-6.9 6.9a2.12 2.12 0 0 1-3-3l6.9-6.9a6 6 0 0 1 7.9-7.9z" />
            </svg>
            <span className="app-sidebar__link-label">{sections.admin.label}</span>
          </a>
        </nav>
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
          <button type="button" className="theme-toggle" onClick={toggleFullscreen}
            disabled={!document.fullscreenEnabled}
            aria-pressed={isFullscreen}
            aria-label={isFullscreen ? 'Выйти из полноэкранного режима' : 'Полноэкранный режим'}
            title={!document.fullscreenEnabled ? 'Полноэкранный режим недоступен' : isFullscreen ? 'Выйти из полноэкранного режима (Esc)' : 'Полноэкранный режим'}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d={isFullscreen ? 'M8 3v5H3m13-5v5h5M8 21v-5H3m13 5v-5h5' : 'M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5'} />
            </svg>
          </button>
        </div>
      </aside>
      <main className="app-content" aria-label={sections[section].label} inert={drawerOpen}>
        {fullscreenError && <p className="message message--error" role="alert">{fullscreenError}</p>}
        {section === 'admin' && <AdminCityPage onCityCreated={(slug) => navigate('map', slug, true)} />}
        {isTop && <TopMetroPage />}
        {isMap && (
          <div className="map-page__stage">
            <header className="map-page__header" ref={toolbarRef}>
              <div className="map-page__toolbar">
                <CitySelector cities={cities} value={citySlug} onChange={(slug) => navigate('map', slug, true)} />
                <div className="metro-map__view-switcher" role="group" aria-label="Режим отображения карты">
                  <button type="button" className={viewMode === 'geographic' ? 'is-active' : ''}
                    disabled={!schema || !schema.stations.length || !schema.stations.every((station) => Number.isFinite(station.lat) && Number.isFinite(station.lon))}
                    onClick={() => setViewMode('geographic')}>Географическая карта</button>
                  <button type="button" className={viewMode === 'schematic' ? 'is-active' : ''}
                    onClick={() => setViewMode('schematic')}>Схема метро</button>
                </div>
              </div>
            </header>
            {error && <p className="message message--error">{error}</p>}
            {!schema && !error && <p className="message">Загрузка схемы...</p>}
            {schema && <MetroMap schema={schema} historyEnabled={historyEnabled} viewMode={viewMode} />}
          </div>
        )}
      </main>
    </div>
  )
}

export default App
