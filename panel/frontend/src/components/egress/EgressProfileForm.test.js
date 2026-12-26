import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import EgressProfileForm from './EgressProfileForm.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
})

function mountForm(initialData = null) {
  const wrapper = mount(EgressProfileForm, {
    attachTo: document.body,
    props: { initialData }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

function inputByName(wrapper, name) {
  return wrapper.get(`[name="${name}"]`)
}

function selectType(wrapper, type) {
  return wrapper.get(`[role="radio"][data-value="${type}"]`).trigger('click')
}

describe('EgressProfileForm', () => {
  it('submits a socks profile payload', async () => {
    const wrapper = mountForm()

    await inputByName(wrapper, 'name').setValue('office socks')
    await selectType(wrapper, 'socks')
    await inputByName(wrapper, 'proxy_url').setValue('socks5://127.0.0.1:1080')
    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('submit')[0][0]).toMatchObject({
      name: 'office socks',
      type: 'socks',
      proxy_url: 'socks5://127.0.0.1:1080',
      enabled: true
    })
  })

  it('allows saving an unchanged redacted proxy url', async () => {
    const wrapper = mountForm({
      id: 17,
      name: 'office socks',
      type: 'socks',
      proxy_url: 'socks5://user:xxxxx@127.0.0.1:1080',
      enabled: true
    })

    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('submit')[0][0]).toMatchObject({
      name: 'office socks',
      type: 'socks',
      proxy_url: 'socks5://user:xxxxx@127.0.0.1:1080',
      enabled: true
    })
  })

  it('focuses the first invalid input and keeps each error associated with its field', async () => {
    const wrapper = mountForm()
    await selectType(wrapper, 'socks')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(document.activeElement).toBe(inputByName(wrapper, 'name').element)
    for (const input of ['name', 'proxy_url']) {
      const id = inputByName(wrapper, input).attributes('aria-describedby')
      expect(document.getElementById(id)?.getAttribute('role')).toBe('alert')
    }
    await inputByName(wrapper, 'name').setValue('Proxy')
    expect(wrapper.findAll('[role="alert"]')).toHaveLength(1)
    await selectType(wrapper, 'direct')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.emitted('submit')).toBeUndefined()
  })

  it('selects the masked password when changing the address and accepts the corrected value', async () => {
    const wrapper = mountForm({ name: 'Tokyo', type: 'socks', proxy_url: 'socks5://user:xxxxx@old:1080' })
    const url = inputByName(wrapper, 'proxy_url')
    await url.setValue('socks5://user:xxxxx@new:1080')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(document.activeElement).toBe(url.element)
    expect(url.element.value.slice(url.element.selectionStart, url.element.selectionEnd)).toBe('xxxxx')
    expect(wrapper.get('[role="alert"]').text()).toContain('密码')
    await url.setValue('socks5://user:updated@new:1080')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')[0][0].proxy_url).toBe('socks5://user:updated@new:1080')
  })

  it.each([
    ['http', 'http://example.org'],
    ['http', 'http://example.org:0'],
    ['http', 'http://example.org:65536'],
    ['http', 'https://example.org:443'],
    ['http', 'http://:8080'],
    ['socks', 'socks5://[::1]'],
    ['socks', 'socks5://user:xxxxx@proxy:1080'],
    ['socks', 'http://proxy:8080'],
    ['socks', 'socks5://host:bad'],
  ])('rejects an invalid %s address %s before submission', async (type, value) => {
    const wrapper = mountForm({ name: 'Proxy', type })
    await inputByName(wrapper, 'proxy_url').setValue(value)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(document.activeElement.name).toBe('proxy_url')
    expect(wrapper.get('[role="alert"]').text()).not.toContain('infra.')
  })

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
    expect(wrapper.emitted('submit')[1][0]).toMatchObject({ proxy_url: 'http://localhost:80', enabled: false })
    await wrapper.setProps({ isLoading: true })
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')).toHaveLength(2)
    expect(wrapper.get('[type="submit"]').element.disabled).toBe(true)
  })

  it('switches between direct, SOCKS and HTTP with arrow keys', async () => {
    const wrapper = mountForm()

    await wrapper.get('[role="radio"][aria-checked="true"]').trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.get('[role="radio"][aria-checked="true"]').attributes('data-value')).toBe('socks')
    expect(document.activeElement.dataset.value).toBe('socks')
    expect(inputByName(wrapper, 'proxy_url').element.placeholder).toContain('socks5://')
    const options = wrapper.findAll('[role="radio"]')
    expect(options.map((option) => option.attributes('data-value'))).toEqual([
      'direct',
      'socks',
      'http'
    ])
  })

  it('switches from a proxy profile to direct without submitting its url', async () => {
    const wrapper = mountForm({
      id: 42,
      name: 'office proxy',
      type: 'http',
      proxy_url: 'http://127.0.0.1:8080',
      enabled: true
    })

    await selectType(wrapper, 'direct')
    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('submit')[0][0]).toMatchObject({
      name: 'office proxy',
      type: 'direct',
      proxy_url: ''
    })
  })

  it('emits cancel from the secondary button without submitting', async () => {
    const wrapper = mountForm()

    const cancel = wrapper.findAll('button').find((button) => button.text() === '取消')
    expect(cancel).toBeTruthy()
    expect(cancel.classes()).toContain('btn--secondary')

    await cancel.trigger('click')

    expect(wrapper.emitted('cancel')).toHaveLength(1)
    expect(wrapper.emitted('submit')).toBeUndefined()
  })
})

describe('EgressProfileForm en-US zero-leak rendering', () => {
  useEnglishLocale()

  it('renders form fields and type options in en-US without Chinese leaks', async () => {
    const wrapper = mountForm({
      id: 17,
      name: 'office socks',
      type: 'socks',
      proxy_url: 'socks5://127.0.0.1:1080',
      enabled: true,
      description: 'Office proxy'
    })
    const options = wrapper.findAll('[role="radio"]')
    expect(options.map((option) => option.text())).toEqual(['Direct', 'SOCKS', 'HTTP CONNECT'])
    expect(wrapper.text()).toContain('Proxy URL')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
