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
    <section className="section-page admin-page">
      <h1>Администрирование</h1>

      <section className="admin-page__section" aria-labelledby="admin-section-title">
        <div className="admin-page__section-heading">
          <h2 id="admin-section-title">{authenticated ? 'Добавить город' : 'Вход'}</h2>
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
                Название города на русском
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
                {pending === 'search' ? 'Поиск станций и маршрутов…' : 'Найти станции'}
              </button>
            </form>
            <form className="admin-form" onSubmit={handleFilePreview}>
              <label>
                Или импортировать JSON-файл
                <input
                  type="file"
                  accept=".json,application/json"
                  onChange={(event) => {
                    void handleImportFileChange(event.target.files?.[0] ?? null)
                  }}
                />
              </label>
              <button type="submit" disabled={busy || !importFile}>
                {pending === 'file' ? 'Проверка файла и маршрутов…' : 'Проверить JSON-файл'}
              </button>
            </form>
            {preview && (
              <div className="admin-preview" aria-live="polite">
                <p>{preview.name}: найдено станций {preview.stationsCount}, линий {preview.linesCount}.</p>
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
