import type { Station } from '../types/metro'

export function isStationVisibleInYear(
  station: Pick<Station, 'year'>,
  selectedYear: number,
  currentYear: number,
) {
  return (station.year ?? currentYear) <= selectedYear
}
