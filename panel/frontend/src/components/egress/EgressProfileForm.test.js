import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import EgressProfileForm from './EgressProfileForm.vue'
import { getSelectOptions, selectOption } from '../../test/selectHelpers'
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

const TYPE_SELECT = '[data-name="type"]'

describe('EgressProfileForm', () => {
  it('submits a socks profile payload', async () => {
    const wrapper = mountForm()

    await inputByName(wrapper, 'name').setValue('office socks')
    await selectOption(wrapper, TYPE_SELECT, 'socks')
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

  it('offers only direct and proxy profile types via BaseSelect', async () => {
    const wrapper = mountForm()

    expect(wrapper.findAll('select')).toHaveLength(0)
    const options = await getSelectOptions(wrapper, TYPE_SELECT)
    expect(options.map((option) => option.value)).toEqual([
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

    await selectOption(wrapper, TYPE_SELECT, 'direct')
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
    const options = await getSelectOptions(wrapper, TYPE_SELECT)
    expect(options.map((option) => option.label)).toEqual(['Direct', 'SOCKS', 'HTTP CONNECT'])
    expect(wrapper.text()).toContain('Proxy URL')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
