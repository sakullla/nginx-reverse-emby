import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CertificateForm from './CertificateForm.vue'
import { getSelectValue, selectOption } from '../test/selectHelpers'

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn()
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
  })

  it('replaces all native selects with BaseSelect and switches issuer mode when scope changes to IP', async () => {
    const wrapper = mountForm()
    await wrapper.get('.advanced-toggle').trigger('click')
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
})
