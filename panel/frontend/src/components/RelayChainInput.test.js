import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import RelayChainInput from './RelayChainInput.vue'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

const LISTENERS = [
  { id: 1, name: 'hk edge 1', public_host: 'hk1.example.com', public_port: 7443 },
  { id: 2, name: 'jp core 2', public_host: 'jp2.example.com', public_port: 8443 },
  { id: 3, name: 'us relay 3', public_host: 'us3.example.com', public_port: 9443 }
]

const wrappers = []

function mountControlled(initialLayers = [[]], listeners = LISTENERS) {
  const Host = defineComponent({
    components: { RelayChainInput },
    setup() {
      const layers = ref(initialLayers)
      return { layers, listeners }
    },
    template: '<RelayChainInput v-model="layers" :listeners="listeners" />'
  })
  const wrapper = mount(Host, { attachTo: document.body })
  wrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (wrappers.length) wrappers.pop().unmount()
  document.body.innerHTML = ''
})

describe('RelayChainInput', () => {
  it('teleports the dropdown popover to body and separates search input from role="listbox"', async () => {
    const wrapper = mountControlled([[]])
    await wrapper.get('.relay-editor__add-btn').trigger('click')
    await flushPromises()

    const popover = document.body.querySelector('.relay-editor__dropdown-popover')
    expect(popover).not.toBeNull()
    expect(popover.style.position).toBe('fixed')
    expect(popover.style.zIndex).toContain('--z-popover')

    const searchInput = popover.querySelector('.relay-editor__dropdown-search-input')
    const listbox = popover.querySelector('[role="listbox"]')
    expect(searchInput).not.toBeNull()
    expect(listbox).not.toBeNull()
    expect(listbox.contains(searchInput)).toBe(false)
    expect(listbox.querySelectorAll('[role="option"]')).toHaveLength(3)
  })

  it('allows typing spaces and Enter in search input without unintended item insertion, and selects only the actively highlighted option on Enter', async () => {
    const wrapper = mountControlled([[]])
    await wrapper.get('.relay-editor__add-btn').trigger('click')
    await flushPromises()

    const searchInput = document.body.querySelector('.relay-editor__dropdown-search-input')
    expect(searchInput).not.toBeNull()

    // Pressing Space in search input does not insert a listener.
    const spaceEvent = new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true })
    searchInput.dispatchEvent(spaceEvent)
    await flushPromises()
    expect(spaceEvent.defaultPrevented).toBe(false)
    expect(wrapper.vm.layers).toEqual([[]])

    // Pressing Enter without highlighting an option does not insert a listener and stops propagation.
    const parentKeydown = vi.fn()
    document.body.addEventListener('keydown', parentKeydown)
    const bareEnter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    searchInput.dispatchEvent(bareEnter)
    await flushPromises()
    expect(bareEnter.defaultPrevented).toBe(true)
    expect(parentKeydown).not.toHaveBeenCalled()
    expect(wrapper.vm.layers).toEqual([[]])

    // Filter with a space in the query, highlight with ArrowDown, then select with Enter.
    searchInput.value = 'jp core'
    searchInput.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()

    expect(document.body.querySelectorAll('[role="option"]')).toHaveLength(1)

    searchInput.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
    await flushPromises()
    const highlighted = document.body.querySelector('[role="option"]')
    expect(highlighted.getAttribute('aria-selected')).toBe('true')

    const confirmEnter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    searchInput.dispatchEvent(confirmEnter)
    await flushPromises()
    expect(parentKeydown).not.toHaveBeenCalled()
    expect(wrapper.vm.layers).toEqual([[2]])
    expect(document.body.querySelector('.relay-editor__dropdown-popover')).toBeNull()

    document.body.removeEventListener('keydown', parentKeydown)
  })

  it('stops Escape propagation so closing the dropdown does not close an enclosing modal', async () => {
    const wrapper = mountControlled([[]])
    await wrapper.get('.relay-editor__add-btn').trigger('click')
    await flushPromises()

    const documentKeydown = vi.fn()
    document.addEventListener('keydown', documentKeydown)

    const searchInput = document.body.querySelector('.relay-editor__dropdown-search-input')
    const escapeEvent = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    searchInput.dispatchEvent(escapeEvent)
    await flushPromises()

    expect(escapeEvent.defaultPrevented).toBe(true)
    expect(documentKeydown).not.toHaveBeenCalled()
    expect(document.body.querySelector('.relay-editor__dropdown-popover')).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('.relay-editor__add-btn').element)

    document.removeEventListener('keydown', documentKeydown)
  })

  it('focuses the new layer search input after addLayer()', async () => {
    const wrapper = mountControlled([])
    await wrapper.get('.relay-editor__add-layer').trigger('click')
    await flushPromises()

    const searchInput = document.body.querySelector('.relay-editor__dropdown-search-input')
    expect(searchInput).not.toBeNull()
    expect(document.activeElement).toBe(searchInput)
  })
})

describe('RelayChainInput en-US zero-leak rendering', () => {
  useEnglishLocale()

  it('renders empty state, layers, dropdown popover, and path preview in en-US without Chinese leaks', async () => {
    const emptyWrapper = mountControlled([], [])
    expect(emptyWrapper.text()).toContain('No Relay listeners available')
    expect(collectLeakedChinese(emptyWrapper.element)).toEqual([])

    const wrapper = mountControlled([[1], [2]], LISTENERS)
    await wrapper.get('.relay-editor__add-btn').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Layer 1')
    expect(wrapper.text()).toContain('Add Layer')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    const popover = document.body.querySelector('.relay-editor__dropdown-popover')
    expect(popover).not.toBeNull()
    expect(collectLeakedChinese(popover)).toEqual([])
  })
})
