import type { MetroLine, Station } from '../types/metro'

type StationTooltipProps = {
  station: Station
  lines: MetroLine[]
}

export function StationTooltip({ station, lines }: StationTooltipProps) {
  const stationLines = lines
    .filter((line) => line.stations.includes(station.id))
    .map((line) => line.name)
    .join(', ')

  return (
    <div className="station-tooltip">
      <strong>Станция: {station.name}</strong>
      {station.year != null && <p>Год открытия: {station.year}</p>}
      <p>Линии: {stationLines || 'не указаны'}</p>
    </div>
  )
}
