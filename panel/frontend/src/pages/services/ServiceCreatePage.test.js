import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import ServiceCreatePage from './ServiceCreatePage.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const mockAgents = ref([
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Legacy Edge', status: 'online', config_blocked: 'needs_upgrade' }
])

const mockPreviewMutateAsync = vi.fn()
const mockCreateMutateAsync = vi.fn()
const mockLiveService = ref(null)

vi.mock('../../hooks/useAgents', () => ({
  useAgents: () => ({ data: mockAgents })
}))

vi.mock('../../hooks/useRelayListeners', () => ({
  useAllRelayListeners: () => ({
    data: ref([
      { id: 1, name: 'hk-relay', agent_id: 'edge-1', listen_port: 40001, public_host: 'hk.example.com', enabled: true }
    ])
  })
}))

vi.mock('../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: ref([
      { id: 7, name: 'Corp Socks', type: 'socks', enabled: true }
    ])
  })
}))

vi.mock('../../hooks/useServices', () => ({
  useServicePreview: () => ({ mutateAsync: mockPreviewMutateAsync }),
  useCreateService: () => ({ mutateAsync: mockCreateMutateAsync }),
  useService: () => ({ data: mockLiveService })
}))

async function mountPage(path = '/services/new') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/services', name: 'services', component: { template: '<div />' } },
      { path: '/services/new', name: 'service-create', component: ServiceCreatePage },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(ServiceCreatePage, {
    global: {
      plugins: [router]
    }
  })
  await flushPromises()
  return { wrapper, router }
}

