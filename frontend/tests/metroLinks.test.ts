import assert from 'node:assert/strict'
import { test } from 'node:test'
import { getRuwikiLinks } from '../src/api/metro.ts'

test('RuWiki is preferred and enwiki is used as fallback', async context => {
  context.mock.method(globalThis, 'fetch', async (input: string) => {
    const url = new URL(input)
    assert.equal(url.searchParams.get('sitefilter'), 'ruwiki|enwiki')
    return Response.json({
      entities: {
        Q1: { sitelinks: { ruwiki: { title: 'Станция Мира' }, enwiki: { title: 'Peace Station' } } },
        Q2: { sitelinks: { enwiki: { title: 'Test Station' } } },
        Q3: { sitelinks: {} },
      },
    })
  })

  assert.deepEqual(await getRuwikiLinks(['Q1', 'Q2', 'Q3', 'invalid']), {
    Q1: 'https://ru.ruwiki.ru/wiki/%D0%A1%D1%82%D0%B0%D0%BD%D1%86%D0%B8%D1%8F_%D0%9C%D0%B8%D1%80%D0%B0',
    Q2: 'https://en.wikipedia.org/wiki/Test_Station',
  })
})
