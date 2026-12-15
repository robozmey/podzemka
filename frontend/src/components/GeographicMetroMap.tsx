import { useEffect, useMemo } from 'react'
import {
  CircleMarker,
  MapContainer,
  Polyline,
  TileLayer,
  Tooltip,
  useMap,
} from 'react-leaflet'
import type { LatLngBoundsExpression } from 'leaflet'
import 'leaflet/dist/leaflet.css'

import type { MetroSchema, Station } from '../types/metro'
import './MetroMap.css'
import { getVisibleLineEdges } from './metroEdges'

type GeographicMetroMapProps = {
  schema: MetroSchema
  visibleStations: Station[]
  wikipediaLinks: Record<string, string>
}

function FitMapToStations({ stations }: { stations: Station[] }) {
  const map = useMap()
  useEffect(() => {
    const observer = new ResizeObserver(() => map.invalidateSize({ pan: false }));
    observer.observe(map.getContainer());
    return () => observer.disconnect();
  }, [map])
  const bounds = useMemo<LatLngBoundsExpression | null>(() => {
    const points = stations
      .filter((station) => Number.isFinite(station.lat) && Number.isFinite(station.lon))
      .map((station) => [station.lat!, station.lon!] as [number, number])
    return points.length > 0 ? points : null
  }, [stations])

  useEffect(() => {
    if (bounds) map.fitBounds(bounds, { padding: [28, 28], maxZoom: 14 })
  }, [bounds, map])

  return null
}

export function GeographicMetroMap({ schema, visibleStations, wikipediaLinks }: GeographicMetroMapProps) {
  const stationById = new Map(visibleStations.map((station) => [station.id, station]))
  const center = visibleStations.find(
    (station) => Number.isFinite(station.lat) && Number.isFinite(station.lon),
  )

  if (!center || center.lat == null || center.lon == null) return null

  return (
    <div className="geographic-map">
      <MapContainer
        center={[center.lat, center.lon]}
        zoom={11}
        scrollWheelZoom
        attributionControl={false}
        className="geographic-map__leaflet"
      >
        <TileLayer
          attribution="&copy; OpenStreetMap contributors"
          url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
        />
        <FitMapToStations stations={visibleStations} />

        {schema.lines.map((line) => {
          const edges = getVisibleLineEdges(line, stationById)

          return edges.map(([from, to], index) => (
              <Polyline
              key={`${line.id}-${index}`}
              positions={[[from.lat!, from.lon!], [to.lat!, to.lon!]]}
              pathOptions={{ color: line.color, weight: 5, opacity: 0.9 }}
            />
          ))
        })}

        {visibleStations
          .filter((station) => Number.isFinite(station.lat) && Number.isFinite(station.lon))
          .map((station) => (
            <CircleMarker
              key={station.id}
              pane="markerPane"
              center={[station.lat!, station.lon!]}
              radius={6}
              pathOptions={{ color: '#172033', fillColor: '#ffffff', fillOpacity: 1, weight: 2 }}
              eventHandlers={{
                click: () => {
                  const wikipediaUrl = station.wikidataId
                    ? wikipediaLinks[station.wikidataId]
                    : undefined
                  if (wikipediaUrl) window.open(wikipediaUrl, '_blank', 'noopener,noreferrer')
                },
              }}
            >
              <Tooltip>
                <div className="geographic-map__station-popup">
                  <strong>Станция: {station.name}</strong>
                  <div>Год открытия: {station.year ?? 'не указан'}</div>
                  <div>Доп. информация: {station.wikidataId || 'будет добавлена позже'}</div>
                </div>
              </Tooltip>
            </CircleMarker>
          ))}
      </MapContainer>
      <a
        className="geographic-map__credit"
        href="https://www.openstreetmap.org/copyright"
        target="_blank"
        rel="noreferrer"
      >
        © OpenStreetMap contributors
      </a>
    </div>
  )
}
