import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import EgressProfileForm from './EgressProfileForm.vue'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
})

function mountForm(initialData = null) {
  const wrapper = mount(EgressProfileForm, {
    attachTo: document.body,
    props: { initialData: initialData && { id: 5, related_services_count: 0, ...initialData } }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

async function confirmChanges() {
  await flushPromises()
  const dialog = document.querySelector('[role="alertdialog"]')
  expect(dialog.textContent).not.toMatch(/one%40two|one@two|a%2Fb|user:updated|user:xxxxx/)
  dialog.querySelector('.delete-dialog__btn--confirm').click()
  await flushPromises()
}

function inputByName(wrapper, name) {
  return wrapper.get(`[name="${name}"]`)
}

function selectType(wrapper, type) {
  return wrapper.get(`[role="radio"][data-value="${type}"]`).trigger('click')
}

describe('EgressProfileForm', () => {
  it('restores per-type drafts, submits explicit default ports and blocks duplicate submits while saving', async () => {
    const wrapper = mountForm({ name: 'Office', type: 'socks', proxy_url: 'socks5h://[::1]:1080' })
    await selectType(wrapper, 'http')
    expect(inputByName(wrapper, 'proxy_url').element.value).toBe('')
    await inputByName(wrapper, 'proxy_url').setValue('http://localhost:80')
    await selectType(wrapper, 'socks')
    expect(inputByName(wrapper, 'proxy_url').element.value).toBe('socks5h://[::1]:1080')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')[0][0].proxy_url).toBe('socks5h://[::1]:1080')
    await selectType(wrapper, 'http')
    await wrapper.get('[role="switch"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await confirmChanges()
    expect(wrapper.emitted('submit')[1][0]).toMatchObject({ proxy_url: 'http://localhost:80', enabled: false })
    await wrapper.setProps({ isLoading: true })
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')).toHaveLength(2)
    expect(wrapper.get('[type="submit"]').element.disabled).toBe(true)
  })
})
