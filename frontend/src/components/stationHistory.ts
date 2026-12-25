import type { Station } from '../types/metro'

export function hasStationOpeningDates(stations: readonly Pick<Station, 'year'>[]) {
  return stations.some(({ year }) => (
    typeof year === 'number' && Number.isFinite(year) && year > 0
  ))
}

export function isStationVisibleInYear(
  station: Pick<Station, 'year'>,
  selectedYear: number,
  currentYear: number,
) {
  return (station.year ?? currentYear) <= selectedYear
}
