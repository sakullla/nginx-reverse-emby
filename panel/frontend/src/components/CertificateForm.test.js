import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CertificateForm from './CertificateForm.vue'
import { getSelectValue, selectOption } from '../test/selectHelpers'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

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

  it('replaces all native selects with BaseSelect and switches issuer mode when scope changes to IP', async () => {
    const wrapper = mountForm()
    await wrapper.get('[data-test="cert-form-advanced"] .workbench-section__trigger').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(getSelectValue(wrapper, '[data-name="scope"]')).toBe('domain')
    expect(getSelectValue(wrapper, '[data-name="issuer-mode"]')).toBe('master_cf_dns')

    await selectOption(wrapper, '[data-name="scope"]', 'ip')
    await flushPromises()

    expect(getSelectValue(wrapper, '[data-name="scope"]')).toBe('ip')
    expect(getSelectValue(wrapper, '[data-name="issuer-mode"]')).toBe('local_http01')
    expect(wrapper.get('[data-name="issuer-mode"]').attributes('disabled')).toBeDefined()
  })

  it('focuses the first invalid field on failed validation', async () => {
    const wrapper = mountForm()
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('#cert-domain-error').text()).toContain('请输入域名或 IP')
    expect(document.activeElement).toBe(wrapper.get('#cert-domain').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
  })

  it('surfaces API submit errors inline in the footer', async () => {
    mocks.createMutateAsync.mockRejectedValue({
      response: { data: { message: '域名证书已存在' } }
    })
    const wrapper = mountForm()
    await wrapper.get('#cert-domain').setValue('media.example.com')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.cert-form__submit-error').text()).toContain('域名证书已存在')
    expect(wrapper.emitted('success')).toBeUndefined()
  })

  it('shows a loading spinner and disables submit while saving', async () => {
    let resolveCreate
    mocks.createMutateAsync.mockImplementation(() => new Promise((resolve) => { resolveCreate = resolve }))
    const wrapper = mountForm()
    await wrapper.get('#cert-domain').setValue('media.example.com')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const submit = wrapper.get('.cert-form__submit')
    expect(submit.attributes('disabled')).toBeDefined()
    expect(submit.find('.spinner').exists()).toBe(true)

    resolveCreate({})
    await flushPromises()
    expect(wrapper.get('.cert-form__submit').find('.spinner').exists()).toBe(false)
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('syncs form fields and dirty state when initialData prop changes', async () => {
    const wrapper = mountForm({
      initialData: {
        id: 1,
        domain: 'first.example.com',
        scope: 'domain',
        issuer_mode: 'master_cf_dns',
        usage: 'https',
        certificate_type: 'acme',
        enabled: true
      }
    })
    await flushPromises()

    expect(wrapper.get('#cert-domain').element.value).toBe('first.example.com')
    expect(wrapper.vm.isDirty).toBe(false)

    await wrapper.get('#cert-domain').setValue('modified.example.com')
    expect(wrapper.vm.isDirty).toBe(true)
    expect(wrapper.emitted('dirty-change').at(-1)).toEqual([true])

    await wrapper.setProps({
      initialData: {
        id: 2,
        domain: 'second.example.com',
        scope: 'domain',
        issuer_mode: 'local_http01',
        usage: 'https',
        certificate_type: 'uploaded',
        enabled: true
      }
    })
    await flushPromises()

    expect(wrapper.get('#cert-domain').element.value).toBe('second.example.com')
    expect(getSelectValue(wrapper, '[data-name="certificate-type"]')).toBe('uploaded')
    expect(wrapper.vm.isDirty).toBe(false)
  })

  it('shows Multi-DNS credential center shortcut only for DNS-01 mode and never blocks saves when unavailable', async () => {
    const wrapper = mountForm()
    await flushPromises()

    expect(wrapper.find('[data-test="cert-dns-plugin-capabilities"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="plugin-capability-name-cloudflare-dns"]').text()).toBe('多 DNS 凭证中心')
    expect(wrapper.get('[data-test="plugin-capability-providers-cloudflare-dns"]').text()).toContain('AWS Route 53')

    // Switching to local_http01 hides the DNS-01 capability card
    await wrapper.get('[data-test="cert-form-advanced"] .workbench-section__trigger').trigger('click')
    await selectOption(wrapper, '[data-name="issuer-mode"]', 'local_http01')
    await flushPromises()
    expect(wrapper.find('[data-test="cert-dns-plugin-capabilities"]').exists()).toBe(false)

    // Marketplace/API failure never blocks certificate save
    mocks.fetchPluginCapabilitiesStatus.mockRejectedValueOnce(new Error('offline'))
    const offlineWrapper = mountForm()
    await flushPromises()
    expect(offlineWrapper.get('[data-test="plugin-capability-load-error"]').text()).toContain('不影响保存当前配置')

    await offlineWrapper.get('#cert-domain').setValue('wildcard.example.com')
    await offlineWrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).toHaveBeenCalledTimes(1)
  })

  it('switches between all four issuance mode cards cleanly', async () => {
    const wrapper = mountForm()
    await flushPromises()

    await wrapper.get('[data-testid="cert-mode-http01"]').trigger('click')
    await flushPromises()
    expect(getSelectValue(wrapper, '[data-name="issuer-mode"]')).toBe('local_http01')
    expect(getSelectValue(wrapper, '[data-name="certificate-type"]')).toBe('acme')

    await wrapper.get('[data-testid="cert-mode-uploaded"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('#cert-pem').exists()).toBe(true)
    expect(getSelectValue(wrapper, '[data-name="certificate-type"]')).toBe('uploaded')

    await wrapper.get('[data-testid="cert-mode-internal_ca"]').trigger('click')
    await flushPromises()
    expect(getSelectValue(wrapper, '[data-name="certificate-type"]')).toBe('internal_ca')
    expect(getSelectValue(wrapper, '[data-name="usage"]')).toBe('relay_tunnel')
  })
})

describe('CertificateForm en-US zero-leak', () => {
  useEnglishLocale()

  it('renders without leaking Chinese', async () => {
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({ marketplace_available: true, capabilities: [] })
    const wrapper = mountForm()
    await flushPromises()
    await wrapper.get('[data-test="cert-form-advanced"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
