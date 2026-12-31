import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginsPage from './PluginsPage.vue'
import { chooseListMore, listMoreEntry } from '../../components/plugins/pluginTestHelpers.js'
import { setLocale } from '../../i18n/index.js'
import { collectLeakedChinese } from '../../test/zeroLeak'

const mocks = vi.hoisted(() => ({
  fetchPlugins: vi.fn(),
  fetchPluginDetail: vi.fn(),
  fetchPluginUIRoutes: vi.fn(),
  refreshActor: vi.fn(),
  push: vi.fn(),
  replace: vi.fn(),
  actor: { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
}))
const routeState = reactive({ query: {} })
vi.mock('vue-router', async (original) => {
  const actual = await original()
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({ push: mocks.push, replace: mocks.replace })
  }
})
vi.mock('../../api', () => ({ fetchPluginUIRoutes: mocks.fetchPluginUIRoutes }))
vi.mock('../../api/plugins', () => ({ fetchPlugins: mocks.fetchPlugins, fetchPluginDetail: mocks.fetchPluginDetail }))
vi.mock('../../context/useAccessControl', async (original) => {
  const actual = await original()
  return {
    ...actual,
    useAccessControl: () => ({
      actor: { get value() { return mocks.actor } },
      refreshActor: mocks.refreshActor
    })
  }
})

const mountedWrappers = []

function detail(id, group, overrides = {}) {
  return {
    plugin: {
      plugin_id: id,
      current_lifecycle: 'active',
      runtime_kind: 'rpc-service',
      runtime_abi: 'nre:rpc/v1',
      active_source_kind: 'official',
      active_source_risk_label: '低',
      ...(overrides.plugin || {})
    },
    package: {
      version: '1.0.0',
      ...(overrides.package || {}),
      manifest: { name: id, ...((overrides.package && overrides.package.manifest) || {}) }
    },
    instances: overrides.instances !== undefined ? overrides.instances : [{ id: `${id}-instance`, resource_group_id: group, targets: ['edge-a'] }],
    agent_statuses: overrides.agent_statuses !== undefined ? overrides.agent_statuses : [{ instance_id: `${id}-instance`, runtime_state: 'active' }],
    published_entries: overrides.published_entries || []
  }
}

function withHTTPBackend(value, providers = [{ id: 'default', display_name: 'Default' }]) {
  return detail(value.plugin.plugin_id, value.instances[0]?.resource_group_id || 'group-a', {
    ...value,
    package: {
      ...(value.package || {}),
      manifest: { ...(value.package?.manifest || {}), http_backend_providers: providers }
    }
  })
}

function summaryItem(id, overrides = {}) {
  const { summary: summaryOverrides, ...pluginOverrides } = overrides
  return {
    plugin_id: id,
    active_version: '1.0.0',
    current_lifecycle: 'active',
    desired_lifecycle: 'enabled',
    runtime_kind: 'rpc-service',
    runtime_abi: 'nre:rpc/v1',
    active_source_id: 'official',
    active_source_kind: 'official',
    active_source_risk_label: '低',
    ...pluginOverrides,
    summary: {
      name: id,
      description: '',
      has_http_backend: false,
      ui_route_id: '',
      instance_count: 1,
      target_agent_count: 1,
      abnormal_agent_count: 0,
      published_entry_count: 0,
      accessible_entry_count: 0,
      first_published_url: '',
      available_update: null,
      ...(summaryOverrides || {})
    }
  }
}

