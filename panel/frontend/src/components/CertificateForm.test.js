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

  it.each([
    ['203.0.113.10', 'https', 'ip', 'local_http01'],
    ['2001:db8::1', 'https', 'ip', 'local_http01'],
    ['*.example.com', 'http01', 'domain', 'master_cf_dns']
  ])('offers a targeted correction for %s without overwriting other fields', async (domain, initialPreset, scope, issuerMode) => {
    const wrapper = mountForm({ initialPreset })
    await wrapper.get('#cert-tags').setValue('edge')
    await wrapper.get('#cert-domain').setValue(domain)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('#cert-domain').element)
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    await wrapper.get('#cert-domain-error button').trigger('click')
    expect(wrapper.find('#cert-domain-error').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      domain, scope, issuer_mode: issuerMode, tags: ['edge']
    }))
  })

  it('extracts only the host on request and never echoes URL credentials into suggestions or submits them', async () => {
    const wrapper = mountForm()
    await wrapper.get('#cert-domain').setValue('https://someone:mock-secret@media.example.com:8443/test?key=mock-param')
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.get('#cert-domain-error').text()).not.toMatch(/mock-secret|mock-param/)
    await wrapper.get('[data-testid="cert-apply-host-fix"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({ domain: 'media.example.com' }))
  })

  it('prevents malformed addresses and corrects the IP scope when returning to a domain', async () => {
    const wrapper = mountForm()
    for (const invalid of ['999.3.2.1', 'many names', '*test.example.com', '2001:db8::not-ip']) {
      await wrapper.get('#cert-domain').setValue(invalid)
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      expect(wrapper.get('#cert-domain').attributes('aria-invalid')).toBe('true')
      expect(mocks.createMutateAsync).not.toHaveBeenCalled()
    }
    await wrapper.get('#cert-domain').setValue('[2001:db8::1]:443')
    await wrapper.get('[data-testid="cert-apply-host-fix"]').trigger('click')
    expect(wrapper.get('#cert-domain').element.value).toBe('2001:db8::1')
    await wrapper.get('#cert-domain').setValue('*.example.com')
    await wrapper.get('[data-testid="cert-apply-host-fix"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      domain: '*.example.com', scope: 'domain', issuer_mode: 'master_cf_dns'
    }))
  })

  it('protects the system CA even when the system tag was not returned by the list API', async () => {
    const wrapper = mountForm({ initialData: { id: 5, usage: 'relay_ca', domain: '__relay-ca.internal', certificate_type: 'internal_ca' } })
    expect(wrapper.get('#cert-domain').attributes('disabled')).toBeDefined()
    expect(wrapper.find('.cert-form__submit').exists()).toBe(false)
    await wrapper.get('form').trigger('submit')
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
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

    await wrapper.get('#cert-domain').setValue('new.example.com')
    expect(wrapper.find('.cert-form__submit-error').exists()).toBe(false)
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
    expect(wrapper.emitted('saving-change').at(-1)).toEqual([true])
    expect(submit.find('.spinner').exists()).toBe(true)

    resolveCreate({})
    await flushPromises()
    expect(wrapper.get('.cert-form__submit').find('.spinner').exists()).toBe(false)
    expect(wrapper.emitted('success')).toHaveLength(1)
    expect(wrapper.emitted('saving-change').at(-1)).toEqual([false])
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

  it('keeps mode selection and DNS availability in sync with advanced settings and keyboard input', async () => {
    const wrapper = mountForm()
    await wrapper.get('[data-test="cert-form-advanced"] .workbench-section__trigger').trigger('click')
    await selectOption(wrapper, '[data-name="certificate-type"]', 'uploaded')
    await flushPromises()
    expect(wrapper.get('[data-testid="cert-mode-uploaded"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-test="cert-dns-plugin-capabilities"]').exists()).toBe(false)
    expect(getSelectValue(wrapper, '[data-name="issuer-mode"]')).toBe('local_http01')
    await wrapper.get('[data-testid="cert-mode-uploaded"]').trigger('keydown', { key: 'Home' })
    await flushPromises()
    expect(wrapper.get('[data-testid="cert-mode-https"]').attributes('aria-checked')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="cert-mode-https"]').element)
    expect(wrapper.find('[data-test="cert-dns-plugin-capabilities"]').exists()).toBe(true)
  })

  it.each(['https', 'http01', 'internal_ca'])('keeps the upload draft locally but excludes it from a %s request', async (mode) => {
    const wrapper = mountForm({ initialPreset: 'uploaded' })
    await wrapper.get('#cert-domain').setValue('example.com')
    await wrapper.get('#cert-pem').setValue('draft-cert')
    await wrapper.get('#cert-key').setValue('draft-key')
    await wrapper.get('#cert-ca').setValue('draft-chain')
    await wrapper.get(`[data-testid="cert-mode-${mode}"]`).trigger('click')
    expect(wrapper.find('#cert-key').exists()).toBe(false)
    await wrapper.get('[data-testid="cert-mode-uploaded"]').trigger('click')
    expect(wrapper.get('#cert-key').element.value).toBe('draft-key')
    await wrapper.get(`[data-testid="cert-mode-${mode}"]`).trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const [payload] = mocks.createMutateAsync.mock.calls[0]
    for (const name of ['certificate_pem', 'private_key_pem', 'ca_pem']) {
      expect(payload).not.toHaveProperty(name)
    }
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

  it('prevents a slow file read overwriting later input and resets key visibility across modes', async () => {
    const wrapper = mountForm({ initialPreset: 'uploaded' })
    const key = '-----BEGIN PRIVATE KEY-----\nmock\n-----END PRIVATE KEY-----'
    let complete
    await chooseFile(wrapper, 'key', () => new Promise(resolve => { complete = resolve }))
    expect(wrapper.get('.cert-form__submit').element.disabled).toBe(true)
    await wrapper.get('#cert-key').setValue('newer text')
    complete(key)
    await flushPromises()
    expect(wrapper.get('#cert-key').element.value).toBe('newer text')
    expect(wrapper.get('.cert-form__submit').element.disabled).toBe(false)
    await chooseFile(wrapper, 'key', async () => key)
    expect(wrapper.get('#cert-key').element.value).toBe(key)
    const visibility = () => wrapper.get('[data-testid="cert-key-visibility"]')
    await visibility().trigger('click')
    expect(visibility().attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="cert-mode-https"]').trigger('click')
    await wrapper.get('[data-testid="cert-mode-uploaded"]').trigger('click')
    expect(visibility().attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('#cert-key').element.value).toBe(key)
  })

  it('requires both fields when converting a certificate to an upload', async () => {
    const wrapper = mountForm({ initialData: { id: 3, domain: 'example.com', certificate_type: 'acme' } })
    await wrapper.get('[data-testid="cert-mode-uploaded"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(wrapper.get('#cert-pem').element)
    await wrapper.get('#cert-pem').setValue(' sample ')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('#cert-key').element)
    await wrapper.get('#cert-key').setValue(' sample-key ')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).not.toHaveBeenCalled()
    const dialog = document.querySelector('[role="alertdialog"]')
    expect(dialog.textContent).toContain('example.com')
    expect(dialog.textContent).not.toContain('sample-key')
    dialog.querySelector('.delete-dialog__btn--cancel').click()
    await flushPromises()
    expect(wrapper.get('#cert-key').element.value.trim()).toBe('sample-key')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    document.querySelector('.delete-dialog__btn--confirm').click()
    await flushPromises()
    expect(mocks.updateMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      id: 3, certificate_type: 'uploaded', certificate_pem: 'sample', private_key_pem: 'sample-key', ca_pem: ''
    }))
  })

  it('retains existing uploaded material on metadata edits and prevents an unsupported source switch', async () => {
    const wrapper = mountForm({ initialData: {
      id: 5, domain: 'example.com', issuer_mode: 'local_http01', certificate_type: 'uploaded', tags: ['one,two']
    } })
    expect(wrapper.find('[data-testid="cert-mode-https"]').exists()).toBe(false)
    expect(wrapper.get('[data-name="certificate-type"]').attributes('disabled')).toBeDefined()
    await wrapper.get('#cert-tags').setValue('edge')
    expect(wrapper.vm.isDirty).toBe(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const [payload] = mocks.updateMutateAsync.mock.calls[0]
    expect(payload.tags).toEqual(['one,two', 'edge'])
    expect(payload).not.toHaveProperty('certificate_pem')
    expect(payload).not.toHaveProperty('private_key_pem')
    expect(payload).not.toHaveProperty('ca_pem')
    expect(wrapper.vm.isDirty).toBe(false)
  })

  it('switches between all four issuance modes', async () => {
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

describe('CertificateForm default fields', () => {
  beforeEach(() => {
    mocks.updateMutateAsync.mockReset().mockResolvedValue({})
    mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({ marketplace_available: true, capabilities: [] })
  })

  const isFolded = (wrapper, selector) => {
    const panel = wrapper.get(selector).element.closest('.workbench-section__body')
    return Boolean(panel?.hasAttribute('hidden'))
  }

  it('keeps tags, the enabled switch and the remaining parameters in advanced settings', () => {
    const wrapper = mountForm()
    expect(isFolded(wrapper, '#cert-domain')).toBe(false)
    for (const selector of ['#cert-tags', '[data-test="cert-enabled"]', '#cert-scope', '#cert-usage']) {
      expect(isFolded(wrapper, selector)).toBe(true)
    }
    expect(wrapper.get('[data-test="cert-enabled"] [role="switch"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(wrapper.get('#cert-domain').attributes('aria-describedby')).toBe('cert-domain-hint')
    expect(wrapper.get('#cert-domain-hint').text()).toContain('DNS-01')
  })

  it('shows that an edited certificate is disabled without opening advanced settings', async () => {
    const wrapper = mountForm({ initialData: { id: 4, domain: 'off.example.com', certificate_type: 'acme', enabled: false, tags: ['edge'] } })
    expect(wrapper.findAll('[data-test="cert-enabled"]')).toHaveLength(1)
    expect(isFolded(wrapper, '[data-test="cert-enabled"]')).toBe(false)
    expect(wrapper.get('[data-test="cert-enabled"] [role="switch"]').attributes('aria-checked')).toBe('false')
    expect(wrapper.get('.workbench-section__summary').text()).toBe('#edge')
    await wrapper.get('[data-test="cert-enabled"] [role="switch"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateMutateAsync).toHaveBeenCalledWith(expect.objectContaining({ id: 4, enabled: true }))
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
