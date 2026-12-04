import type { City } from '../types/metro'
import { DropdownSelect } from './DropdownSelect'

type Props = {
  cities: City[]
  value: string
  onChange: (slug: string) => void
}

export function CitySelector({ cities, value, onChange }: Props) {
  return (
    <DropdownSelect
      className="city-selector"
      label="Город"
      placeholder="Выберите город"
      options={cities.map(city => ({ value: city.slug, label: city.name }))}
      value={value}
      onChange={onChange}
    />
  )
}
