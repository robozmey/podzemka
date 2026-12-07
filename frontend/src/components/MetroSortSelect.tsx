import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import type { MetroTopOptions } from '../api/metro'
import './DropdownSelect.css'

const fields = [
  { value: 'stations', label: 'Число станций' },
  { value: 'lines', label: 'Число линий' },
  { value: 'name', label: 'Название города' },
] as const

type Props = {
  sort: MetroTopOptions['sort']
  direction: MetroTopOptions['direction']
  onChange: (sort: MetroTopOptions['sort'], direction: 'asc' | 'desc') => void
  icon: ReactNode
}

export function MetroSortSelect({ sort, direction, onChange, icon }: Props) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const id = useId()
  const selectedLabel = fields.find(field => field.value === sort)?.label

  useEffect(() => {
    if (!open) return
    panel.current?.querySelector<HTMLButtonElement>('[aria-pressed="true"]')?.focus()
    const closeOutside = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', closeOutside)
    return () => document.removeEventListener('pointerdown', closeOutside)
  }, [open])

  return <div ref={root} className="dropdown-select top-page__sort"
    onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false) }}
    onKeyDown={event => {
      if (event.key === 'Escape' && open) {
        event.preventDefault()
        setOpen(false)
        trigger.current?.focus()
      }
    }}>
    <button ref={trigger} type="button" className="dropdown-select__trigger"
      aria-label={`Сортировка: ${selectedLabel}, ${direction === 'asc' ? 'по возрастанию' : 'по убыванию'}`}
      aria-expanded={open} aria-controls={open ? id : undefined}
      onClick={() => setOpen(value => !value)}>
      <span className="dropdown-select__value">{icon}<span>{sort === 'stations' ? 'По станциям' : sort === 'lines' ? 'По линиям' : 'По названию'}</span></span>
      <svg className={`dropdown-select__arrow${open ? ' is-open' : ''}`} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
    </button>
    {open && <div ref={panel} id={id} className="dropdown-select__menu top-sort__panel" role="group" aria-label="Сортировка">
      {fields.map(field => <div key={field.value} className="top-sort__row" role="group" aria-label={field.label}>
        <span>{field.label}</span>
        <div className="top-sort__directions">
          {(['asc', 'desc'] as const).map(order => {
            const label = `${field.label}: ${order === 'asc' ? 'по возрастанию' : 'по убыванию'}`
            return <button key={order} type="button" aria-label={label} title={label}
              aria-pressed={sort === field.value && direction === order}
              onClick={() => {
                onChange(field.value, order)
                setOpen(false)
                trigger.current?.focus()
              }}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d={order === 'asc' ? 'M12 20V4m-6 6 6-6 6 6' : 'M12 4v16m-6-6 6 6 6-6'} />
              </svg>
            </button>
          })}
        </div>
      </div>)}
    </div>}
  </div>
}
