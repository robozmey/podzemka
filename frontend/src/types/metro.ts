export type City = {
  id: number
  name: string
  slug: string
}

export type Station = {
  id: number
  name: string
  description?: string
  wikidataId?: string
  year?: number
  x: number
  y: number
  lat?: number
  lon?: number
}

export type MetroLine = {
  id: number
  ref?: string
  name: string
  color: string
  stations: number[]
  edges?: [number, number][] | null
}

export type MetroSchema = {
  city: City
  stations: Station[]
  lines: MetroLine[]
}

export function getWikidataUrl(wikidataId?: string): string | null {
  if (!wikidataId || !/^Q[1-9]\d*$/.test(wikidataId)) return null
  return `https://www.wikidata.org/wiki/${wikidataId}`
}
