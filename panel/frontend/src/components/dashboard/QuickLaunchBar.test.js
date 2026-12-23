import { afterEach, describe, expect, it } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import QuickLaunchBar from './QuickLaunchBar.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

function mountBar() {
  return mount(QuickLaunchBar, {
    global: { stubs: { RouterLink: RouterLinkStub } }
  })
}

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('QuickLaunchBar', () => {
  it('links 1-click scenarios to /services/new templates', () => {
    const wrapper = mountBar()
    expect(wrapper.findComponent('[data-testid="quick-launch-media"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'web', template: 'webEmby' }
    })
    expect(wrapper.findComponent('[data-testid="quick-launch-web"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'web' }
    })
    expect(wrapper.findComponent('[data-testid="quick-launch-port"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'port' }
    })
    expect(wrapper.findComponent('[data-testid="quick-launch-game"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'port', template: 'portGameTcp' }
    })
    expect(wrapper.findComponent('[data-testid="quick-launch-more"]').props('to')).toBe('/services/new')
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountBar()
    expect(wrapper.text()).toContain('Quick Launch')
    expect(wrapper.text()).toContain('Emby / Jellyfin')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
