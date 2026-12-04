import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginsPage from './PluginsPage.vue'

const mocks = vi.hoisted(() => ({
  fetchPlugins: vi.fn(),
  fetchPluginDetail: vi.fn(),
  fetchPluginUIRoutes: vi.fn(),
  refreshActor: vi.fn(),
  push: vi.fn(),
  actor: { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
}))
vi.mock('vue-router', async (original) => {
  const actual = await original()
  return { ...actual, useRouter: () => ({ push: mocks.push }) }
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

function mountPage() {
  const wrapper = mount(PluginsPage, {
    global: {
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        AgentSearchSelect: { props: ['modelValue', 'agents'], template: '<div />' }
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (mountedWrappers.length) {
    mountedWrappers.pop().unmount()
  }
  document.body.innerHTML = ''
})

beforeEach(() => {
  localStorage.removeItem('view:installed-plugins')
  mocks.actor = { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
  mocks.fetchPlugins.mockReset().mockResolvedValue([{ plugin_id: 'visible' }, { plugin_id: 'foreign' }])
  mocks.fetchPluginDetail.mockReset().mockImplementation(async (id) => id === 'visible' ? detail(id, 'group-a') : detail(id, 'group-b'))
  mocks.refreshActor.mockReset()
  mocks.fetchPluginUIRoutes.mockReset().mockRejectedValue(new Error('ui routes unavailable'))
  mocks.push.mockReset()
})

describe('PluginsPage', () => {
  it('keeps installed plugins without visible instances and hides foreign instance facts', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('visible')
    expect(wrapper.text()).toContain('foreign')
    expect(wrapper.text()).toContain('已可用')
    expect(wrapper.text()).toContain('尚未部署')
    expect(wrapper.text()).toContain('官方来源')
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
    expect(wrapper.find('a[data-test="plugin-card-title-link"]').attributes('href')).toBe('/plugins/fresh')
    expect(wrapper.findAll('a a, a button')).toHaveLength(0)
    await wrapper.get('[data-test="plugin-card"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/fresh')
  })

  it('renders the shared page header title and subtitle', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.page-title').text()).toBe('已安装插件')
    expect(wrapper.find('.page-subtitle').text()).toContain('尚未部署')
    expect(wrapper.find('.page-subtitle').text()).toMatch(/部署|发布/)
    expect(wrapper.find('.page-header__right a').attributes('href')).toBe('/plugins/marketplace')
    expect(wrapper.find('.plugins-toolbar__trailing .view-toggle').exists()).toBe(true)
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
    expect(wrapper.text()).toContain('下一步：重试读取已安装列表')
    expect(wrapper.find('[role="alert"] a').attributes('href')).toBe('/plugins/marketplace')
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
    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(2)
    expect(wrapper.text()).toContain('1 个插件的详情读取失败')
    expect(wrapper.text()).toContain('打开详情重试')
  })

  it('shows an empty state that points to the marketplace', async () => {
    mocks.fetchPlugins.mockResolvedValue([])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('还没有已安装的插件')
    expect(wrapper.text()).toContain('下一步：到插件市场安装一个插件')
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
      'ready.example.com',
      'broken.example.com'
    ])
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
  })

  it('does not treat a deployed non-HTTP plugin as waiting to publish', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'helper' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('helper', 'group-a', { published_entries: [] }))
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

  it('filters plugins by search query', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'alpha' }, { plugin_id: 'beta' }])
    mocks.fetchPluginDetail.mockImplementation(async (id) => id === 'alpha' ? detail(id, 'group-a') : detail(id, 'group-a'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('beta')

    await wrapper.find('input[aria-label="搜索插件名称"]').setValue('alpha')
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

    const chips = wrapper.findAll('.plugins-chip')
    await chips.find((chip) => chip.text() === '已可用').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).not.toContain('beta')
  })

  it('exposes task-status chips on the installed plugin list', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findAll('.plugins-chip').map((chip) => chip.text())).toEqual(['全部', '尚未部署', '待发布', '已可用', '异常'])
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
    await wrapper.get('button[title="列表视图"]').trigger('click')
    const row = wrapper.get('[data-test="installed-plugins-table"] tbody tr')
    expect(row.attributes('tabindex')).toBe('0')
    await row.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/plugins/ready')
    mocks.push.mockClear()
    await row.trigger('keydown', { key: ' ' })
    expect(mocks.push).toHaveBeenCalledWith('/plugins/ready')
  })

  it('keeps inline table actions keyboard-activatable without row navigation', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'managed' }])
    mocks.fetchPluginDetail.mockResolvedValue(detail('managed', 'group-a', { instances: [], agent_statuses: [], published_entries: [] }))
    mocks.fetchPluginUIRoutes.mockResolvedValue([{ id: 'managed', href: '/ui/managed/' }])
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => {})
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get('button[title="列表视图"]').trigger('click')
    const manage = wrapper.get('[data-test="plugin-open-manage"]')

    // Enter on the inline button must keep its default activation and must not
    // bubble into the row handler that navigates to the plugin detail.
    const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    manage.element.dispatchEvent(enter)
    expect(enter.defaultPrevented).toBe(false)
    expect(mocks.push).not.toHaveBeenCalled()

    // The browser-level Enter activation (click) runs the manage action itself.
    await manage.trigger('click')
    expect(openSpy).toHaveBeenCalledWith('/ui/managed/', '_blank', 'noopener')
    expect(mocks.push).not.toHaveBeenCalled()

    // Row-level keyboard navigation still works when focus is on the row itself.
    openSpy.mockRestore()
    const row = wrapper.get('[data-test="installed-plugins-table"] tbody tr')
    await row.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/plugins/managed')
  })

  it('switches the installed catalog to a list table', async () => {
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
    expect(wrapper.find('.plugin-grid').exists()).toBe(true)
    await wrapper.get('button[title="列表视图"]').trigger('click')
    expect(wrapper.find('.plugin-grid').exists()).toBe(false)
    expect(wrapper.find('[data-test="installed-plugins-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="installed-plugins-table"]').text()).toContain('ready')
    expect(wrapper.find('[data-test="installed-plugins-table"]').text()).toContain('ready.example.com')
    expect(wrapper.get('[data-test="installed-plugins-table"] .plugin-catalog-table__name strong').text()).toBe('ready')
    expect(wrapper.find('[data-test="installed-plugins-table"]').text()).not.toContain('打开管理页')
    const entry = wrapper.get('[data-test="installed-plugins-table"] [data-test="plugin-open-entry"]')
    expect(entry.attributes('href')).toBe('https://ready.example.com')
    await wrapper.find('[data-test="installed-plugins-table"] tbody tr').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/ready')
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
    expect(wrapper.find('a[data-test="plugin-card-title-link"]').attributes('href')).toBe('/plugins/ready')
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

  it('offers a clear-filters action on empty filter match and paginates large plugin lists', async () => {
    const many = Array.from({ length: 24 }, (_, idx) => ({ plugin_id: `plugin-${String(idx + 1).padStart(2, '0')}` }))
    mocks.fetchPlugins.mockResolvedValue(many)
    mocks.fetchPluginDetail.mockImplementation(async (id) => detail(id, 'group-a'))
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(20)
    expect(wrapper.text()).toContain('第 1 / 2 页')

    await wrapper.findAll('.list-pagination__btn').find((btn) => btn.text() === '下一页').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(4)
    expect(wrapper.text()).toContain('第 2 / 2 页')

    await wrapper.find('input[aria-label="搜索插件名称"]').setValue('no-such-plugin')
    expect(wrapper.find('[data-test="plugins-filter-empty"]').exists()).toBe(true)
    await wrapper.get('[data-test="plugins-clear-filters"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-card"]')).toHaveLength(20)
    expect(wrapper.text()).toContain('第 1 / 2 页')
  })
})
