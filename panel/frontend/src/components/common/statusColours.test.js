import { readFileSync, readdirSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { presentCertificate } from '../certs/certificatePresentation.js'
import OperationStatus from '../operations/OperationStatus.vue'
import PluginOperationTimeline from '../operations/PluginOperationTimeline.vue'
import { listenerStatus, nodeStatus } from '../pickers/pickerStatus.js'
import PkiStatusBadge from '../pki/PkiStatusBadge.vue'
import { executionGroup, executionTone } from '../plugins/pluginAgentStatus.js'
import { repositorySourceStatus, repositoryStatusBadgeTone } from '../../utils/pluginSourceStatus.js'

// One meaning, one colour on the resource pages (see utils/statusSemantics).
describe('status colours of the resource pages', () => {
  it.each([
    ['online', 'success', '在线'],
    ['offline', 'danger', '离线'],
    ['failed', 'warning', '同步失败'],
    ['pending', 'info', '同步中'],
    ['constructor', 'success', '在线']
  ])('picks a %s node as %s', (status, tone, label) => {
    expect(nodeStatus({ status })).toMatchObject({ tone, label })
  })

  it('marks relay listeners by their own state', () => {
    expect(listenerStatus({ enabled: false, status: 'failed' }).tone).toBe('neutral')
    expect(listenerStatus({ enabled: true, status: 'failed' }).tone).toBe('danger')
    expect(listenerStatus({ enabled: true, status: 'pending' }).tone).toBe('info')
    expect(listenerStatus({ enabled: true, status: 'active' }).tone).toBe('success')
  })

  it.each([
    ['offline', 'danger', 'issue'],
    ['activation_failed', 'danger', 'issue'],
    ['degraded', 'warning', 'issue'],
    ['unsynced', 'warning', 'waiting'],
    ['applying', 'info', 'waiting'],
    ['', 'info', 'waiting'],
    ['stopped', 'neutral', 'waiting'],
    ['ready', 'success', 'ready']
  ])('shows plugin state "%s" as %s and lists it under %s', (state, tone, group) => {
    expect(executionTone(state)).toBe(tone)
    expect(executionGroup(state)).toBe(group)
  })

  it.each([
    [{ status: 'issuing' }, 'pending'],
    [{ status: 'error' }, 'failed'],
    [{ status: 'active', not_after: '2026-01-04T00:00:00Z' }, 'warning'],
    [{ status: 'active', not_after: '2025-12-31T00:00:00Z' }, 'danger'],
    [{ status: 'active', not_after: '2026-06-01T00:00:00Z' }, 'active']
  ])('presents certificate %o as %s', (cert, status) => {
    const row = presentCertificate({ id: 1, domain: 'a.example.com', enabled: true, ...cert }, (key) => key, Date.parse('2026-01-01T00:00:00Z'))
    expect(row.status).toBe(status)
  })

  it.each([
    [{ last_result: 'running' }, 'info'],
    [{ last_result: 'failed' }, 'danger'],
    [{ last_result: 'cancelled' }, 'neutral'],
    [{ current_resolved_oid: 'abc', last_result: 'succeeded' }, 'success'],
    [{}, 'info']
  ])('shows repository source %o as %s', (source, tone) => {
    expect(repositoryStatusBadgeTone(repositorySourceStatus(source))).toBe(tone)
  })

  it.each([
    ['running', 'info'],
    ['retiring', 'info'],
    ['degraded', 'warning'],
    ['failed_closed', 'danger'],
    ['healthy', 'success'],
    ['', 'neutral']
  ])('shows PKI state "%s" as %s', (status, tone) => {
    expect(mount(PkiStatusBadge, { props: { status, label: 'x' } }).attributes('data-status')).toBe(tone)
  })

  it.each([
    ['applying', 'ring'],
    ['degraded', 'triangle'],
    ['failed', 'square'],
    ['applied', 'dot'],
    ['superseded', 'dash']
  ])('draws a %s operation with the %s shape', (uiStatus, shape) => {
    const wrapper = mount(OperationStatus, { props: { operation: { operation_id: 'op', ui_status: uiStatus } } })
    expect(wrapper.get('.status-mark').attributes('data-shape')).toBe(shape)
  })

  it('keeps cancelled operations neutral and running ones informational in the timeline', () => {
    const wrapper = mount(PluginOperationTimeline, {
      props: {
        operations: ['running', 'cancelled', 'degraded', 'failed', 'succeeded'].map((status, index) => ({
          id: `op-${index}`, kind: 'upgrade', status, created_at: `2026-01-0${5 - index}T00:00:00Z`
        }))
      }
    })
    expect(wrapper.findAll('.plugin-operation-timeline__mark').map((mark) => mark.attributes('data-tone')))
      .toEqual(['info', 'neutral', 'warning', 'danger', 'success'])
  })
})

describe('colour sources of the resource pages', () => {
  const src = resolve(process.cwd(), 'src')
  const roots = [
    ...['alerts', 'certs', 'common', 'egress', 'help', 'logs', 'mcp', 'operations', 'pickers', 'pki', 'plugins', 'relay', 'telegram', 'settings']
      .map((name) => `components/${name}`),
    ...['workbench', 'composer', 'fields'].map((name) => `components/service/${name}`),
    'pages/plugins'
  ]
  const files = roots.flatMap((root) => readdirSync(join(src, root), { recursive: true })
    .map((name) => join(src, root, name))
    .filter((name) => /\.(vue|css)$/.test(name)))
  const styleOf = (file) => {
    const text = readFileSync(file, 'utf8')
    return file.endsWith('.css') ? text : text.slice(text.indexOf('<style'))
  }

  it('uses theme tokens; only the code sample keeps fixed neutral colours', () => {
    const fixed = files.filter((file) => /#[0-9a-f]{3,8}\b/i.test(styleOf(file))).map((file) => relative(src, file).replaceAll('\\', '/'))
    expect(fixed.filter((file) => !file.endsWith('ThemeModePreview.vue'))).toEqual(['components/mcp/McpConfigSnippet.vue'])
    const code = styleOf(join(src, 'components/mcp/McpConfigSnippet.vue')).match(/#[0-9a-f]{6}\b/gi)
    for (const hex of code) {
      const channels = [1, 3, 5].map((index) => Number.parseInt(hex.slice(index, index + 2), 16))
      expect(Math.max(...channels) - Math.min(...channels), hex).toBeLessThanOrEqual(8)
    }
  })

  it('keeps solid status fills for text and draws lines and shapes with the mark tokens', () => {
    const misused = files.filter((file) => /--color-(success|warning|danger|info)-solid/.test(styleOf(file)))
    expect(misused).toEqual([])
  })

  // Token contrast is tested in ThemeContext.test.mjs; opacity on top of it
  // would bring this usable text below 4.5:1 again.
  it.each([
    ['components/alerts/AlertRuleDrawer.vue', /\.channel-(picker|option(?!__icon))/],
    ['components/alerts/AlertRulesPanel.vue', /\.rule-(routing|channel)/],
    ['components/base/FilterToolbar.vue', /\.filter-toolbar__search-kbd/],
    ['components/base/BaseTagsInput.vue', /\.base-tags__chip/]
  ])('%s does not fade text that stays in use', (file, target) => {
    const css = styleOf(join(src, file)).replace(/\/\*[\s\S]*?\*\//g, '')
    const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
      .map(([, selectors, body]) => ({ selectors: selectors.split(',').map((selector) => selector.trim()), body }))
      // The last compound is the element the rule styles.
      .filter(({ selectors }) => selectors.some((selector) => target.test(selector.split(/[\s>+~]+/).at(-1))))
    expect(rules.length).toBeGreaterThan(0)
    expect(rules.filter(({ body }) => /(^|[;\s])opacity\s*:/.test(body)).map(({ selectors }) => selectors.join(', '))).toEqual([])
  })
})
