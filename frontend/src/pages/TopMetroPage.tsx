import { useState } from 'react'
import { DropdownSelect } from '../components/DropdownSelect'
import './TopMetroPage.css'

const sortOptions = [
  { value: '', label: 'Сортировка' },
  { value: 'stations', label: 'По числу станций' },
  { value: 'lines', label: 'По числу линий' },
  { value: 'name', label: 'По названию города' },
]

export function TopMetroPage() {
  const [filtersOpen, setFiltersOpen] = useState(false)
  const [sort, setSort] = useState('')

  return (
    <div
      className={`top-page${filtersOpen ? ' top-page--filters-open' : ''}`}
      onKeyDown={(event) => {
        if (event.key === 'Escape' && !event.defaultPrevented) setFiltersOpen(false)
      }}
    >
      <aside className="top-page__filters-panel" id="top-metro-filters" aria-label="Фильтры" hidden={!filtersOpen} />
      <DropdownSelect
        className="top-page__sort"
        label="Сортировка"
        showSelectedLabel={false}
        options={sortOptions}
        value={sort}
        onChange={setSort}
        icon={(
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none"
            stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M8 3v18m-4-4 4 4 4-4M16 21V3m-4 4 4-4 4 4" />
          </svg>
        )}
      />
      <button
        type="button"
        className="theme-toggle top-page__filter"
        aria-label="Фильтры"
        aria-expanded={filtersOpen}
        aria-controls="top-metro-filters"
        onClick={() => setFiltersOpen((open) => !open)}
      >
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none"
          stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          <path d="M4 5h16l-6 7v5l-4 2v-7z" />
        </svg>
        {filtersOpen && <span>Фильтры</span>}
      </button>
    </div>
  )
}
