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
  status: 'active',
  certificate: { state: 'ready' },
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
  it('rechecks an unavailable node and offers templates once a node can accept the service', async () => {
    const wrapper = mountChecklist({ agents: offlineAgentNoServices })
    await wrapper.get('[data-testid="onboarding-refresh"]').trigger('click')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
    await wrapper.setProps({ refreshing: true })
    expect(wrapper.get('[data-testid="onboarding-refresh"]').attributes('disabled')).toBeDefined()
    await wrapper.setProps({ agents: onlineAgentNoServices, refreshing: false })
    expect(wrapper.find('[data-testid="onboarding-refresh"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="onboarding-step-label-2"]').attributes('aria-current')).toBe('step')
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('offers a usable entry address but never presents a wildcard listen address as a client destination', async () => {
    const wrapper = mountChecklist()
    const service = { id: 'game-1', status: 'active', name: 'Game', kind: 'port', entry_agent_id: 'local', entry: { listen_host: '0.0.0.0', listen_port: 25565 } }
    await wrapper.setProps({ services: [service] })
    const entry = wrapper.get('[data-testid="onboarding-entry"]')
    expect(entry.text()).toContain('25565')
    expect(entry.text()).not.toContain('0.0.0.0')
    expect(entry.find('button').exists()).toBe(false)
    await wrapper.setProps({ agents: [{ ...onlineAgentNoServices[0], public_host: 'game.example.com' }] })
    expect(entry.text()).toContain('game.example.com:25565')
    expect(entry.find('button').exists()).toBe(true)
    expect(wrapper.find('[data-testid="onboarding-open-entry"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('skips completed steps and leads with publishing once a node is ready', () => {
    const wrapper = mountChecklist()

    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="onboarding-step-node"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="onboarding-step-service"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="onboarding-step-verify"]').exists()).toBe(false)
    expect(wrapper.get('[aria-current="step"]').attributes('data-testid')).toBe('onboarding-step-label-2')
    expect(storedState().started).toBe(true)
  })

  it('links offline nodes to the recovery list, never the publish form', () => {
    const wrapper = mountChecklist({ agents: offlineAgentNoServices })
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(false)
    expect(wrapper.findComponent('[data-testid="onboarding-add-node"]').props('to')).toBe('/agents?status=offline')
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
    expect(wrapper.findComponent('[data-testid="onboarding-add-media"]').props('to')).toEqual({
      path: '/services/new',
      query: { kind: 'web', template: 'webEmby' }
    })
    // No manual override button for step 2; step 3 waits until a service exists
    expect(wrapper.find('[data-testid="onboarding-service-done"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="onboarding-verify-done"]').exists()).toBe(false)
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

    expect(wrapper.find('[data-testid="onboarding-step-service"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="onboarding-step-verify"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="onboarding-open-entry"]').attributes('href')).toBe('https://emby.example.com')

    await wrapper.get('[data-testid="onboarding-verify-done"]').trigger('click')
    expect(storedState().verifyDone).toBe(true)
    // All 3 steps done on initial run -> auto collapses
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
  })

  it('ignores a stale client check and a cached service after removal', async () => {
    const wrapper = mountChecklist()
    await wrapper.setProps({
      servicesTotal: 1,
      services: [{ ...sampleWebService, client_check: { confirmed: true, stale: true } }]
    })
    expect(wrapper.find('[data-testid="onboarding-step-verify"]').exists()).toBe(true)
    await wrapper.setProps({ servicesTotal: 0 })
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(true)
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

  it('routes to progress, recovery or client verification without recording a result on navigation', async () => {
    const wrapper = mountChecklist()
    const target = () => wrapper.findComponent('[data-testid="onboarding-inspect-service"]').props('to')
    await wrapper.setProps({ servicesTotal: 1 })
    expect(target()).toBe('/services')
    await wrapper.setProps({ services: [{ ...sampleWebService, status: 'pending' }] })
    expect(wrapper.get('[aria-current="step"]').attributes('data-testid')).toBe('onboarding-step-label-3')
    expect(target()).toEqual({ name: 'service-detail', params: { id: '11' } })
    expect(wrapper.find('[data-testid="onboarding-verify-done"]').exists()).toBe(false)
    const failed = { ...sampleWebService, status: 'failed' }
    await wrapper.setProps({ services: [failed] })
    expect(target().query).toEqual({ tab: 'diagnostics' })
    expect(wrapper.find('[data-testid="onboarding-open-entry"]').exists()).toBe(false)
    await wrapper.setProps({ services: [failed, { ...sampleWebService, id: 'service/2' }] })
    expect(target()).toEqual({
      name: 'service-detail', params: { id: 'service/2' }, query: { tab: 'diagnostics', check: 'client' }
    })
    expect(storedState().verifyDone).toBe(false)
    await wrapper.setProps({ services: [{ ...sampleWebService, certificate: null }] })
    expect(target().query).toBeUndefined()
    expect(wrapper.find('[data-testid="onboarding-verify-done"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renders cleanly in en-US with zero leaked Chinese', () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountChecklist()
    expect(wrapper.text()).toContain('Publish your first service')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
