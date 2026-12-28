// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { useAnchorTracking } from './useAnchorTracking'

describe('useAnchorTracking', () => {
  let frames
  const tick = () => { const run = [...frames.values()]; frames.clear(); run.forEach((callback) => callback()) }

  beforeEach(() => {
    frames = new Map()
    let id = 0
    vi.stubGlobal('requestAnimationFrame', (callback) => { frames.set(++id, callback); return id })
    vi.stubGlobal('cancelAnimationFrame', (handle) => frames.delete(handle))
  })
  afterEach(() => vi.unstubAllGlobals())

  it('repositions only when the anchor moved, and only while open', async () => {
    const open = ref(false)
    const rect = { top: 100, left: 10, width: 200, height: 36 }
    const reposition = vi.fn()
    const wrapper = mount({
      setup() { useAnchorTracking(open, () => ({ getBoundingClientRect: () => ({ ...rect }) }), reposition) },
      template: '<div />',
    })
    expect(frames.size).toBe(0)

    open.value = true
    await nextTick()
    tick()
    expect(reposition).not.toHaveBeenCalled()
    rect.top = 79
    tick()
    tick()
    expect(reposition).toHaveBeenCalledTimes(1)

    open.value = false
    await nextTick()
    expect(frames.size).toBe(0)

    open.value = true
    await nextTick()
    wrapper.unmount()
    expect(frames.size).toBe(0)
  })
})
