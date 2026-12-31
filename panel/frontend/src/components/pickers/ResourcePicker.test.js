import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ResourcePicker from './ResourcePicker.vue'
import { resetRecentPicksCache } from './recentPicks.js'
import { resetPickerStack } from './pickerStack.js'

function makeItems(count, offset = 0) {
  return Array.from({ length: count }, (_, index) => ({ id: `n-${offset + index}`, name: `Node ${offset + index}` }))
}

let wrapper

function mountPicker(props = {}) {
  wrapper = mount(ResourcePicker, {
    attachTo: document.body,
    props: {
      kind: 'test',
      items: makeItems(10),
      total: 10,
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }),
      ...props
    }
  })
  return wrapper
}

const panel = () => document.body.querySelector('.resource-picker__panel')
const search = () => document.body.querySelector('.resource-picker__search-input')

async function openPicker() {
  await wrapper.get('.resource-picker__trigger').trigger('click')
  await nextTick()
  await nextTick()
}

beforeEach(() => {
  localStorage.clear()
  resetRecentPicksCache()
  resetPickerStack()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('ResourcePicker data states', () => {
  it('discards a slow select-all response after the user changes the search', async () => {
    let resolve
    mountPicker({
      modelValue: ['n-1'],
      multiple: true,
      fetchAllIds: () => new Promise(done => { resolve = done })
    })
    await openPicker()
    panel().querySelector('[data-action=select-all-matching]').click()
    search().value = 'n-2'
    search().dispatchEvent(new Event('input', { bubbles: true }))
    resolve({ ids: ['n-2', 'n-3'] })
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
