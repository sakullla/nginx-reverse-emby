import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CertificateForm from './CertificateForm.vue'

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  fetchPluginCapabilitiesStatus: vi.fn(),
  fetchPluginPackageDetail: vi.fn(),
  installPlugin: vi.fn(),
  enablePlugin: vi.fn()
}))

vi.mock('../api/plugins', () => ({
  fetchPluginCapabilitiesStatus: mocks.fetchPluginCapabilitiesStatus,
  fetchPluginPackageDetail: mocks.fetchPluginPackageDetail,
  installPlugin: mocks.installPlugin,
  enablePlugin: mocks.enablePlugin
}))

vi.mock('../hooks/useCertificates', () => ({
  useCreateCertificate: () => ({
    isPending: { value: false },
    mutateAsync: mocks.createMutateAsync
  }),
  useUpdateCertificate: () => ({
    isPending: { value: false },
    mutateAsync: mocks.updateMutateAsync
  })
}))

const wrappers = []

function mountForm(props = {}) {
  const wrapper = mount(CertificateForm, {
    attachTo: document.body,
    props: {
      agentId: 'local',
      ...props
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (wrappers.length) wrappers.pop().unmount()
  document.body.innerHTML = ''
})

describe('CertificateForm', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset().mockResolvedValue({})
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockReset().mockResolvedValue({
      marketplace_available: true,
      capabilities: [
        {
          plugin_id: 'cloudflare-dns',
          display_name: '多 DNS 凭证中心',
          state: 'enabled',
          installed: true,
          enabled: true,
          ui_href: '/panel-api/plugins/cloudflare-dns/',
          detail_route: '/plugins/cloudflare-dns',
          marketplace_route: '/plugins/marketplace/cloudflare-dns',
          providers: ['cloudflare', 'aliyun', 'route53', 'digitalocean', 'hetzner', 'porkbun', 'webhook']
        }
      ]
    })
  })

  async function chooseFile(wrapper, key, text) {
    const picker = wrapper.get('[data-testid="cert-' + key + '-file"]')
    Object.defineProperty(picker.element, 'files', { configurable: true, value: [{ size: 80, text }] })
    await picker.trigger('change')
    await flushPromises()
  }

  it('guards against a rejected PEM file replacing or silently submitting the previous material', async () => {
    const wrapper = mountForm({ initialData: {
      id: 4, domain: 'test.example.com', certificate_type: 'uploaded', private_key_pem: 'never-rehydrate'
    } })
    expect(wrapper.get('#cert-key').element.value).toBe('')
    await chooseFile(wrapper, 'pem', async () => '-----BEGIN PRIVATE KEY-----\nmock\n-----END PRIVATE KEY-----')
    expect(wrapper.get('#cert-pem').element.value).toBe('')
    expect(wrapper.get('#cert-pem').attributes('aria-invalid')).toBe('true')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="cert-ignore-file"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const [payload] = mocks.updateMutateAsync.mock.calls[0]
    expect(payload).not.toHaveProperty('private_key_pem')
    expect(payload).not.toHaveProperty('certificate_pem')
  })
})
