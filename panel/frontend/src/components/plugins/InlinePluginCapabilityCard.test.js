import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { routerKey } from 'vue-router'
import InlinePluginCapabilityCard from './InlinePluginCapabilityCard.vue'
import { selectOption } from '../../test/selectHelpers'

const mocks = vi.hoisted(() => ({
  fetchPluginCapabilitiesStatus: vi.fn(),
  fetchPluginPackageDetail: vi.fn(),
  installPlugin: vi.fn(),
  enablePlugin: vi.fn(),
  routerPush: vi.fn()
}))

vi.mock('../../api/plugins', () => ({
  fetchPluginCapabilitiesStatus: mocks.fetchPluginCapabilitiesStatus,
  fetchPluginPackageDetail: mocks.fetchPluginPackageDetail,
  installPlugin: mocks.installPlugin,
  enablePlugin: mocks.enablePlugin
}))

const wrappers = []

function mountCard(props = {}, extraGlobal = {}) {
  const wrapper = mount(InlinePluginCapabilityCard, {
    attachTo: document.body,
    props: {
      pluginIds: ['waf', 'ip-policy', 'rate-limit'],
      agentId: 'edge-a',
      extensionPoint: 'http.request',
      bindable: true,
      ...props
    },
    global: {
      provide: {
        [routerKey]: {
          push: mocks.routerPush,
          resolve: (to) => ({ href: to })
        }
      },
      ...extraGlobal
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (wrappers.length) wrappers.pop().unmount()
  document.body.innerHTML = ''
})

describe('InlinePluginCapabilityCard', () => {
  beforeEach(() => {
    mocks.fetchPluginCapabilitiesStatus.mockReset()
    mocks.fetchPluginPackageDetail.mockReset()
    mocks.installPlugin.mockReset()
    mocks.enablePlugin.mockReset()
    mocks.routerPush.mockReset().mockResolvedValue(undefined)
  })

  it('renders enabled, installed_disabled, not_installed, and marketplace_unavailable states cleanly without native selects', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'waf',
          display_name: 'Web 防火墙',
          state: 'enabled',
          installed: true,
          enabled: true,
          active_version: '0.1.6',
          ui_route_id: 'waf',
          ui_href: '/panel-api/plugins/waf/',
          detail_route: '/plugins/waf',
          marketplace_route: '/plugins/marketplace/waf',
          policies: [{ policy_id: 'waf-default', label: 'waf-default', kind: 'waf' }]
        },
        {
          plugin_id: 'ip-policy',
          display_name: 'IP 策略',
          state: 'installed_disabled',
          installed: true,
          enabled: false,
          active_version: '0.2.5',
          detail_route: '/plugins/ip-policy',
          marketplace_route: '/plugins/marketplace/ip-policy'
        },
        {
          plugin_id: 'rate-limit',
          display_name: '速率限制',
          state: 'not_installed',
          installed: false,
          enabled: false,
          marketplace_available: true,
          marketplace_installable: true,
          install_candidate: {
            source_id: 'official',
            source_kind: 'official',
            plugin_id: 'rate-limit',
            version: '0.1.1',
            digest: 'a'.repeat(64)
          },
          detail_route: '/plugins/rate-limit',
          marketplace_route: '/plugins/marketplace/rate-limit'
        }
      ]
    })

    const wrapper = mountCard()
    await flushPromises()

    expect(mocks.fetchPluginCapabilitiesStatus).toHaveBeenCalledWith({
      ids: ['waf', 'ip-policy', 'rate-limit'],
      agentId: 'edge-a',
      extensionPoint: 'http.request'
    })
    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(wrapper.get('[data-test="plugin-capability-state-waf"]').text()).toContain('已启用')
    expect(wrapper.get('[data-test="plugin-capability-open-ui-waf"]').attributes('href')).toBe('/panel-api/plugins/waf/')
    expect(wrapper.get('[data-test="plugin-capability-state-ip-policy"]').text()).toContain('已安装未启用')
    expect(wrapper.get('[data-test="plugin-capability-enable-ip-policy"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="plugin-capability-state-rate-limit"]').text()).toContain('未安装')
    expect(wrapper.get('[data-test="plugin-capability-install-rate-limit"]').exists()).toBe(true)
  })

  it('supports one-click install and enable for official marketplace plugins', async () => {
    mocks.fetchPluginCapabilitiesStatus
      .mockResolvedValueOnce({
        marketplace_available: true,
        capabilities: [
          {
            plugin_id: 'rate-limit',
            display_name: '速率限制',
            state: 'not_installed',
            installed: false,
            enabled: false,
            marketplace_available: true,
            marketplace_installable: true,
            install_candidate: {
              source_id: 'official',
              source_kind: 'official',
              plugin_id: 'rate-limit',
              version: '0.1.1',
              digest: 'b'.repeat(64)
            },
            detail_route: '/plugins/rate-limit',
            marketplace_route: '/plugins/marketplace/rate-limit'
          }
        ]
      })
      .mockResolvedValueOnce({
        marketplace_available: true,
        capabilities: [
          {
            plugin_id: 'rate-limit',
            display_name: '速率限制',
            state: 'enabled',
            installed: true,
            enabled: true,
            active_version: '0.1.1',
            detail_route: '/plugins/rate-limit',
            marketplace_route: '/plugins/marketplace/rate-limit'
          }
        ]
      })
    mocks.fetchPluginPackageDetail.mockResolvedValue({
      manifest: {
        permissions: [{ name: 'policy.read' }, { name: 'event.emit' }, { name: 'policy.read' }]
      }
    })
    mocks.installPlugin.mockResolvedValue({ plugin_id: 'rate-limit' })
    mocks.enablePlugin.mockResolvedValue({ plugin_id: 'rate-limit', current_lifecycle: 'active' })

    const wrapper = mountCard({ pluginIds: ['rate-limit'] })
    await flushPromises()

    await wrapper.get('[data-test="plugin-capability-install-rate-limit"]').trigger('click')
    await flushPromises()

    expect(mocks.fetchPluginPackageDetail).toHaveBeenCalledWith({
      source_id: 'official',
      plugin_id: 'rate-limit',
      version: '0.1.1',
      digest: 'b'.repeat(64)
    })
    expect(mocks.installPlugin).toHaveBeenCalledWith({
      source_id: 'official',
      plugin_id: 'rate-limit',
      version: '0.1.1',
      digest: 'b'.repeat(64),
      confirmed_permissions: ['event.emit', 'policy.read'],
      risk_accepted: false
    })
    expect(mocks.enablePlugin).toHaveBeenCalledWith('rate-limit')
    expect(wrapper.get('[data-test="plugin-capability-state-rate-limit"]').text()).toContain('已启用')
  })

  it('supports one-click enable for installed_disabled plugins', async () => {
    mocks.fetchPluginCapabilitiesStatus
      .mockResolvedValueOnce({
        marketplace_available: true,
        capabilities: [
          {
            plugin_id: 'ip-policy',
            display_name: 'IP 策略',
            state: 'installed_disabled',
            installed: true,
            enabled: false,
            detail_route: '/plugins/ip-policy',
            marketplace_route: '/plugins/marketplace/ip-policy'
          }
        ]
      })
      .mockResolvedValueOnce({
        marketplace_available: true,
        capabilities: [
          {
            plugin_id: 'ip-policy',
            display_name: 'IP 策略',
            state: 'enabled',
            installed: true,
            enabled: true,
            ui_href: '/panel-api/plugins/ip-policy/',
            detail_route: '/plugins/ip-policy',
            marketplace_route: '/plugins/marketplace/ip-policy'
          }
        ]
      })
    mocks.enablePlugin.mockResolvedValue({ plugin_id: 'ip-policy' })

    const wrapper = mountCard({ pluginIds: ['ip-policy'] })
    await flushPromises()

    await wrapper.get('[data-test="plugin-capability-enable-ip-policy"]').trigger('click')
    await flushPromises()

    expect(mocks.enablePlugin).toHaveBeenCalledWith('ip-policy')
    expect(wrapper.get('[data-test="plugin-capability-state-ip-policy"]').text()).toContain('已启用')
  })

  it('emits policy_ref binding via quick bind button and BaseSelect picker', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'waf',
          display_name: 'Web 防火墙',
          state: 'enabled',
          installed: true,
          enabled: true,
          ui_href: '/panel-api/plugins/waf/',
          detail_route: '/plugins/waf',
          marketplace_route: '/plugins/marketplace/waf',
          policies: [
            { policy_id: 'waf-default', label: 'waf-default' },
            { policy_id: 'waf-strict', label: 'waf-strict' }
          ]
        }
      ]
    })

    const wrapper = mountCard({ pluginIds: ['waf'], bindable: true, modelValue: null })
    await flushPromises()

    await wrapper.get('[data-test="plugin-capability-bind-waf"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([{ id: 'waf-default' }])

    await selectOption(wrapper, '[data-name="inline-policy-ref"]', 'waf-strict')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([{ id: 'waf-strict' }])

    await wrapper.setProps({ modelValue: { id: 'waf-strict' } })
    await wrapper.get('[data-test="inline-policy-binding-clear"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([null])
  })

  it('renders Multi-DNS branding, providers, and non-blocking guidance when marketplace is unavailable or API fails', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValueOnce({
      marketplace_available: false,
      capabilities: [
        {
          plugin_id: 'cloudflare-dns',
          display_name: '多 DNS 凭证中心',
          state: 'marketplace_unavailable',
          installed: false,
          enabled: false,
          marketplace_available: false,
          marketplace_installable: false,
          marketplace_error: 'offline',
          fallback_configured: true,
          detail_route: '/plugins/cloudflare-dns',
          marketplace_route: '/plugins/marketplace/cloudflare-dns'
        }
      ]
    })

    const wrapper = mountCard({ pluginIds: ['cloudflare-dns'], bindable: false, extensionPoint: '' })
    await flushPromises()

    expect(wrapper.get('[data-test="plugin-capability-name-cloudflare-dns"]').text()).toBe('多 DNS 凭证中心')
    expect(wrapper.get('[data-test="plugin-capability-state-cloudflare-dns"]').text()).toContain('市场暂不可用')
    expect(wrapper.text()).toContain('不影响保存当前配置')
    expect(wrapper.get('[data-test="plugin-capability-fallback-note"]').exists()).toBe(true)

    // API failure degrades gracefully without throwing
    mocks.fetchPluginCapabilitiesStatus.mockRejectedValueOnce(new Error('network down'))
    await wrapper.get('[data-test="plugin-capability-refresh"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-test="plugin-capability-load-error"]').text()).toContain('不影响保存当前配置')
  })

  it('refuses one-click install for non-official custom source candidates', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: false,
      capabilities: [
        {
          plugin_id: 'waf',
          display_name: 'Web 防火墙',
          state: 'not_installed',
          installed: false,
          enabled: false,
          marketplace_available: false,
          marketplace_installable: true,
          install_candidate: {
            source_id: 'untrusted-custom',
            source_kind: 'custom',
            plugin_id: 'waf',
            version: '9.9.9',
            digest: 'c'.repeat(64)
          },
          detail_route: '/plugins/waf',
          marketplace_route: '/plugins/marketplace/waf'
        }
      ]
    })

    const wrapper = mountCard({ pluginIds: ['waf'] })
    await flushPromises()

    expect(wrapper.find('[data-test="plugin-capability-install-waf"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugin-capability-unavailable-link-waf"]').exists()).toBe(true)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
  })

  it('renders explicit degraded and applying states with diagnostic messages and plugin-detail recovery links', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'waf',
          display_name: 'Web 防火墙',
          state: 'degraded',
          installed: true,
          enabled: false,
          status_message: 'plugin lifecycle is degraded',
          detail_route: '/plugins/waf',
          marketplace_route: '/plugins/marketplace/waf'
        },
        {
          plugin_id: 'ip-policy',
          display_name: 'IP 策略',
          state: 'applying',
          installed: true,
          enabled: false,
          status_message: 'plugin lifecycle is applying',
          detail_route: '/plugins/ip-policy',
          marketplace_route: '/plugins/marketplace/ip-policy'
        }
      ]
    })

    const wrapper = mountCard({ pluginIds: ['waf', 'ip-policy'] })
    await flushPromises()

    expect(wrapper.get('[data-test="plugin-capability-state-waf"]').text()).toContain('运行异常')
    expect(wrapper.get('[data-test="plugin-capability-state-waf"]').classes()).toContain('base-badge--danger')
    expect(wrapper.get('[data-test="plugin-capability-diagnostic-waf"]').text()).toContain('plugin lifecycle is degraded')
    expect(wrapper.get('[data-test="plugin-capability-recover-waf"]').attributes('href')).toBe('/plugins/waf')
    expect(wrapper.find('[data-test="plugin-capability-open-ui-waf"]').exists()).toBe(false)

    expect(wrapper.get('[data-test="plugin-capability-state-ip-policy"]').text()).toContain('变更应用中')
    expect(wrapper.get('[data-test="plugin-capability-state-ip-policy"]').classes()).toContain('base-badge--warning')
    expect(wrapper.get('[data-test="plugin-capability-diagnostic-ip-policy"]').text()).toContain('plugin lifecycle is applying')
    expect(wrapper.get('[data-test="plugin-capability-progress-ip-policy"]').attributes('href')).toBe('/plugins/ip-policy')
  })
})
