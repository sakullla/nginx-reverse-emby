import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import HelpDrawer from './HelpDrawer.vue'
import { __resetPreferenceCacheForTests } from '../../hooks/usePreference'
import { ONBOARDING_CHECKLIST_KEY } from '../dashboard/onboardingState'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  routePath: '/'
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: mocks.routePath }),
  useRouter: () => ({ push: mocks.push }),
  RouterLink: { props: ['to'], template: '<a :data-to="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>' }
}))

let wrapper = null

// Mirrors the TopBar help button: a trigger that opens the drawer.
const HelpHarness = defineComponent({
  props: { completedSteps: { type: Number, default: null } },
  emits: ['reopen-onboarding'],
  setup(props, { emit }) {
    const open = ref(false)
    return () => [
      h('button', { 'data-testid': 'help-entry-btn', onClick: () => { open.value = true } }, 'help'),
      h(HelpDrawer, {
        modelValue: open.value,
        completedSteps: props.completedSteps,
        'onUpdate:modelValue': (value) => { open.value = value },
        onReopenOnboarding: () => emit('reopen-onboarding')
      })
    ]
  }
})

beforeEach(() => {
  localStorage.clear()
  __resetPreferenceCacheForTests()
  mocks.push.mockReset()
  mocks.routePath = '/'
  setLocale('zh-CN', { persist: false })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

describe('HelpDrawer', () => {
  it('opens the help drawer, lists common troubleshooting guides, and reopens onboarding', async () => {
    localStorage.setItem(`pref:${ONBOARDING_CHECKLIST_KEY}`, JSON.stringify({
      started: true,
      dismissed: true,
      verifyDone: false,
      httpsDone: false,
      reopened: false
    }))
    __resetPreferenceCacheForTests()

    wrapper = mount(HelpHarness, {
      props: { completedSteps: 1 },
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })

    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await nextTick()

    const drawer = document.body.querySelector('[data-testid="help-drawer"]')
    expect(drawer).toBeTruthy()
    expect(drawer.querySelector('[data-testid="help-guide-port"]')).toBeTruthy()
    expect(drawer.querySelector('[data-testid="help-guide-dns"]')).toBeTruthy()
    expect(drawer.querySelector('[data-testid="help-guide-certificate"]')).toBeTruthy()
    expect(drawer.querySelector('[data-testid="help-guide-needs_upgrade"]')).toBeTruthy()

    drawer.querySelector('[data-testid="help-reopen-onboarding"]').click()
    await flushPromises()
    await nextTick()

    const saved = JSON.parse(localStorage.getItem(`pref:${ONBOARDING_CHECKLIST_KEY}`))
    expect(saved.started).toBe(true)
    expect(saved.dismissed).toBe(false)
    expect(saved.reopened).toBe(true)
    expect(wrapper.emitted('reopen-onboarding')).toHaveLength(1)
  })

  it('navigates back to overview when reopening onboarding from another route', async () => {
    mocks.routePath = '/services'
    wrapper = mount(HelpHarness, {
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })

    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await nextTick()
    document.body.querySelector('[data-testid="help-reopen-onboarding"]').click()
    await flushPromises()

    expect(mocks.push).toHaveBeenCalledWith('/')
  })

  it('renders cleanly in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    wrapper = mount(HelpHarness, {
      props: { completedSteps: 2 },
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })

    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await nextTick()

    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    expect(collectLeakedChinese(document.body)).toEqual([])
    expect(document.body.querySelector('[data-testid="help-docs-link"]').getAttribute('href')).toContain('/en/')
  })
})