describe('ServiceCreatePage wizard', () => {
  beforeEach(() => {
    mockPreviewMutateAsync.mockReset()
    mockCreateMutateAsync.mockReset()
    mockLiveService.value = null
  })

  it('completes web wizard (local + 127.0.0.1:8096 + https domain), shows preview plan, and calls create', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        path: {
          requested: 'auto',
          mode: 'direct',
          determined: true,
          summary: 'local → backend',
          entry_agent_id: 'local',
          service_agent_id: 'local',
          dial_agent_id: 'local'
        },
        listener: null,
        certificate: {
          action: 'issue',
          domain: 'media.example.com',
          issuer_mode: 'local_http01',
          state: 'pending'
        },
        warnings: []
      }
    })
    mockCreateMutateAsync.mockResolvedValue({
      service: {
        id: 42,
        kind: 'web',
        name: 'media.example.com',
        status: 'pending',
        entry: { frontend_url: 'https://media.example.com' },
        nodes: [{ agent_id: 'local', name: 'Local Node', roles: ['entry'], state: 'pending' }]
      },
      service_operation: { id: 'op-42', kind: 'service', agents: [{ agent_id: 'local', desired_revision: 5 }] }
    })

    const { wrapper } = await mountPage()

    // Step 1: pick Emby template (web)
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')

    // Step 2: backend & nodes (local defaulted, 127.0.0.1:8096 prefilled by Emby template)
    expect(wrapper.find('[data-testid="wizard-step-backend"]').exists()).toBe(true)
    const backendInput = wrapper.get('[data-testid="web-backend-url-0"] input')
    expect(backendInput.element.value).toBe('http://127.0.0.1:8096')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')

    // Step 3: entry domain
    expect(wrapper.find('[data-testid="wizard-step-entry"]').exists()).toBe(true)
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')

    // Step 4: path & HTTPS
    expect(wrapper.find('[data-testid="wizard-step-path-https"]').exists()).toBe(true)
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await flushPromises()

    // Step 5: confirm step displays preview plan
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="wizard-step-confirm"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).toContain('local → backend')
    expect(wrapper.get('[data-testid="confirm-certificate-card"]').text()).toContain('media.example.com')
    expect(wrapper.get('[data-testid="confirm-certificate-card"]').text()).toContain('local_http01')

    // Submit -> Step 6 progress
    await wrapper.get('[data-testid="wizard-submit-btn"]').trigger('click')
    await flushPromises()

    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    const sentInput = mockCreateMutateAsync.mock.calls[0][0].input
    expect(sentInput.kind).toBe('web')
    expect(sentInput.entry_agent_id).toBe('local')
    expect(sentInput.entry.frontend_url).toBe('https://media.example.com')
    expect(sentInput.entry.redirect_http_to_https).toBe(true)
    expect(sentInput.backends).toEqual([{ url: 'http://127.0.0.1:8096' }])
    expect(wrapper.find('[data-testid="wizard-step-progress"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('#42')
  })

  it('displays relay listener plan from preview when entry and service nodes differ', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        path: {
          requested: 'auto',
          mode: 'relay',
          determined: true,
          summary: 'edge-1 → relay(local) → backend',
          entry_agent_id: 'edge-1',
          service_agent_id: 'local',
          dial_agent_id: 'local'
        },
        listener: {
          action: 'create',
          agent_id: 'local',
          listen_port: 40009,
          public_host: 'local.nodes.example.com',
          shared: false
        },
        certificate: null,
        warnings: []
      }
    })

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.50:8080')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('nas.example.com')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).toContain('edge-1 → relay(local) → backend')
    expect(wrapper.get('[data-testid="confirm-listener-card"]').text()).toContain('local.nodes.example.com:40009')
  })

  it('completes port wizard for TCP single port, port range, tls_sni, and proxy entry', async () => {
    const scenarios = [
      {
        name: 'single TCP port',
        template: 'portGameTcp',
        setupEntry: async () => {},
        assertInput: (input) => {
          expect(input.kind).toBe('port')
          expect(input.entry.protocol).toBe('tcp')
          expect(input.entry.listen_mode).toBe('tcp')
          expect(input.entry.listen_port).toBe(25565)
          expect(input.backends).toEqual([{ host: '127.0.0.1', port: 25565 }])
        }
      },
      {
        name: 'port range',
        template: 'portRange',
        setupEntry: async (wrapper) => {
          await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('31000')
          await wrapper.get('[data-testid="port-listen-port-end-input"] input').setValue('31050')
        },
        assertInput: (input) => {
          expect(input.entry.listen_port).toBe(31000)
          expect(input.entry.listen_port_end).toBe(31050)
          expect(input.entry.backend_port_mode).toBe('offset')
        }
      },
      {
        name: 'tls_sni',
        template: 'portTlsSni',
        setupEntry: async (wrapper) => {
          await wrapper.get('[data-testid="sni-hosts-textarea"]').setValue('stream.example.com\n*.media.example.com')
          await wrapper.get('[data-testid="sni-default-switch"] button').trigger('click')
        },
        assertInput: (input) => {
          expect(input.entry.listen_mode).toBe('tls_sni')
          expect(input.entry.listen_port).toBe(443)
          expect(input.entry.sni_hosts).toEqual(['stream.example.com', '*.media.example.com'])
          expect(input.entry.sni_default).toBe(true)
        }
      },
      {
        name: 'proxy entry with auth',
        template: 'portProxy',
        setupEntry: async (wrapper) => {
          await wrapper.get('[data-testid="proxy-auth-username"] input').setValue('ops-proxy')
          await wrapper.get('[data-testid="proxy-auth-password"] input').setValue('s3cr3t!')
        },
        assertInput: (input) => {
          expect(input.entry.listen_mode).toBe('proxy')
          expect(input.entry.listen_port).toBe(1080)
          expect(input.backends).toEqual([])
          expect(input.entry.proxy_entry_auth).toEqual({
            enabled: true,
            username: 'ops-proxy',
            password: 's3cr3t!'
          })
        }
      }
    ]

    for (const scenario of scenarios) {
      mockPreviewMutateAsync.mockReset()
      mockCreateMutateAsync.mockReset()
      mockPreviewMutateAsync.mockResolvedValue({
        valid: true,
        errors: [],
        plan: {
          path: { requested: 'auto', mode: 'direct', determined: true, summary: 'local → backend', entry_agent_id: 'local', service_agent_id: 'local', dial_agent_id: 'local' },
          warnings: []
        }
      })
      mockCreateMutateAsync.mockResolvedValue({
        service: { id: 99, kind: 'port', status: 'pending', entry: { protocol: 'tcp', listen_port: 1080 }, nodes: [] }
      })

      const { wrapper } = await mountPage()
      await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
      await wrapper.get(`[data-testid="wizard-template-${scenario.template}"]`).trigger('click')
      await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click') // -> backend
      await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click') // -> entry
      await scenario.setupEntry(wrapper)
      await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click') // -> pathHttps
      await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click') // -> confirm
      await flushPromises()
      await wrapper.get('[data-testid="wizard-submit-btn"]').trigger('click')
      await flushPromises()

      expect(mockCreateMutateAsync, scenario.name).toHaveBeenCalledTimes(1)
      scenario.assertInput(mockCreateMutateAsync.mock.calls[0][0].input)
      wrapper.unmount()
    }
  })

  it('shows inline field errors and preserves other inputs on validation or server conflict', async () => {
    const conflictError = new Error('media.example.com is already published on local')
    conflictError.fieldErrors = { 'entry.frontend_url': 'media.example.com is already published on local' }
    conflictError.fields = [{ field: 'entry.frontend_url', message: 'media.example.com is already published on local' }]

    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        path: { requested: 'auto', mode: 'direct', determined: true, summary: 'local → backend', entry_agent_id: 'local', service_agent_id: 'local', dial_agent_id: 'local' },
        warnings: []
      }
    })
    mockCreateMutateAsync.mockRejectedValueOnce(conflictError)

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')

    // Try advancing without backend URL -> inline error shown, stays on backend step
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="wizard-step-backend"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('http://')

    // Fill backend and proceed to entry
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')

    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My Emby')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click') // pathHttps
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click') // confirm
    await flushPromises()

    // Submit -> server returns 409 field conflict -> jumps back to entry step, shows inline error, keeps name & backend!
    await wrapper.get('[data-testid="wizard-submit-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="wizard-step-entry"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('media.example.com is already published on local')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')
  })

  it('does not call createService when exiting before submission', async () => {
    const { wrapper, router } = await mountPage()
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="wizard-cancel-btn"]').trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('services')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })
})

describe('ServiceCreatePage en-US zero-leak', () => {
  useEnglishLocale()

  it('renders every wizard step and expanded advanced editor without leaked Chinese', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        path: { requested: 'auto', mode: 'direct', determined: true, summary: 'local -> backend', entry_agent_id: 'local', service_agent_id: 'local', dial_agent_id: 'local' },
        certificate: { action: 'issue', domain: 'media.example.com', issuer_mode: 'local_http01', state: 'pending' },
        warnings: []
      }
    })

    const { wrapper } = await mountPage()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="wizard-toggle-advanced"]').trigger('click')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-next-btn"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
