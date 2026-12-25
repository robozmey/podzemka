import type { MetroLine, Station } from '../types/metro'

export function getLineEdges(line: MetroLine): [number, number][] {
  if (line.edges != null) return line.edges
  return line.stations.slice(1).map((id, index) => [line.stations[index], id])
}

export function getVisibleLineEdges(
  line: MetroLine,
  stationsById: ReadonlyMap<number, Station>,
  visibleStationIds: ReadonlySet<number> = new Set(stationsById.keys()),
): [Station, Station][] {
  const lineEdges = getLineEdges(line)
  if (lineEdges.every(([fromId, toId]) => (
    visibleStationIds.has(fromId) && visibleStationIds.has(toId)
  ))) {
    return lineEdges.flatMap(([fromId, toId]) => {
      const from = stationsById.get(fromId)
      const to = stationsById.get(toId)
      return from && to ? [[from, to] as [Station, Station]] : []
    })
  }

  const adjacentStations = new Map<number, number[]>()
  for (const [fromId, toId] of lineEdges) {
    if (!stationsById.has(fromId) || !stationsById.has(toId)) continue
    adjacentStations.set(fromId, [...(adjacentStations.get(fromId) ?? []), toId])
    adjacentStations.set(toId, [...(adjacentStations.get(toId) ?? []), fromId])
  }

  const visibleEdges: [Station, Station][] = []
  const emittedEdges = new Set<string>()
  for (const fromId of adjacentStations.keys()) {
    if (!visibleStationIds.has(fromId)) continue

    const visitedHiddenStations = new Set<number>()
    const pendingStations = [...(adjacentStations.get(fromId) ?? [])]
    for (let index = 0; index < pendingStations.length; index++) {
      const toId = pendingStations[index]
      if (toId == null) continue
      if (toId === fromId) continue

      if (visibleStationIds.has(toId)) {
        const edgeKey = fromId < toId ? `${fromId}:${toId}` : `${toId}:${fromId}`
        if (emittedEdges.has(edgeKey)) continue
        emittedEdges.add(edgeKey)

        const from = stationsById.get(fromId)
        const to = stationsById.get(toId)
        if (from && to) visibleEdges.push([from, to])
        continue
      }

      if (visitedHiddenStations.has(toId)) continue
      visitedHiddenStations.add(toId)
      pendingStations.push(...(adjacentStations.get(toId) ?? []))
    }
  }

  return visibleEdges
}
