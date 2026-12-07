import assert from 'node:assert/strict'
import { test } from 'node:test'
import { getMetroTop } from '../src/api/metro.ts'

test('rating request sends filters, pagination and cancellation signal', async context => {
  const controller = new AbortController()
  const result = { items: [], total: 0, limit: 20, offset: 40 }
  context.mock.method(globalThis, 'fetch', async (input: string, init: RequestInit) => {
    const url = new URL(input, 'http://localhost')
    assert.equal(url.pathname, '/api/metro/top')
    assert.equal(url.searchParams.get('sort'), 'lines')
    assert.equal(url.searchParams.get('direction'), 'asc')
    assert.equal(url.searchParams.get('search'), 'Москва')
    assert.equal(url.searchParams.get('min_stations'), '0')
    assert.equal(url.searchParams.get('max_stations'), '100')
    assert.equal(url.searchParams.get('offset'), '40')
    assert.equal(url.searchParams.get('limit'), '20')
    assert.equal(init.signal, controller.signal)
    return Response.json(result)
  })
  assert.deepEqual(await getMetroTop({ sort: 'lines', direction: 'asc', search: 'Москва', minStations: 0, maxStations: 100, limit: 20, offset: 40 }, controller.signal), result)
})

test('absent bounds are omitted and explicit zero maximum is preserved', async context => {
  context.mock.method(globalThis, 'fetch', async (input: string) => {
    const url = new URL(input, 'http://localhost')
    assert.equal(url.searchParams.has('min_stations'), false)
    assert.equal(url.searchParams.get('max_stations'), '0')
    return Response.json({ items: [], total: 0, limit: 20, offset: 0 })
  })
  await getMetroTop({ sort: 'stations', maxStations: 0, limit: 20, offset: 0 })
})

test('rating API error is surfaced to the page', async context => {
  context.mock.method(globalThis, 'fetch', async () => Response.json({ error: 'Ошибка рейтинга' }, { status: 500 }))
  await assert.rejects(getMetroTop({ sort: 'name', limit: 20, offset: 0 }), /Ошибка рейтинга/)
})
