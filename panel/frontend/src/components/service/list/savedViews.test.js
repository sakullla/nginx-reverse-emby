import { beforeEach, describe, expect, it } from 'vitest'
import {
  SAVED_VIEWS_KEY,
  SAVED_VIEWS_LIMIT,
  deleteView,
  readSavedViews,
  sameViewQuery,
  saveView,
  viewQueryFromRoute
} from './savedViews.js'

beforeEach(() => {
  localStorage.clear()
})

describe('services saved views', () => {
  it('keeps only view keys from the route query and maps the legacy agentId', () => {
    expect(viewQueryFromRoute({ kind: 'port', page: '3', agentId: 'edge-1', q: ' emby ', foo: 'x' }))
      .toEqual({ kind: 'port', agent_id: 'edge-1', q: 'emby' })
    expect(viewQueryFromRoute({ agent_id: 'local', agentId: 'edge-1', via_agent_id: 'hk', sort: 'name', page_size: '100' }))
      .toEqual({ agent_id: 'local', via_agent_id: 'hk', sort: 'name', page_size: '100' })
    expect(sameViewQuery({ kind: 'web' }, { kind: 'web', page: '2' })).toBe(true)
    expect(sameViewQuery({ kind: 'web' }, { kind: 'web', tag: 'a' })).toBe(false)
  })

  it('saves (newest first, replacing by name), reads back and deletes in localStorage nre_services_saved_views', () => {
    let views = saveView('Failures', { status: 'failed', page: '2' })
    views = saveView('HK', { agent_id: 'edge-1' }, views)
    expect(views.map((view) => view.name)).toEqual(['HK', 'Failures'])
    expect(JSON.parse(localStorage.getItem(SAVED_VIEWS_KEY))[1].query).toEqual({ status: 'failed' })

    views = saveView('Failures', { status: 'failed', kind: 'port' }, views)
    expect(views.map((view) => view.name)).toEqual(['Failures', 'HK'])
    expect(readSavedViews()[0].query).toEqual({ status: 'failed', kind: 'port' })

    views = deleteView(views[1].id, views)
    expect(readSavedViews().map((view) => view.name)).toEqual(['Failures'])
    expect(saveView('   ', { kind: 'web' }, views)).toBe(views)
  })

  it('caps the number of views and survives broken storage content', () => {
    let views = []
    for (let i = 0; i < SAVED_VIEWS_LIMIT + 5; i += 1) views = saveView(`v${i}`, { tag: `t${i}` }, views)
    expect(readSavedViews()).toHaveLength(SAVED_VIEWS_LIMIT)
    localStorage.setItem(SAVED_VIEWS_KEY, '{oops')
    expect(readSavedViews()).toEqual([])
    localStorage.setItem(SAVED_VIEWS_KEY, JSON.stringify([{ name: '' }, null, { name: 'ok', query: { kind: 'web' } }]))
    expect(readSavedViews()).toEqual([{ id: 'view-ok', name: 'ok', query: { kind: 'web' } }])
  })
})
