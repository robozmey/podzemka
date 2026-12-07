import { useEffect, useRef, useState, type FormEvent } from 'react'

import { createCity, getCatalogCities, previewCityByName, previewCityFile, verifyAdminToken, type CityPreview, type CatalogCity } from '../api/metro'
import './AdminCityPage.css'

export function AdminCityPage({ onCityCreated }: { onCityCreated: (slug: string) => void }) {
  const saveRequest = useRef<AbortController | null>(null)
  const [token, setToken] = useState('')
  const [tokenInput, setTokenInput] = useState('')
  const [authenticated, setAuthenticated] = useState(false)
  const [cityName, setCityName] = useState('')
  const [preview, setPreview] = useState<CityPreview | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState<'login' | 'search' | 'file' | 'save' | null>(null)
  const busy = pending !== null
  const [catalogCities, setCatalogCities] = useState<CatalogCity[]>([])
  const [importFile, setImportFile] = useState<File | null>(null)

  useEffect(() => () => saveRequest.current?.abort(), [])

  useEffect(() => {
    if (!authenticated) return
    const controller = new AbortController()
    getCatalogCities(controller.signal)
      .then(setCatalogCities)
      .catch(() => {
        if (!controller.signal.aborted) setCatalogCities([])
      })
    return () => controller.abort()
  }, [authenticated])

  const handleLogin = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setPending('login')
    setError(null)
    try {
      const candidate = tokenInput.trim()
      await verifyAdminToken(candidate)
      setToken(candidate)
      setAuthenticated(true)
      setTokenInput('')
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Не удалось проверить доступ')
    } finally {
      setPending(null)
    }
  }

  const handlePreview = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setPending('search')
    setError(null)
    setPreview(null)
    try {
      setPreview(await previewCityByName(cityName.trim(), token))
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Не удалось найти город')
    } finally {
      setPending(null)
    }
  }

  const handleFilePreview = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!importFile) return
    setPending('file')
    setError(null)
    setPreview(null)
    try {
      setPreview(await previewCityFile(cityName.trim(), importFile, token))
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Не удалось проверить JSON-файл')
    } finally {
      setPending(null)
    }
  }

  const handleImportFileChange = async (file: File | null) => {
    setImportFile(file)
    setPreview(null)
    setError(null)
    if (!file || cityName.trim()) return
    try {
      const parsed = JSON.parse(await file.text()) as { city?: { name?: string } }
      const fileCityName = parsed.city?.name?.trim()
      if (fileCityName) setCityName(fileCityName)
    } catch {
    }
  }

  const handleCreate = async () => {
    if (!preview) return
    const controller = new AbortController()
    saveRequest.current = controller
    setPending('save')
    setError(null)
    try {
      await createCity(
        { name: preview.name, slug: preview.slug },
        preview.schema,
        token,
        controller.signal,
      )
      if (!controller.signal.aborted) onCityCreated(preview.slug)
    } catch (reason) {
      if (!controller.signal.aborted) {
        setError(reason instanceof Error ? reason.message : 'Не удалось добавить город')
        setPending(null)
      }
    }
  }

  const handleLogout = () => {
    setAuthenticated(false)
    setToken('')
    setTokenInput('')
    setCityName('')
    setImportFile(null)
    setPreview(null)
    setError(null)
  }

  return (
    <section className={`section-page admin-page${authenticated ? ' admin-page--authenticated' : ''}`} aria-label="Администрирование">
      <section className="admin-page__section" aria-labelledby="admin-section-title">
        <div className="admin-page__section-heading">
          <div className="admin-page__heading-content">
            <span className="admin-page__icon" aria-hidden="true">
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
                {authenticated ? <path d="M12 5v14M5 12h14" /> : <><rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3M12 15v2" /></>}
              </svg>
            </span>
            <div><h2 id="admin-section-title">{authenticated ? 'Добавить город' : 'Вход'}</h2>
              <p>{authenticated ? 'Найдите метро по названию города.' : 'Введите токен администратора.'}</p>
            </div>
          </div>
          {authenticated && (
            <button type="button" className="admin-page__logout" disabled={busy} onClick={handleLogout}>Выйти</button>
          )}
        </div>
        {!authenticated ? (
          <form className="admin-form" onSubmit={handleLogin}>
            <label>
              Токен администратора
              <input
                autoComplete="current-password"
                type="password"
                required
                placeholder="Токен доступа"
                value={tokenInput}
                onChange={(event) => setTokenInput(event.target.value)}
              />
            </label>
            <button type="submit" disabled={busy || !tokenInput.trim()}>
              {pending === 'login' ? 'Проверка…' : 'Войти'}
            </button>
          </form>
        ) : (
          <>
            <form className="admin-form" onSubmit={handlePreview}>
              <label>
                Город на русском
                <input
                  autoFocus
                  autoComplete="off"
                  list="recommended-cities"
                  required
                  maxLength={100}
                  value={cityName}
                  onChange={(event) => {
                    setCityName(event.target.value)
                    setPreview(null)
                  }}
                  placeholder="Казань"
                />
                <datalist id="recommended-cities">
                  {catalogCities.map((city) => (
                    <option key={`${city.country}-${city.name}`} value={city.name}>
                      {city.country}
                    </option>
                  ))}
                </datalist>
              </label>
              <button type="submit" disabled={busy || !cityName.trim()}>
                {pending === 'search' ? 'Поиск…' : 'Найти станции'}
              </button>
            </form>
            <details className="admin-import">
              <summary>Импорт из JSON-файла</summary>
              <form className="admin-form" onSubmit={handleFilePreview}>
              <label>
                Файл схемы
                <input
                  type="file"
                  accept=".json,application/json"
                  onChange={(event) => {
                    void handleImportFileChange(event.target.files?.[0] ?? null)
                  }}
                />
              </label>
              <button type="submit" disabled={busy || !importFile}>
                {pending === 'file' ? 'Проверка…' : 'Проверить файл'}
              </button>
            </form>
            </details>
            {preview && (
              <div className="admin-preview" aria-live="polite">
                <strong className="admin-preview__name">{preview.name}</strong>
                <p className="admin-preview__stats"><span>Станции <b>{preview.stationsCount}</b></span><span>Линии <b>{preview.linesCount}</b></span></p>
                <p className="admin-preview__slug">Адресный slug: {preview.slug}</p>
                <button type="button" disabled={busy} onClick={handleCreate}>
                  {pending === 'save' ? 'Сохранение…' : 'Добавить на сайт'}
                </button>
              </div>
            )}
          </>
        )}
        {error && <p className="admin-page__error" role="alert">{error}</p>}
      </section>
    </section>
  )
}