function mountPage() {
  const wrapper = mount(PluginsPage, {
    global: {
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

async function openFilters(wrapper) {
  if (!wrapper.find('[data-testid="filter-toolbar-panel"]').exists()) {
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
  }
}

function searchInput(wrapper) {
  return wrapper.get('[data-testid="filter-toolbar-search"]')
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
  while (mountedWrappers.length) {
    mountedWrappers.pop().unmount()
  }
  document.body.innerHTML = ''
})

beforeEach(() => {
  localStorage.removeItem('view:installed-plugins')
  routeState.query = {}
  mocks.actor = { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
  mocks.fetchPlugins.mockReset().mockResolvedValue([{ plugin_id: 'visible' }, { plugin_id: 'foreign' }])
  mocks.fetchPluginDetail.mockReset().mockImplementation(async (id) => id === 'visible' ? detail(id, 'group-a') : detail(id, 'group-b'))
  mocks.refreshActor.mockReset()
  mocks.fetchPluginUIRoutes.mockReset().mockRejectedValue(new Error('ui routes unavailable'))
  mocks.push.mockReset()
  mocks.replace.mockReset().mockImplementation((location) => {
    if (location && Object.hasOwn(location, 'query')) {
      routeState.query = { ...(location.query || {}) }
    }
  })
})

describe('PluginsPage', () => {
  it('keeps installed plugins without visible instances and hides foreign instance facts', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('visible')
    expect(wrapper.text()).toContain('foreign')
    // A legacy instance without per-node evidence confirms only its lifecycle.
    expect(wrapper.text()).toContain('已启用')
    expect(wrapper.text()).toContain('尚未部署')
    // Only a source that is not official is worth a mark.
    expect(wrapper.text()).not.toContain('官方来源')
    expect(wrapper.text()).not.toContain('nre:rpc/v1')
    expect(wrapper.text()).not.toContain('可见实例')
  })

  it('shows an installed plugin with no instances so the actor can open detail', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'fresh' }])
    mocks.fetchPluginDetail.mockResolvedValue({
      plugin: { plugin_id: 'fresh', current_lifecycle: 'disabled', active_source_kind: 'official' },
      package: { version: '1.0.0', manifest: { name: 'Fresh Plugin' } },
      instances: [],
      agent_statuses: [],
      published_entries: []
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('Fresh Plugin')
    expect(wrapper.text()).toContain('尚未部署')
    expect(wrapper.find('main').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugin-row"] [data-testid="resource-row-title"]').attributes('href')).toBe('/plugins/fresh')
    expect(wrapper.findAll('a a, a button')).toHaveLength(0)
    await wrapper.get('[data-test="plugin-row"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/fresh')
    mocks.push.mockClear()
    await chooseListMore(wrapper, 'view-card')
    expect(wrapper.find('a[data-test="plugin-card-title-link"]').attributes('href')).toBe('/plugins/fresh')
    expect(wrapper.findAll('a a, a button')).toHaveLength(0)
    await wrapper.get('[data-test="plugin-card"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/fresh')
  })

  it('renders the shared page header, filter toolbar and a compact list by default', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('h1').text()).toBe('已安装插件')
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugins-open-marketplace"]').attributes('href')).toBe('/plugins/marketplace')
    expect(wrapper.find('.plugins-toolbar [data-testid="filter-toolbar"]').exists() || wrapper.find('[data-testid="filter-toolbar"]').exists()).toBe(true)
    expect((await listMoreEntry(wrapper, 'view-list')).getAttribute('aria-checked')).toBe('true')
    expect(wrapper.find('[data-test="installed-plugins-table"]').exists()).toBe(true)
    expect(wrapper.find('.plugin-grid').exists()).toBe(false)
    expect(localStorage.getItem('view:installed-plugins')).toBe('list')
  })

  it('keeps an explicitly stored card view preference', async () => {
    localStorage.setItem('view:installed-plugins', 'card')
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.plugin-grid').exists()).toBe(true)
    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(2)
  })

  it('shows SkeletonList while loading', () => {
    const wrapper = mountPage()
    expect(wrapper.find('.skeleton-list').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)
  })

  it('shows ErrorState with retry when loading fails', async () => {
    mocks.fetchPlugins.mockRejectedValue(new Error('backend unavailable'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.error-state-container').exists()).toBe(true)
    expect(wrapper.text()).toContain('读取失败')
    expect(wrapper.text()).toContain('backend unavailable')
    expect(wrapper.get('[data-test="plugins-open-marketplace"]').attributes('href')).toBe('/plugins/marketplace')
    expect(wrapper.findAll('button').some((button) => button.text().includes('重试'))).toBe(true)
    expect(wrapper.text()).not.toContain('Cloudflare DNS')
  })

  it('keeps every installed summary visible when one plugin detail fails', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: 'resource-acceleration', active_source_kind: 'official', current_lifecycle: 'active' },
      { plugin_id: 'cloudflare-dns', active_source_kind: 'official', current_lifecycle: 'active' }
    ])
    mocks.fetchPluginDetail.mockImplementation(async (id) => {
      if (id === 'resource-acceleration') throw new Error('active plugin package is unavailable')
      return detail(id, 'group-a', { package: { version: '0.1.4', manifest: { name: 'Cloudflare DNS' } } })
    })

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.text()).toContain('resource-acceleration')
    expect(wrapper.text()).toContain('Cloudflare DNS')
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(2)
    expect(wrapper.text()).toContain('1 个插件的详情读取失败')
    expect(wrapper.text()).toContain('打开详情重试')
  })

  it('retries failed details in place and only exposes the recovered actor-visible nodes', async () => {
    mocks.fetchPlugins.mockResolvedValue([summaryItem('summary'), { plugin_id: 'foreign' }, { plugin_id: 'visible' }])
    mocks.fetchPluginDetail.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountPage()
    await flushPromises()
    const pending = Promise.withResolvers()
    mocks.fetchPluginDetail.mockReturnValueOnce(pending.promise)
    await wrapper.get('[data-test="plugins-retry-details"]').trigger('click')
    expect(wrapper.get('[data-test="plugins-refresh"]').attributes('disabled')).toBeDefined()
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(3)
    pending.resolve(detail('foreign', 'group-b', {
      published_entries: [{ agent_id: 'edge-a', enabled: true, accessible: true, frontend_url: 'private.internal' }]
    }))
    await flushPromises()
    expect(mocks.fetchPluginDetail.mock.calls.map(([id]) => id)).toEqual(['foreign', 'visible', 'foreign'])
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-test="plugins-retry-details"]').exists()).toBe(false)
    const recovered = wrapper.findAll('[data-test="plugin-row"]')[1]
    expect(recovered.text()).toContain('foreign')
    expect(recovered.find('[data-test="plugin-nodes"]').exists()).toBe(false)
    expect(recovered.find('[data-test="plugin-open-entry"]').exists()).toBe(false)
  })

  it('shows an empty state that points to the marketplace', async () => {
    mocks.fetchPlugins.mockResolvedValue([])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('还没有已安装的插件')
    expect(wrapper.get('[data-test="plugins-empty-onboarding"] a').attributes('href')).toBe('/plugins/marketplace')
    expect(wrapper.find('a[href="/plugins/marketplace"]').exists()).toBe(true)
  })

  it('distinguishes undeployed, unpublished HTTP, available, and abnormal plugins', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: 'fresh' },
      { plugin_id: 'waiting' },
      { plugin_id: 'ready' },
      { plugin_id: 'broken' }
    ])
    mocks.fetchPluginDetail.mockImplementation(async (id) => {
      if (id === 'fresh') {
        return detail(id, 'group-a', { instances: [], agent_statuses: [], published_entries: [] })
      }
      if (id === 'waiting') {
        return withHTTPBackend(detail(id, 'group-a', { published_entries: [] }))
      }
      if (id === 'ready') {
        return withHTTPBackend(detail(id, 'group-a', {
          published_entries: [{
            rule_id: 12,
            agent_id: 'edge-a',
            frontend_url: 'https://ready.example.com',
            enabled: true,
            accessible: true
          }]
        }))
      }
      return withHTTPBackend(detail(id, 'group-a', {
        published_entries: [{
          rule_id: 13,
          agent_id: 'edge-a',
          frontend_url: 'https://broken.example.com',
          enabled: true,
          accessible: false
        }]
      }))
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-undeployed"]').text()).toBe('尚未部署')
    expect(wrapper.find('[data-test="plugin-task-status-unpublished"]').text()).toBe('待发布')
    expect(wrapper.find('[data-test="plugin-task-status-available"]').text()).toBe('已可用')
    expect(wrapper.find('[data-test="plugin-task-status-abnormal"]').text()).toBe('异常')
    expect(wrapper.findAll('[data-test="plugin-open-entry"]').map((link) => link.text().trim())).toEqual([
      'ready.example.com'
    ])
    expect(wrapper.get('[data-test="plugin-item-note"]').text()).toContain('当前没有可用入口')
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
  })

  it('separates ready, unconfirmed and old node counts without fetching individual plugins', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('waiting', { summary: { target_agent_count: 2, ready_agent_count: 0 } }),
      summaryItem('partial', { summary: { target_agent_count: 2, ready_agent_count: 1, abnormal_agent_count: 1 } }),
      summaryItem('unknown')
    ])
    const wrapper = mountPage()
    await flushPromises()
    const rows = wrapper.findAll('[data-test="plugin-row"]')
    expect(rows[0].text()).toContain('0/2 个节点已生效')
    expect(rows[0].text()).toContain('等待节点确认')
    expect(rows[0].get('[data-test="plugin-quick-action"]').attributes('href')).toBe('/plugins/waiting?tab=nodes&scope=all&state=pending')
    expect(rows[1].text()).toContain('1/2 个节点已生效')
    expect(rows[1].get('[data-test="plugin-quick-action"]').attributes('href')).toBe('/plugins/partial?tab=nodes&scope=all&state=issues')
    expect(rows[2].text()).toContain('已启用')
    expect(rows[2].text()).not.toContain('已生效')
    expect(mocks.fetchPluginDetail).not.toHaveBeenCalled()
  })

  it('does not treat a deployed non-HTTP plugin as waiting to publish', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'helper' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('helper', 'group-a', {
      agent_statuses: [{ instance_id: 'helper-instance', agent_id: 'edge-a', runtime_state: 'ready' }],
      published_entries: []
    }))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-available"]').text()).toBe('已可用')
    expect(wrapper.find('[data-test="plugin-task-status-unpublished"]').exists()).toBe(false)
  })

  it('does not show hidden-group published entries when no instances remain visible', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'foreign' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('foreign', 'group-b', {
      published_entries: [{
        rule_id: 22,
        agent_id: 'edge-b',
        frontend_url: 'https://hidden-group.example.com',
        enabled: true,
        accessible: true
      }]
    })))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-undeployed"]').text()).toBe('尚未部署')
    expect(wrapper.text()).not.toContain('https://hidden-group.example.com')
    expect(wrapper.find('[data-test="plugin-task-status-available"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-task-status-unpublished"]').exists()).toBe(false)
  })

  it('does not let another group entry mark a visible unpublished instance as available', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'split' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('split', 'group-a', {
      instances: [
        { id: 'split-visible', resource_group_id: 'group-a', targets: ['edge-a'], bindings: [] },
        { id: 'split-hidden', resource_group_id: 'group-b', targets: ['edge-b'], bindings: [{ target_agent_id: 'edge-b' }] }
      ],
      agent_statuses: [
        { instance_id: 'split-visible', runtime_state: 'active' },
        { instance_id: 'split-hidden', runtime_state: 'active' }
      ],
      published_entries: [{
        rule_id: 21,
        agent_id: 'edge-b',
        frontend_url: 'https://other-group.example.com',
        enabled: true,
        accessible: true
      }]
    })))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-unpublished"]').text()).toBe('待发布')
    expect(wrapper.text()).not.toContain('https://other-group.example.com')
    expect(wrapper.find('[data-test="plugin-task-status-available"]').exists()).toBe(false)
  })

  it('keeps every published entry for an admin actor', async () => {
    mocks.actor = { permissions: ['*'], visible_resource_groups: [] }
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'ready' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('ready', 'group-b', {
      instances: [{ id: 'ready-instance', resource_group_id: 'group-b', targets: ['edge-b'] }],
      published_entries: [{
        rule_id: 12,
        agent_id: 'edge-b',
        frontend_url: 'https://admin-visible.example.com',
        enabled: true,
        accessible: true
      }]
    })))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-available"]').text()).toBe('已可用')
    expect(wrapper.get('[data-test="plugin-open-entry"]').text()).toContain('admin-visible.example.com')
    expect(wrapper.get('[data-test="plugin-open-entry"]').attributes('href')).toBe('https://admin-visible.example.com')
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
  })

  it('counts pending activation failures in the legacy list and opens the same issues across instances', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'gateway' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('gateway', 'group-a', {
      agent_statuses: [
        { instance_id: 'gateway-instance', agent_id: 'edge-a', runtime_state: 'active' },
        { instance_id: 'gateway-instance', agent_id: 'edge-a', target_scope: 'pending', runtime_state: 'activation_failed' }
      ]
    }))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-item-note"]').attributes('href')).toBe('/plugins/gateway?tab=nodes&scope=all&state=issues')
    expect(wrapper.find('[data-test="plugin-task-status-available"]').exists()).toBe(false)
  })

  it('marks failed node runtimes as abnormal even without a published entry', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'helper' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('helper', 'group-a', {
      agent_statuses: [{ instance_id: 'helper-instance', runtime_state: 'failed' }]
    }))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-abnormal"]').text()).toBe('异常')
    expect(wrapper.find('[data-test="plugin-task-status-unpublished"]').exists()).toBe(false)
  })

  it('shows a degraded plugin as on its detail page and keeps other failures red', async () => {
    routeState.query = { status: 'abnormal' }
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('partly-failed', { current_lifecycle: 'degraded', summary: { instance_count: 1, abnormal_agent_count: 1 } }),
      summaryItem('all-nodes-failed', { summary: { instance_count: 1, target_agent_count: 1, abnormal_agent_count: 1 } }),
      summaryItem('some-nodes-failed', { summary: { instance_count: 1, target_agent_count: 3, abnormal_agent_count: 1 } }),
      summaryItem('unreachable', { summary: { instance_count: 1, has_http_backend: true, published_entry_count: 1, accessible_entry_count: 0 } })
    ])
    const wrapper = mountPage()
    await flushPromises()
    const states = wrapper.findAll('[data-test="plugin-task-status-abnormal"]').map((el) => [el.text(), el.attributes('data-shape') || el.find('[data-shape]').attributes('data-shape')])
    expect(states.map((state) => state.join(' ')).sort()).toEqual(['已降级 triangle', '已降级 triangle', '异常 square', '异常 square'].sort())
  })

  it('filters plugins by search query', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'alpha' }, { plugin_id: 'beta' }])
    mocks.fetchPluginDetail.mockImplementation(async (id) => id === 'alpha' ? detail(id, 'group-a') : detail(id, 'group-a'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('beta')

    expect(searchInput(wrapper).attributes('placeholder')).toBe('搜索插件或域名')
    await searchInput(wrapper).setValue('alpha')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).not.toContain('beta')
  })

  it('filters plugins by task status', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'alpha' }, { plugin_id: 'beta' }])
    mocks.fetchPluginDetail.mockImplementation(async (id) => (
      id === 'alpha'
        ? withHTTPBackend(detail(id, 'group-a', {
          published_entries: [{
            rule_id: 8,
            agent_id: 'edge-a',
            frontend_url: 'https://alpha.example.com',
            enabled: true,
            accessible: true
          }]
        }))
        : detail(id, 'group-a', { instances: [], agent_statuses: [] })
    ))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('beta')

    await openFilters(wrapper)
    await wrapper.get('[data-test="plugins-filter-available"]').trigger('click')
    await flushPromises()
    const rows = wrapper.findAll('[data-test="plugin-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('alpha')
    expect(wrapper.get('[data-testid="filter-chip-status"]').text()).toContain('状态：已可用')
    await wrapper.get('[data-testid="filter-chip-status"] button').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(2)
  })

  it('exposes task-status filters with live counts in the filter panel', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await openFilters(wrapper)
    expect(wrapper.findAll('.plugins-filter__label').map((label) => label.text())).toEqual([
      '全部',
      '尚未部署',
      '待发布',
      '已可用',
      '已停用',
      '异常'
    ])
    expect(wrapper.get('[data-test="plugins-filter-count-all"]').text()).toBe('2')
    expect(wrapper.get('[data-test="plugins-filter-count-available"]').text()).toBe('1')
    expect(wrapper.get('[data-test="plugins-filter-count-undeployed"]').text()).toBe('1')
    expect(wrapper.get('[data-test="plugins-filter-count-disabled"]').text()).toBe('0')
  })

  it('marks task-status chips with aria-pressed instead of a half tablist', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'alpha' }, { plugin_id: 'beta' }])
    mocks.fetchPluginDetail.mockImplementation(async (id) => (
      id === 'alpha'
        ? withHTTPBackend(detail(id, 'group-a', {
          published_entries: [{
            rule_id: 8,
            agent_id: 'edge-a',
            frontend_url: 'https://alpha.example.com',
            enabled: true,
            accessible: true
          }]
        }))
        : detail(id, 'group-a', { instances: [], agent_statuses: [] })
    ))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[role="tablist"]').exists()).toBe(false)
    await openFilters(wrapper)
    expect(wrapper.get('[data-test="plugins-filter-all"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-test="plugins-filter-available"]').attributes('aria-pressed')).toBe('false')
    await wrapper.get('[data-test="plugins-filter-available"]').trigger('click')
    expect(wrapper.get('[data-test="plugins-filter-available"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-test="plugins-filter-all"]').attributes('aria-pressed')).toBe('false')
  })

  it('opens the installed plugin detail from the table with the keyboard', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'ready' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('ready', 'group-a', {
      published_entries: [{
        rule_id: 12,
        agent_id: 'edge-a',
        frontend_url: 'https://ready.example.com',
        enabled: true,
        accessible: true
      }]
    })))
    const wrapper = mountPage()
    await flushPromises()
    // The row title is a real link, so keyboard users reach the detail with Tab + Enter.
    const title = wrapper.get('[data-test="installed-plugins-table"] [data-testid="resource-row-title"]')
    expect(title.element.tagName).toBe('A')
    expect(title.attributes('href')).toBe('/plugins/ready')
    // The title link is the single Tab stop; the clickable row itself stays out of the tab order.
    expect(wrapper.get('[data-test="plugin-row"]').attributes('tabindex')).toBe('-1')
    await wrapper.get('[data-test="plugin-row"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/ready')
  })

  it('keeps inline table actions keyboard-activatable without row navigation and opens manage page in current window', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'managed' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('managed', 'group-a', { instances: [], agent_statuses: [], published_entries: [] }))
    mocks.fetchPluginUIRoutes.mockResolvedValue([{ id: 'managed', href: '/ui/managed/' }])
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => {})
    const wrapper = mountPage()
    await flushPromises()

    // Card view also renders an inline same-window <a> without target="_blank".
    await chooseListMore(wrapper, 'view-card')
    const cardManage = wrapper.get('[data-test="plugin-open-manage"]')
    expect(cardManage.element.tagName).toBe('A')
    expect(cardManage.attributes('href')).toBe('/ui/managed/')
    expect(cardManage.attributes('target')).toBeUndefined()
    await cardManage.trigger('click')
    expect(openSpy).not.toHaveBeenCalled()
    expect(mocks.push).not.toHaveBeenCalled()

    await chooseListMore(wrapper, 'view-list')
    const manage = wrapper.get('[data-test="installed-plugins-table"] [data-test="plugin-open-manage"]')
    expect(manage.element.tagName).toBe('A')
    expect(manage.attributes('href')).toBe('/ui/managed/')
    expect(manage.attributes('target')).toBeUndefined()

    // Enter on the inline link keeps its default activation and does not
    // trigger the row's navigation to the plugin detail.
    const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    manage.element.dispatchEvent(enter)
    expect(enter.defaultPrevented).toBe(false)
    expect(mocks.push).not.toHaveBeenCalled()

    // Clicking the link opens in the current window via native <a> navigation (never window.open).
    await manage.trigger('click')
    expect(openSpy).not.toHaveBeenCalled()
    expect(mocks.push).not.toHaveBeenCalled()

    // Clicking the row body still opens the plugin detail.
    openSpy.mockRestore()
    await wrapper.get('[data-test="plugin-row"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/managed')
  })

  it('switches the installed catalog between compact rows and cards', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'ready' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('ready', 'group-a', {
      published_entries: [{
        rule_id: 12,
        agent_id: 'edge-a',
        frontend_url: 'https://ready.example.com',
        enabled: true,
        accessible: true
      }]
    })))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.plugin-grid').exists()).toBe(false)
    expect(wrapper.find('[data-test="installed-plugins-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="installed-plugins-table"]').text()).toContain('ready')
    expect(wrapper.find('[data-test="installed-plugins-table"]').text()).toContain('ready.example.com')
    expect(wrapper.get('[data-test="installed-plugins-table"] [data-testid="resource-row-title"]').text()).toBe('ready')
    expect(wrapper.find('[data-test="installed-plugins-table"]').text()).not.toContain('打开管理页')
    const entry = wrapper.get('[data-test="installed-plugins-table"] [data-test="plugin-open-entry"]')
    expect(entry.attributes('href')).toBe('https://ready.example.com')
    await entry.trigger('click')
    expect(mocks.push).not.toHaveBeenCalled()
    await wrapper.find('[data-test="plugin-row"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/ready')

    await chooseListMore(wrapper, 'view-card')
    expect(wrapper.find('.plugin-grid').exists()).toBe(true)
    expect(wrapper.find('[data-test="installed-plugins-table"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(1)
  })

  it('shows the first published HTTP domain and opens it instead of the management page', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'ready' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('ready', 'group-a', {
      published_entries: [
        {
          rule_id: 12,
          agent_id: 'edge-a',
          frontend_url: 'https://ready.example.com',
          enabled: true,
          accessible: true
        },
        {
          rule_id: 13,
          agent_id: 'edge-a',
          frontend_url: 'https://second.example.com',
          enabled: true,
          accessible: true
        }
      ]
    })))
    const wrapper = mountPage()
    await flushPromises()
    const entry = wrapper.get('[data-test="plugin-open-entry"]')
    expect(entry.text()).toContain('ready.example.com')
    expect(entry.text()).not.toContain('second.example.com')
    expect(entry.attributes('href')).toBe('https://ready.example.com')
    expect(entry.attributes('target')).toBe('_blank')
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="resource-row-title"]').attributes('href')).toBe('/plugins/ready')
    expect(wrapper.findAll('a a, a button')).toHaveLength(0)
  })

  it('does not fall back to a plugin management page when HTTP is undeployed', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'fresh' }])
    mocks.fetchPluginDetail.mockResolvedValue(withHTTPBackend(detail('fresh', 'group-a', {
      instances: [],
      agent_statuses: [],
      published_entries: []
    })))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-task-status-undeployed"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="plugin-open-entry"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
  })

  it('restores the requested catalog page, sorts by node count and links an issue to the nodes', async () => {
    routeState.query = { page: '2' }
    const many = Array.from({ length: 20 }, (_, i) => summaryItem('helper-' + i))
    mocks.fetchPlugins.mockResolvedValue([...many, summaryItem('gateway', {
      summary: { target_agent_count: 7, abnormal_agent_count: 2, has_http_backend: true }
    })])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(1)
    expect(wrapper.get('[data-test="plugin-item-note"]').attributes('href')).toBe('/plugins/gateway?tab=nodes&scope=all&state=issues')
    expect(wrapper.find('[data-test="plugin-task-status-abnormal"]').exists()).toBe(true)
    await chooseListMore(wrapper, 'sort-nodes')
    expect(routeState.query).toEqual({ sort: 'nodes' })
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(20)
    const first = wrapper.findAll('[data-test="plugin-row"]')[0]
    expect(first.get('[data-test="plugin-nodes"]').attributes('href')).toBe('/plugins/gateway?tab=nodes&scope=all')
    routeState.query = { page: '88', sort: 'nodes' }
    await flushPromises()
    expect(routeState.query).toEqual({ sort: 'nodes', page: '2' })
    expect(mocks.fetchPluginDetail).not.toHaveBeenCalled()
  })

  it('filters pending operations and never offers a credential-bearing public link', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('pending-app', {
        pending_kind: 'enable',
        pending_operation_id: 'op-1',
        summary: { first_published_url: 'https://user:unsafe@example.org' }
      }),
      summaryItem('regular', { summary: { first_published_url: 'https://media.example.org' } })
    ])
    const wrapper = mountPage()
    await flushPromises()
    await openFilters(wrapper)
    await wrapper.get('[data-test="plugins-filter-pending"]').trigger('click')
    expect(routeState.query).toEqual({ status: 'pending' })
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(1)
    expect(wrapper.get('[data-test="plugin-row"]').text()).toContain('pending-app')
    expect(wrapper.find('[data-test="plugin-open-entry"]').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('unsafe')
    expect(wrapper.get('[data-test="plugin-quick-action"]').attributes('href')).toBe('/plugins/pending-app')
  })

  it('offers a clear-filters action on empty filter match and paginates large plugin lists', async () => {
    const many = Array.from({ length: 24 }, (_, idx) => ({ plugin_id: `plugin-${String(idx + 1).padStart(2, '0')}` }))
    mocks.fetchPlugins.mockResolvedValue(many)
    mocks.fetchPluginDetail.mockImplementation(async (id) => detail(id, 'group-a'))
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(20)
    expect(wrapper.text()).toContain('第 1 / 2 页')

    await wrapper.findAll('.list-pagination__btn').find((btn) => btn.text() === '下一页').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(4)
    expect(wrapper.text()).toContain('第 2 / 2 页')

    await searchInput(wrapper).setValue('no-such-plugin')
    expect(wrapper.find('[data-test="plugins-filter-empty"]').exists()).toBe(true)
    await wrapper.get('[data-test="plugins-clear-filters"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(20)
    expect(wrapper.text()).toContain('第 1 / 2 页')
  })

  it('consumes GET /plugins summary projection in a single request without N+1 fetchPluginDetail calls', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('official.media', {
        active_version: '1.4.0',
        summary: {
          name: 'Emby 助手',
          description: '媒体访问入口',
          has_http_backend: true,
          instance_count: 1,
          target_agent_count: 3,
          abnormal_agent_count: 0,
          published_entry_count: 1,
          accessible_entry_count: 1,
          first_published_url: 'https://media.example.com',
          available_update: {
            version: '1.5.0',
            source_id: 'official',
            source_kind: 'official',
            digest: 'abc123'
          }
        }
      }),
      summaryItem('community.waf', {
        active_version: '2.0.1',
        active_source_id: 'community',
        active_source_kind: 'custom',
        summary: {
          name: '网站防火墙',
          has_http_backend: false,
          ui_route_id: 'waf-admin',
          instance_count: 1,
          target_agent_count: 2,
          abnormal_agent_count: 1
        }
      })
    ])
    mocks.fetchPluginUIRoutes.mockResolvedValue([{ id: 'waf-admin', href: '/ui/waf-admin/' }])

    const wrapper = mountPage()
    await flushPromises()

    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPluginDetail).not.toHaveBeenCalled()
    await chooseListMore(wrapper, 'view-card')
    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(2)
    expect(wrapper.text()).toContain('Emby 助手')
    expect(wrapper.text()).toContain('网站防火墙')
    expect(wrapper.get('[data-test="plugin-task-status-available"]').text()).toBe('已可用')
    expect(wrapper.get('[data-test="plugin-task-status-abnormal"]').text()).toBe('已降级')
    // A healthy plugin says what it does, a broken one what is wrong.
    expect(wrapper.text()).toContain('媒体访问入口')
    expect(wrapper.findAll('[data-test="plugin-item-note"]').map((el) => el.text())).toEqual(['1 个节点异常'])
    expect(wrapper.findAll('[data-test="plugin-unofficial-source"]')).toHaveLength(1)

    // Available update link points directly to the marketplace detail page and stops card click propagation.
    const updateLink = wrapper.get('[data-test="plugin-available-update"]')
    expect(updateLink.text()).toBe('可升级至 v1.5.0')
    expect(updateLink.attributes('href')).toBe('/plugins/marketplace/official.media?source=official')
    await updateLink.trigger('click')
    expect(mocks.push).not.toHaveBeenCalled()

    // ui_route_id from summary resolves the same-window manage link.
    const manageLink = wrapper.get('[data-test="plugin-open-manage"]')
    expect(manageLink.element.tagName).toBe('A')
    expect(manageLink.attributes('href')).toBe('/ui/waf-admin/')
    expect(manageLink.attributes('target')).toBeUndefined()

    // The compact list carries the same note, source mark and update link.
    await chooseListMore(wrapper, 'view-list')
    expect(wrapper.findAll('[data-test="installed-plugins-table"] [data-test="plugin-item-note"]').map((el) => el.text())).toEqual(['1 个节点异常'])
    expect(wrapper.findAll('[data-test="installed-plugins-table"] [data-test="plugin-unofficial-source"]')).toHaveLength(1)
    const tableUpdateLink = wrapper.get('[data-test="installed-plugins-table"] [data-test="plugin-available-update"]')
    expect(tableUpdateLink.text()).toBe('可升级至 v1.5.0')
    expect(tableUpdateLink.attributes('href')).toBe('/plugins/marketplace/official.media?source=official')
    await tableUpdateLink.trigger('click')
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('classifies deployed disabled plugins as disabled instead of available', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('paused-helper', {
        current_lifecycle: 'disabled',
        desired_lifecycle: 'disabled',
        summary: {
          name: '已停用助手',
          has_http_backend: false,
          instance_count: 1,
          target_agent_count: 2,
          abnormal_agent_count: 0
        }
      }),
      summaryItem('disabling-http', {
        current_lifecycle: 'applying',
        desired_lifecycle: 'disabled',
        summary: {
          name: '停用中入口',
          has_http_backend: true,
          instance_count: 1,
          target_agent_count: 1,
          published_entry_count: 1,
          accessible_entry_count: 0,
          first_published_url: 'https://paused.example.com'
        }
      }),
      summaryItem('fresh-disabled', {
        current_lifecycle: 'disabled',
        desired_lifecycle: 'disabled',
        summary: {
          name: '新装未部署',
          instance_count: 0,
          target_agent_count: 0
        }
      }),
      summaryItem('degraded-disabled', {
        current_lifecycle: 'degraded',
        desired_lifecycle: 'disabled',
        summary: {
          name: '降级插件',
          instance_count: 1,
          target_agent_count: 1
        }
      })
    ])

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('[data-test="plugin-task-status-disabled"]')).toHaveLength(2)
    expect(wrapper.find('[data-test="plugin-task-status-available"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugin-task-status-undeployed"]').text()).toBe('尚未部署')
    expect(wrapper.get('[data-test="plugin-task-status-abnormal"]').text()).toBe('已降级')
    expect(wrapper.findAll('[data-test="plugin-task-status-disabled"]').map(item => item.text())).toEqual(['已停用', '已停用'])
    await openFilters(wrapper)
    expect(wrapper.get('[data-test="plugins-filter-count-disabled"]').text()).toBe('2')
    expect(wrapper.get('[data-test="plugins-filter-count-available"]').text()).toBe('0')

    await wrapper.get('[data-test="plugins-filter-disabled"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(2)
    expect(wrapper.text()).toContain('已停用助手')
    expect(wrapper.text()).toContain('停用中入口')
    expect(wrapper.text()).not.toContain('新装未部署')
    expect(wrapper.text()).not.toContain('降级插件')
  })

  it('falls back gracefully for invalid URL status and classifies legacy detail disabled plugins', async () => {
    routeState.query = { status: 'invalid-status' }
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'legacy-paused' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('legacy-paused', 'group-a', {
      plugin: { current_lifecycle: 'disabled', desired_lifecycle: 'disabled' }
    }))

    const wrapper = mountPage()
    await flushPromises()

    expect(mocks.fetchPluginDetail).toHaveBeenCalledWith('legacy-paused')
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    await openFilters(wrapper)
    expect(wrapper.get('[data-test="plugins-filter-all"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-test="plugin-task-status-disabled"]').text()).toBe('已停用')
    expect(wrapper.find('[data-test="plugin-task-status-available"]').exists()).toBe(false)
  })

  it('syncs search query and status filter with URL query parameters and updates live counts', async () => {
    vi.useFakeTimers()
    try {
      routeState.query = { status: 'disabled', q: 'helper' }
      mocks.fetchPlugins.mockResolvedValue([
        summaryItem('alpha-helper', {
          current_lifecycle: 'disabled',
          desired_lifecycle: 'disabled',
          summary: { name: 'Alpha Helper', instance_count: 1, target_agent_count: 1 }
        }),
        summaryItem('beta-helper', {
          current_lifecycle: 'active',
          desired_lifecycle: 'enabled',
          summary: { name: 'Beta Helper', instance_count: 1, target_agent_count: 1 }
        }),
        summaryItem('gamma-waf', {
          current_lifecycle: 'disabled',
          desired_lifecycle: 'disabled',
          summary: { name: 'Gamma WAF', instance_count: 1, target_agent_count: 1 }
        })
      ])

      const wrapper = mountPage()
      await flushPromises()

      // Initial URL query restores both search text and disabled filter.
      expect(searchInput(wrapper).element.value).toBe('helper')
      expect(wrapper.get('[data-testid="filter-chip-status"]').text()).toContain('已停用')
      await openFilters(wrapper)
      expect(wrapper.get('[data-test="plugins-filter-disabled"]').attributes('aria-pressed')).toBe('true')
      expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(1)
      expect(wrapper.text()).toContain('Alpha Helper')
      // Live counts reflect the search-filtered set (2 matching "helper": 1 disabled, 1 available).
      expect(wrapper.get('[data-test="plugins-filter-count-all"]').text()).toBe('2')
      expect(wrapper.get('[data-test="plugins-filter-count-disabled"]').text()).toBe('1')
      expect(wrapper.get('[data-test="plugins-filter-count-available"]').text()).toBe('1')

      // Switching status syncs immediately to URL.
      await wrapper.get('[data-test="plugins-filter-available"]').trigger('click')
      expect(mocks.replace).toHaveBeenCalledWith({ query: { q: 'helper', status: 'available' } })
      expect(wrapper.text()).toContain('Beta Helper')
      expect(wrapper.text()).not.toContain('Alpha Helper')

      // Editing search syncs after debounce.
      await searchInput(wrapper).setValue('gamma')
      vi.advanceTimersByTime(350)
      expect(mocks.replace).toHaveBeenLastCalledWith({ query: { q: 'gamma', status: 'available' } })
      expect(wrapper.find('[data-test="plugins-filter-empty"]').exists()).toBe(true)

      // Clearing filters removes both baseline query parameters immediately.
      await wrapper.get('[data-test="plugins-clear-filters"]').trigger('click')
      expect(mocks.replace).toHaveBeenLastCalledWith({ query: {} })
      expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(3)
      await openFilters(wrapper)
      expect(wrapper.get('[data-test="plugins-filter-count-all"]').text()).toBe('3')
    } finally {
      vi.useRealTimers()
    }
  })

  it('refreshes the installed list manually without duplicate in-flight requests', async () => {
    let resolveSecond
    mocks.fetchPlugins
      .mockResolvedValueOnce([
        summaryItem('alpha', { summary: { name: 'Alpha v1', instance_count: 1, target_agent_count: 1 } })
      ])
      .mockImplementationOnce(() => new Promise((resolve) => {
        resolveSecond = resolve
      }))

    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('Alpha v1')

    const refreshBtn = wrapper.get('[data-test="plugins-refresh"]')
    await refreshBtn.trigger('click')
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(2)
    expect(refreshBtn.attributes('disabled')).toBeDefined()
    // Existing rows remain visible during silent refresh.
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(1)

    // Clicking again while refreshing does not dispatch a duplicate request.
    await refreshBtn.trigger('click')
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(2)

    resolveSecond([
      summaryItem('alpha', {
        active_version: '1.1.0',
        summary: { name: 'Alpha v2', instance_count: 1, target_agent_count: 2 }
      })
    ])
    await flushPromises()
    expect(wrapper.text()).toContain('Alpha v2')
    expect(refreshBtn.attributes('disabled')).toBeUndefined()
  })

  it('shows every actionable plugin in the attention count, including searchable published domains', async () => {
    routeState.query = { scope: 'attention' }
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('needs-deploy', { summary: { instance_count: 0 } }),
      summaryItem('needs-publish', { summary: { instance_count: 1, has_http_backend: true } }),
      summaryItem('degraded', { summary: { instance_count: 1, abnormal_agent_count: 1, first_published_url: 'https://unavailable.example.org' } }),
      summaryItem('ready', { summary: { instance_count: 1, has_http_backend: false } })
    ])
    const wrapper = mountPage()
    await flushPromises()
    const matches = () => wrapper.findAll('[data-test="plugin-row"]')
    expect(wrapper.get('.filter-toolbar__segments [data-value="attention"]').text()).toContain('3')
    expect(matches()).toHaveLength(3)
    expect(wrapper.find('[data-test="plugin-task-status-available"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugin-quick-action"]').attributes('href')).toBe('/plugins/needs-deploy')
    await searchInput(wrapper).setValue('unavailable.example')
    expect(matches()).toHaveLength(1)
    expect(matches()[0].text()).toContain('degraded')
  })

  it('keeps the installed list usable if a manual refresh fails and recovers on retry', async () => {
    mocks.fetchPlugins.mockResolvedValueOnce([summaryItem('original')])
      .mockRejectedValueOnce(new Error('Temporary error'))
      .mockResolvedValueOnce([summaryItem('replacement')])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get('[data-test="plugins-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Temporary error')
    expect(wrapper.get('[data-test="plugin-row"]').text()).toContain('original')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-row"]').text()).toContain('replacement')
  })

  it('filters updates from the status selector, keeps v-prefixed versions and links to deployment', async () => {
    mocks.actor = { permissions: ['*'] }
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('official.media', {
        active_version: '1.4.0',
        summary: {
          name: 'Emby 助手',
          has_http_backend: true,
          instance_count: 1,
          target_agent_count: 2,
          published_entry_count: 1,
          accessible_entry_count: 1,
          first_published_url: 'https://media.example.com',
          available_update: { version: '1.5.0', source_id: 'official', source_kind: 'official', digest: 'abc' }
        }
      }),
      summaryItem('official.waf', {
        active_version: '2.0.0',
        summary: {
          name: '网站防火墙',
          has_http_backend: false,
          instance_count: 0,
          target_agent_count: 0
        }
      })
    ])

    const wrapper = mountPage()
    await flushPromises()

    const overview = (key) => wrapper.get(`.filter-toolbar__segments [data-value="${key}"]`)
    expect(overview('all').text()).toContain('2')
    expect(overview('attention').text()).toContain('1')
    expect(overview('updates').text()).toContain('1')
    expect(wrapper.get('[data-test="plugin-available-update"]').text()).toBe('可升级至 v1.5.0')
    expect(wrapper.get('[data-test="plugin-quick-action"]').text()).toBe('去部署')

    expect(wrapper.get('[data-test="plugin-quick-action"]').attributes('href')).toBe('/plugins/official.waf?action=deploy')
    await overview('updates').trigger('click')
    expect(routeState.query.scope).toBe('updates')
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('Emby 助手')
    expect(wrapper.text()).not.toContain('网站防火墙')
    await overview('all').trigger('click')
    expect(routeState.query.scope).toBeUndefined()
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(2)
  })

  it('leaves out the attention and update categories while no plugin needs them', async () => {
    mocks.fetchPlugins.mockResolvedValue([summaryItem('ready')])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findAll('[data-test="plugin-row"]')).toHaveLength(1)
    expect(wrapper.find('.filter-toolbar__segments').exists()).toBe(false)
  })

  it('draws category icons without status colours in list and card views', async () => {
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('official.media', {
        summary: { name: 'Emby Helper', has_http_backend: true, instance_count: 1, target_agent_count: 1, published_entry_count: 1, accessible_entry_count: 1 }
      }),
      summaryItem('official.waf', {
        summary: { name: 'WAF Firewall', has_http_backend: false, instance_count: 1, target_agent_count: 1 }
      }),
      summaryItem('official.dns', {
        summary: { name: 'Cloudflare DNS', has_http_backend: false, instance_count: 1, target_agent_count: 1 }
      })
    ])

    const wrapper = mountPage()
    await flushPromises()

    const listIcons = wrapper.findAll('.catalog-icon')
    expect(listIcons.map((icon) => icon.classes().find((name) => name.startsWith('i-ph-')))).toEqual(['i-ph-globe-simple', 'i-ph-shield-check', 'i-ph-broadcast'])
    expect(listIcons.every((icon) => icon.attributes('data-tone') === undefined)).toBe(true)

    await chooseListMore(wrapper, 'view-card')
    const cardIcons = wrapper.findAll('.catalog-icon')
    expect(cardIcons.map((icon) => icon.classes().find((name) => name.startsWith('i-ph-')))).toEqual(['i-ph-globe-simple', 'i-ph-shield-check', 'i-ph-broadcast'])
    expect(cardIcons.every((icon) => icon.attributes('data-tone') === undefined)).toBe(true)
  })

  it('removes glowing colored icon trays and gradient primary button overrides and leaks zero Chinese in en-US', async () => {
    const catalogCss = readFileSync(resolve(process.cwd(), 'src/components/plugins/plugin-catalog.css'), 'utf8')
    expect(catalogCss).not.toContain(':has(.catalog-icon')
    expect(catalogCss).not.toContain('--color-info-glow')
    expect(catalogCss).not.toContain('--color-success-glow')
    expect(catalogCss).not.toContain('--color-warning-glow')

    const marketplaceSource = readFileSync(resolve(process.cwd(), 'src/pages/plugins/PluginMarketplacePage.vue'), 'utf8')
    expect(marketplaceSource).not.toContain('--gradient-btn-primary')

    setLocale('en-US', { persist: false })
    mocks.fetchPlugins.mockResolvedValue([
      summaryItem('official.media', {
        summary: {
          name: 'Emby Helper',
          description: 'Media publishing helper',
          has_http_backend: true,
          instance_count: 1,
          target_agent_count: 1,
          published_entry_count: 1,
          accessible_entry_count: 1,
          first_published_url: 'https://media.example.com'
        }
      })
    ])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-version"]').text()).toBe('v1.0.0')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
