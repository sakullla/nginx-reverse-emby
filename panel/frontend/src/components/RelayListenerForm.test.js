import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import RelayListenerForm from './RelayListenerForm.vue'
import { selectOption } from '../test/selectHelpers'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
})

const mocks = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn()
}))

vi.mock('../hooks/useRelayListeners', () => ({
  useCreateRelayListener: () => ({
    isPending: { value: false },
    mutateAsync: mocks.createMutateAsync
  }),
  useUpdateRelayListener: () => ({
    isPending: { value: false },
    mutateAsync: mocks.updateMutateAsync
  })
}))

function mountForm(props = {}) {
  const wrapper = mount(RelayListenerForm, {
    attachTo: document.body,
    global: { plugins: [[VueQueryPlugin, { queryClient: new QueryClient() }]] },
    props: {
      agentId: 'local',
      ...props
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

function selectGroupByLabel(wrapper, labelText) {
  const group = wrapper
    .findAll('.form-group')
    .find((item) => item.find('.form-label').exists() && item.find('.form-label').text() === labelText)
  if (!group) throw new Error(`Missing form group: ${labelText}`)
  return group
}

async function chooseByLabel(wrapper, labelText, value) {
  const group = selectGroupByLabel(wrapper, labelText)
  const section = group.element.closest('.workbench-section')
  const trigger = section?.querySelector('.workbench-section__trigger')
  if (trigger?.getAttribute('aria-expanded') === 'false') {
    trigger.click()
    await flushPromises()
  }
  return selectOption(group, '.base-select__trigger', value)
}

async function fillRequiredFields(wrapper) {
  await wrapper.get('#relay-name').setValue('relay-main')
  await wrapper.get('input[type="number"]').setValue(7443)
  await wrapper.get('#relay-endpoint').setValue('relay.example.com:7443')
}

async function submit(wrapper) {
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

describe('RelayListenerForm transport behavior', () => {
  beforeEach(() => {
    mocks.createMutateAsync.mockReset()
    mocks.updateMutateAsync.mockReset()
    mocks.createMutateAsync.mockResolvedValue({})
    mocks.updateMutateAsync.mockResolvedValue({})
  })

  it('only submits the chosen trust fields and preserves drafts across mode changes', async () => {
    const wrapper = mountForm()
    await fillRequiredFields(wrapper)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    await wrapper.get('#relay-pin-set').setValue('spki_sha256:sample')
    wrapper.findComponent({ name: 'CertificatePicker' }).vm.$emit('update:modelValue', ['3', '11'])
    await chooseByLabel(wrapper, '信任策略', 'auto')
    expect(wrapper.find('#relay-pin-set').exists()).toBe(false)
    await chooseByLabel(wrapper, '信任策略', 'custom')
    expect(wrapper.get('#relay-pin-set').element.value).toBe('spki_sha256:sample')
    await chooseByLabel(wrapper, 'TLS 模式', 'ca_only')
    expect(wrapper.find('#relay-pin-set').exists()).toBe(false)
    await submit(wrapper)
    expect(mocks.createMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      tls_mode: 'ca_only', pin_set: [], trusted_ca_certificate_ids: [3, 11]
    }))
  })
})
