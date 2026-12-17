import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import OnboardingChecklist from './OnboardingChecklist.vue'
import { ONBOARDING_CHECKLIST_KEY, reopenOnboardingChecklist } from './onboardingState'
import { __resetPreferenceCacheForTests } from '../../hooks/usePreference'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const PREF_KEY = `pref:${ONBOARDING_CHECKLIST_KEY}`

const onlineAgentNoServices = [
  { id: 'local', status: 'online', services_count: { web: 0, port: 0 } }
]
const offlineAgentNoServices = [
  { id: 'local', status: 'offline', services_count: { web: 0, port: 0 } }
]
const onlineAgentWithServices = [
  { id: 'local', status: 'online', services_count: { web: 2, port: 1 } }
]
const sampleWebService = {
  id: 11,
  kind: 'web',
  name: 'Emby',
  entry: { frontend_url: 'https://emby.example.com' },
  client_check: { confirmed: false }
}

function mountChecklist(props = {}) {
  return mount(OnboardingChecklist, {
    props: { agents: onlineAgentNoServices, services: [], loaded: true, ...props },
    global: { stubs: { RouterLink: RouterLinkStub } }
  })
}

function storedState() {
  const raw = localStorage.getItem(PREF_KEY)
  return raw ? JSON.parse(raw) : null
}

beforeEach(() => {
  localStorage.clear()
  __resetPreferenceCacheForTests()
  setLocale('zh-CN', { persist: false })
})

afterEach(() => {
  setLocale('zh-CN', { persist: false })
})

describe('OnboardingChecklist', () => {
  it('shows three data-driven steps for a fresh instance with zero services and marks step 1 from real online node', () => {
    const wrapper = mountChecklist()

    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="onboarding-step-node"]').classes()).toContain('onboarding__step--done')
    expect(wrapper.find('[data-testid="onboarding-step-service"]').classes()).not.toContain('onboarding__step--done')
    expect(wrapper.find('[data-testid="onboarding-step-verify"]').classes()).not.toContain('onboarding__step--done')
    expect(wrapper.get('[data-testid="onboarding-progress"]').text()).toContain('1 / 3')
    expect(storedState().started).toBe(true)
  })

  it('keeps step 1 incomplete when no agent is online and links to /agents', () => {
    const wrapper = mountChecklist({ agents: offlineAgentNoServices })
    expect(wrapper.find('[data-testid="onboarding-step-node"]').classes()).not.toContain('onboarding__step--done')
    expect(wrapper.findComponent('[data-testid="onboarding-add-node"]').props('to')).toBe('/agents')
  })

  it('routes step 2 CTAs to /services/new for web and port and prevents completing step 2 or 3 without a real service', () => {
    const wrapper = mountChecklist()

    expect(wrapper.findComponent('[data-testid="onboarding-add-web"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'web' }
    })
    expect(wrapper.findComponent('[data-testid="onboarding-add-port"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'port' }
    })
    // No manual override button for step 2; step 3 waits until a service exists
    expect(wrapper.find('[data-testid="onboarding-service-done"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="onboarding-verify-done"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="onboarding-verify-waiting"]').exists()).toBe(true)
  })

  it('does not auto-start when the instance already has services', () => {
    const wrapper = mountChecklist({ agents: onlineAgentWithServices, services: [sampleWebService] })

    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(storedState()?.started ?? false).toBe(false)
  })

  it('waits until data is loaded before showing or persisting preference', () => {
    const wrapper = mountChecklist({ agents: [], services: [], loaded: false })

    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(storedState()).toBeNull()
  })

  it('completes step 2 automatically when a service is created, unlocks step 3 open/confirm, and collapses once verified', async () => {
    const wrapper = mountChecklist()
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(true)

    await wrapper.setProps({ agents: onlineAgentWithServices, services: [sampleWebService] })

    expect(wrapper.find('[data-testid="onboarding-step-service"]').classes()).toContain('onboarding__step--done')
    expect(wrapper.find('[data-testid="onboarding-service-done"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="onboarding-open-entry"]').attributes('href')).toBe('https://emby.example.com')

    await wrapper.get('[data-testid="onboarding-verify-done"]').trigger('click')
    expect(storedState().verifyDone).toBe(true)
    // All 3 steps done on initial run -> auto collapses
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
  })

  it('marks step 3 complete automatically when a service has client_check.confirmed=true', async () => {
    const wrapper = mountChecklist()
    await wrapper.setProps({
      agents: onlineAgentWithServices,
      services: [{ ...sampleWebService, client_check: { confirmed: true } }]
    })
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
  })

  it('stays dismissed across remounts and reappears when reopened from Help or About (even if all steps are complete)', async () => {
    const first = mountChecklist()
    await first.get('[data-testid="onboarding-dismiss"]').trigger('click')
    expect(first.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(storedState().dismissed).toBe(true)
    first.unmount()

    const second = mountChecklist()
    expect(second.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    second.unmount()

    // Reopen via Help drawer helper when all 3 steps are already satisfied
    reopenOnboardingChecklist()
    const reopened = mountChecklist({
      agents: onlineAgentWithServices,
      services: [{ ...sampleWebService, client_check: { confirmed: true } }]
    })
    expect(reopened.find('[data-testid="onboarding-checklist"]').exists()).toBe(true)
    expect(reopened.find('[data-testid="onboarding-completed-banner"]').exists()).toBe(true)
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountChecklist()
    expect(wrapper.text()).toContain('Publish your first service in 3 steps')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
