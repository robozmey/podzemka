import { useEffect, useLayoutEffect, useRef, useState } from 'react'

import YearTimeline, {
  getCityTimeline,
} from './YearTimeline'
import { getRuwikiLinks } from '../api/metro'
import type { MetroSchema, Station } from '../types/metro'
import './MetroMap.css'
import { arrangeLabels, type LabelPlacement } from './labelLayout'
import { GeographicMetroMap } from './GeographicMetroMap'
import { getVisibleLineEdges } from './metroEdges'

type MetroMapProps = {
  schema: MetroSchema
  historyEnabled: boolean
  viewMode: 'schematic' | 'geographic'
}

export function MetroMap({ schema, historyEnabled, viewMode }: MetroMapProps) {
  const timeline = getCityTimeline(schema)
  const { range } = timeline
  const [hoveredStation, setHoveredStation] = useState<Station | null>(null)
  const [ruwikiLinks, setRuwikiLinks] = useState<Record<string, string>>({})
  const [ruwikiLinkError, setRuwikiLinkError] = useState(false)
  const [selectedYear, setSelectedYear] = useState(
    range.end,
  )
  const svgRef = useRef<SVGSVGElement>(null)
  const dragRef = useRef<{ x: number; y: number } | null>(null)
  const didPanRef = useRef(false)
  const [labelPlacements, setLabelPlacements] = useState<LabelPlacement[]>([])
  const [schematicZoom, setSchematicZoom] = useState(1)
  const [schematicPan, setSchematicPan] = useState({ x: 0, y: 0 })

  useEffect(() => {
    setSelectedYear(range.end)
    setHoveredStation(null)
  }, [schema])

  useEffect(() => {
    setSchematicZoom(1)
    setSchematicPan({ x: 0, y: 0 })
  }, [schema, viewMode])

  useEffect(() => {
    const controller = new AbortController()
    setRuwikiLinks({})
    setRuwikiLinkError(false)
    getRuwikiLinks(
      schema.stations.map((station) => station.wikidataId ?? ''),
      controller.signal,
    )
      .then(setRuwikiLinks)
      .catch(() => {
        if (!controller.signal.aborted) setRuwikiLinkError(true)
      })
    return () => controller.abort()
  }, [schema])


  const year = historyEnabled ? Math.max(
    range.start,
    Math.min(range.end, selectedYear),
  ) : range.end

  const visibleStations = schema.stations.filter(
    (station) => station.year == null || station.year <= year,
  )
  const hasGeographicCoordinates = schema.stations.length > 0
    && schema.stations.every((station) => (
      Number.isFinite(station.lat)
      && Number.isFinite(station.lon)
    ))
  const stationById = new Map(visibleStations.map((station) => [station.id, station]),)
  const coordinateBounds = schema.stations.reduce(
    (bounds, station) => ({
      minX: Math.min(bounds.minX, station.x),
      maxX: Math.max(bounds.maxX, station.x),
      minY: Math.min(bounds.minY, station.y),
      maxY: Math.max(bounds.maxY, station.y),
    }),
    {
      minX: Number.POSITIVE_INFINITY,
      maxX: Number.NEGATIVE_INFINITY,
      minY: Number.POSITIVE_INFINITY,
      maxY: Number.NEGATIVE_INFINITY,
    },
  )
  const coordinateWidth = Math.max(1, coordinateBounds.maxX - coordinateBounds.minX)
  const coordinateHeight = Math.max(1, coordinateBounds.maxY - coordinateBounds.minY)
  const coordinateScale = schema.city.slug === 'saint-petersburg'
    ? 1
    : Math.min(640 / coordinateWidth, 360 / coordinateHeight)
  const coordinateTransform = schema.city.slug === 'saint-petersburg'
    ? undefined
    : `translate(${(700 - coordinateWidth * coordinateScale) / 2 - coordinateBounds.minX * coordinateScale} ${(420 - coordinateHeight * coordinateScale) / 2 - coordinateBounds.minY * coordinateScale}) scale(${coordinateScale})`
  useLayoutEffect(() => {
    if (viewMode === 'geographic' && hasGeographicCoordinates) return

    const svg = svgRef.current
    if (!svg) return

    const textElements = svg.querySelectorAll<SVGTextElement>(
      '.station__label',
    )

    const textById = new Map(
      Array.from(textElements).map((element) => [
        Number(element.dataset.stationId),
        element,
      ]),
    )

    const labels = visibleStations.flatMap((station) => {
      const element = textById.get(station.id)
      if (!element) return []

      const bounds = element.getBBox()
      const originalX = station.x
      const originalY = station.y + 5.6
      const baselineOffsetY =
        bounds.y - Number(element.getAttribute('y'))

      return [{
        id: station.id,
        stationX: station.x,
        stationY: station.y,
        width: bounds.width,
        height: bounds.height,
        originalX,
        originalY,
        originalRect: {
          x: originalX - bounds.width / 2,
          y: originalY + baselineOffsetY,
          width: bounds.width,
          height: bounds.height,
        },
        baselineOffsetY,
      }]
    })

    const stationObstacles = visibleStations.map((station) => ({
      id: station.id,
      x: station.x,
      y: station.y,
      radius: 2,
    }))

    const lineSegments = schema.lines.flatMap((line) =>
      getVisibleLineEdges(line, stationById).map(([from, to]) => ({
        x1: from.x,
        y1: from.y,
        x2: to.x,
        y2: to.y,
      }))
    )

    const result = arrangeLabels(
      labels,
      stationObstacles,
      lineSegments,
    )

    setLabelPlacements(result.placements)
  }, [schema, year, viewMode, hasGeographicCoordinates])

  const placementById = new Map(
    labelPlacements.map((placement) => [
      placement.id,
      placement,
    ]),
  )
  const setZoom = (nextZoom: number) => {
    const zoom = Math.max(1, Math.min(8, nextZoom))
    setSchematicZoom(zoom)
    if (zoom === 1) setSchematicPan({ x: 0, y: 0 })
  }
  const schematicViewBox = `${350 - 350 / schematicZoom + schematicPan.x} ${
    210 - 210 / schematicZoom + schematicPan.y
  } ${700 / schematicZoom} ${420 / schematicZoom}`

  return (
    <div className={`metro-map-layout${historyEnabled ? ' metro-map-layout--history' : ''}`}>
      {hasGeographicCoordinates && viewMode === 'geographic' && (
        <GeographicMetroMap
          schema={schema}
          visibleStations={visibleStations}
          ruwikiLinks={ruwikiLinks}
        />
      )}

      {viewMode === 'schematic' && (
        <div className="schematic-map__zoom" role="group" aria-label="Управление масштабом схемы">
          <button
            type="button"
            aria-label="Увеличить схему"
            title="Увеличить"
            disabled={schematicZoom >= 8}
            onClick={() => setZoom(schematicZoom * 1.25)}
          >
            +
          </button>
          <button
            type="button"
            aria-label="Уменьшить схему"
            title="Уменьшить"
            disabled={schematicZoom <= 1}
            onClick={() => setZoom(schematicZoom / 1.25)}
          >
            −
          </button>
        </div>
      )}

      <svg
        ref={svgRef}
        style={{ display: viewMode === 'geographic' && hasGeographicCoordinates ? 'none' : undefined }}
        className="metro-map"
        viewBox={schematicViewBox}
        role="img"
        tabIndex={viewMode === 'schematic' ? 0 : undefined}
        aria-label={`Схема метро: ${schema.city.name}`}
        onWheel={(event) => {
          if (viewMode !== 'schematic') return
          event.preventDefault()
          setZoom(schematicZoom * (event.deltaY < 0 ? 1.15 : 1 / 1.15))
        }}
        onPointerDown={(event) => {
          if (viewMode !== 'schematic' || event.button !== 0) return
          if ((event.target as Element).closest('button')) return
          dragRef.current = { x: event.clientX, y: event.clientY }
          didPanRef.current = false
          event.currentTarget.setPointerCapture(event.pointerId)
        }}
        onPointerMove={(event) => {
          if (!dragRef.current) return
          const svg = event.currentTarget
          const rect = svg.getBoundingClientRect()
          const dx = event.clientX - dragRef.current.x
          const dy = event.clientY - dragRef.current.y
          if (Math.abs(dx) + Math.abs(dy) > 2) didPanRef.current = true
          dragRef.current = { x: event.clientX, y: event.clientY }
          setSchematicPan((pan) => ({
            x: pan.x - dx * (700 / schematicZoom) / rect.width,
            y: pan.y - dy * (420 / schematicZoom) / rect.height,
          }))
        }}
        onPointerUp={(event) => {
          dragRef.current = null
          if (event.currentTarget.hasPointerCapture(event.pointerId)) {
            event.currentTarget.releasePointerCapture(event.pointerId)
          }
        }}
        onPointerCancel={() => {
          dragRef.current = null
        }}
        onKeyDown={(event) => {
          if (event.key === '+' || event.key === '=') {
            event.preventDefault()
            setZoom(schematicZoom * 1.25)
          } else if (event.key === '-' || event.key === '_') {
            event.preventDefault()
            setZoom(schematicZoom / 1.25)
          } else if (['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) {
            event.preventDefault()
            const step = 20 / schematicZoom
            setSchematicPan((pan) => ({
              x: pan.x + (event.key === 'ArrowLeft' ? -step : event.key === 'ArrowRight' ? step : 0),
              y: pan.y + (event.key === 'ArrowUp' ? -step : event.key === 'ArrowDown' ? step : 0),
            }))
          }
        }}
        onPointerOver={(event) => {
          if (!(event.target instanceof Element)) return

          const group = event.target.closest<SVGGElement>('[data-station-id]')
          if (!group) return

          const stationId = Number(group.dataset.stationId)
          const station = visibleStations.find((item) => item.id === stationId,)
          if (station) setHoveredStation(station)
        }}
        onPointerLeave={() => setHoveredStation(null)}
      >
        {schema.city.slug === 'saint-petersburg' && (
          <image
            className="metro-map__background"
            href="/maps/saint-petersburg-rivers.png"
            x="0"
            y="0"
            width="700"
            height="420"
            preserveAspectRatio="xMidYMid slice"
          />
        )}
        <g transform={coordinateTransform}>
        {schema.lines.map((line) => {
          const edges = getVisibleLineEdges(line, stationById)

          return (
            <path
              key={line.id}
              d={edges.map(([from, to]) => `M ${from.x},${from.y} L ${to.x},${to.y}`).join(' ')}
              fill="none"
              stroke={line.color}
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth="2.4"
            />
          )
        })}

        {visibleStations.map((station) => {
          const placement = placementById.get(station.id)
          const ruwikiUrl = station.wikidataId
            ? ruwikiLinks[station.wikidataId]
            : undefined

          return (
            <g
              key={station.id}
              className={`station${ruwikiUrl ? ' station--linked' : ''}`}
              data-station-id={station.id}
              onClick={ruwikiUrl ? () => {
                if (!didPanRef.current) window.open(ruwikiUrl, '_blank', 'noopener,noreferrer')
              } : undefined}
              onKeyDown={ruwikiUrl ? (event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                  event.preventDefault()
                  if (!didPanRef.current) window.open(ruwikiUrl, '_blank', 'noopener,noreferrer')
                }
              } : undefined}
              role={ruwikiUrl ? 'link' : undefined}
              tabIndex={ruwikiUrl ? 0 : undefined}
              aria-label={ruwikiUrl ? `Открыть статью «${station.name}» в RuWiki` : undefined}
            >
              <circle cx={station.x} cy={station.y} r="2" />

              <text
                className="station__label"
                data-station-id={station.id}
                x={placement?.x ?? station.x}
                y={placement?.y ?? station.y + 5.6}
                textAnchor={placement?.anchor ?? 'middle'}
              >
                {station.name}
              </text>
            </g>
          )
        })}

        {hoveredStation && (
          <foreignObject
            className="station__tooltip"
              x={hoveredStation.x > 460 ? hoveredStation.x - 198 : hoveredStation.x + 14}
            y={Math.max(10, Math.min(hoveredStation.y - 45, 280))}
              width="180"
              height="105"
            onPointerLeave={() => setHoveredStation(null)}
          >
            <div className="station__tooltip-content">
              <strong>Станция: {hoveredStation.name}</strong>
              <p>Год открытия: {hoveredStation.year ?? 'не указан'}</p>
              <p>
                Линии: {schema.lines
                  .filter((line) => line.stations.includes(hoveredStation.id))
                  .map((line) => line.name)
                  .join(', ') || 'не указаны'}
              </p>
              <p>Доп. информация: {hoveredStation.wikidataId || 'будет добавлена позже'}.</p>
            </div>
          </foreignObject>
        )}
        </g>
      </svg>
      {ruwikiLinkError && (
        <p className="message message--error" role="status">
          Не удалось загрузить названия статей RuWiki или Wikipedia из Wikidata.
        </p>
      )}
      {historyEnabled && <YearTimeline
        key={schema.city.slug}
        timeline={timeline}
        year={year}
        enabled={historyEnabled}
        onYearChange={setSelectedYear}
        knownYears={schema.stations.filter((station) => station.year != null).length}
      />}
    </div>
  )
}
