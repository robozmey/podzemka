
import { useEffect, useId, useRef, useState } from 'react'
import type { KeyboardEvent, ReactNode } from 'react'
import './DropdownSelect.css'

type Props = {
  options: readonly { value: string; label: string }[]
  value: string
  onChange: (value: string) => void
  label: string
  placeholder?: string
  showSelectedLabel?: boolean
  icon?: ReactNode
  className: string
}

export function DropdownSelect({ options, value, onChange, label, placeholder = label, showSelectedLabel = true, icon, className }: Props) {
  const [isOpen, setIsOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const optionRefs = useRef<(HTMLButtonElement | null)[]>([])
  const listId = useId()

  const selectedIndex = options.findIndex(option => option.value === value)
  const displayLabel = options[selectedIndex]?.label ?? placeholder

  useEffect(() => {
    if (!isOpen) return

    const handleOutsideClick = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) {
        setIsOpen(false)
      }
    }

    document.addEventListener('pointerdown', handleOutsideClick)

    return () => {
      document.removeEventListener('pointerdown', handleOutsideClick)
    }
  }, [isOpen])

  useEffect(() => {
    if (isOpen && options.length > 0) {
      optionRefs.current[Math.max(selectedIndex, 0)]?.focus()
    }
  }, [isOpen, selectedIndex, options.length])

  const selectOption = (nextValue: string) => {
    onChange(nextValue)
    setIsOpen(false)
    buttonRef.current?.focus()
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'Escape' && isOpen) {
      event.preventDefault()
      setIsOpen(false)
      buttonRef.current?.focus()
      return
    }

    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return

    event.preventDefault()

    if (!isOpen) {
      setIsOpen(true)
      return
    }

    const currentIndex = optionRefs.current.findIndex(
      option => option === document.activeElement
    )

    const direction = event.key === 'ArrowDown' ? 1 : -1
    const nextIndex =
      (Math.max(currentIndex, 0) + direction + options.length) % options.length

    optionRefs.current[nextIndex]?.focus()
  }

  return (
    <div
      className={`dropdown-select ${className}`}
      ref={rootRef}
      onKeyDown={handleKeyDown}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setIsOpen(false)
      }}
    >
      <button
        ref={buttonRef}
        type="button"
        className="dropdown-select__trigger"
        aria-label={displayLabel === label ? label : `${label}: ${displayLabel}`}
        aria-expanded={isOpen}
        aria-controls={isOpen ? listId : undefined}
        aria-haspopup="listbox"
        disabled={options.length === 0}
        onClick={() => setIsOpen(open => !open)}
      >
        <span className="dropdown-select__value">
          {icon}
          <span>{showSelectedLabel ? displayLabel : label}</span>
        </span>

        <svg
          className={`dropdown-select__arrow ${isOpen ? 'is-open' : ''}`}
          width="18"
          height="18"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.7"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <path d="m6 9 6 6 6-6" />
        </svg>
      </button>

      {isOpen && (
        <div id={listId} className="dropdown-select__menu" role="listbox" aria-label={label}>
          {options.map((option, index) => (
            <button
              key={option.value}
              ref={element => { optionRefs.current[index] = element }}
              type="button"
              className="dropdown-select__option"
              role="option"
              aria-selected={index === selectedIndex}
              tabIndex={-1}
              onClick={() => selectOption(option.value)}
            >
              <span>{option.label}</span>

              {index === selectedIndex && (
                <svg
                  width="16"
                  height="16"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.8"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  aria-hidden="true"
                >
                  <path d="m5 12 4 4L19 6" />
                </svg>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
