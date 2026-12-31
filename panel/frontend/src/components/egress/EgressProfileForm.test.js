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

  it('keeps explicit port 80 while encoding credentials and hiding them from previews', async () => {
    const wrapper = mountForm({ name: 'Office', type: 'http' })
    const url = inputByName(wrapper, 'proxy_url')
    await url.setValue('[2001:db8::22]:80')
    await wrapper.get('[data-testid="egress-apply-scheme"]').trigger('click')
    expect(url.element.value).toBe('http://[2001:db8::22]:80')
    await wrapper.get('[data-testid="egress-credentials"]').trigger('click')
    const user = wrapper.get('[data-testid="egress-username"]')
    const secret = wrapper.get('[data-testid="egress-password"]')
    expect(document.activeElement).toBe(user.element)
    await user.setValue('one@two')
    await secret.setValue('a/b ?%!#')
    await flushPromises()
    expect(url.attributes('type')).toBe('password')
    expect(wrapper.get('[data-testid="egress-address-preview"]').text()).toBe('http://[2001:db8::22]:80')
    expect(wrapper.text()).not.toContain('one@two')
    await wrapper.get('form').trigger('submit')
    await confirmChanges()
    expect(wrapper.emitted('submit')[0][0].proxy_url).toBe('http://one%40two:a%2Fb%20%3F%25!%23@[2001:db8::22]:80')
    await wrapper.get('[data-testid="egress-clear-auth"]').trigger('click')
    expect(url.element.value).toBe('http://[2001:db8::22]:80')
    expect(url.attributes('type')).toBe('text')
    expect(wrapper.find('[data-testid="egress-password"]').exists()).toBe(false)
  })

  it('retains the original encoded account, requires a password after edits and resets on demand', async () => {
    const original = 'socks5://a%2bb:xxxxx@proxy:1080'
    const wrapper = mountForm({ name: 'Proxy', type: 'socks', proxy_url: original })
    const url = inputByName(wrapper, 'proxy_url')
    await wrapper.get('[data-testid="egress-credentials"]').trigger('click')
    const username = wrapper.get('[data-testid="egress-username"]')
    const password = wrapper.get('[data-testid="egress-password"]')
    expect(password.element.value).toBe('')
    expect(document.activeElement).toBe(password.element)
    await username.setValue('other')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(document.activeElement).toBe(password.element)
    expect(password.attributes('aria-invalid')).toBe('true')
    expect(password.attributes('placeholder')).not.toContain('留空')
    await username.setValue('a+b')
    expect(url.element.value).toBe(original)
    await password.setValue('changed')
    await wrapper.get('[data-testid="egress-proxy-reveal"]').trigger('click')
    expect(url.attributes('type')).toBe('text')
    await selectType(wrapper, 'direct')
    await selectType(wrapper, 'socks')
    const restored = inputByName(wrapper, 'proxy_url')
    expect(restored.attributes('type')).toBe('password')
    expect(restored.element.value).toContain(':changed@')
    await wrapper.get('[data-testid="egress-proxy-reset"]').trigger('click')
    expect(restored.element.value).toBe(original)
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('submit')[0][0].proxy_url).toBe(original)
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
    await confirmChanges()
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
    await confirmChanges()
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

    await confirmChanges()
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
