import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import HelpDrawer from './HelpDrawer.vue'
import { __resetPreferenceCacheForTests } from '../../hooks/usePreference'
import { ONBOARDING_CHECKLIST_KEY } from '../dashboard/onboardingState'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'
import { LOG_WINDOW_LIMIT } from '../logs/logHelpers.js'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  routePath: '/',
  query: {}
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: mocks.routePath, query: mocks.query }),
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
  mocks.query = {}
  setLocale('zh-CN', { persist: false })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

describe('HelpDrawer', () => {
  it('matches pasted errors locally, clears first on Escape, and forgets the text on close', async () => {
    wrapper = mount(HelpHarness, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    const open = () => wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await open()
    const find = id => document.querySelector(`[data-testid="help-${id}"]`)
    find('tab-troubleshooting').click()
    await nextTick()
    const field = find('search')
    const search = async query => {
      field.value = query
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
    }
    await search('connect ECONNREFUSED private.example.test')
    expect(find('guide-port').open).toBe(true)
    expect(find('guide-dns')).toBeNull()
    expect(mocks.push).not.toHaveBeenCalled()
    expect([...find('drawer').querySelectorAll('a')].some(link => link.href.includes('private.example.test'))).toBe(false)
    expect(JSON.stringify(localStorage)).not.toContain('private.example.test')
    field.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, key: 'Escape' }))
    await nextTick()
    expect(field.value).toBe('')
    expect(find('guide-offline')).toBeTruthy()
    expect(find('guide-conflict')).toBeTruthy()
    await search('unknown-symptom-for-local-search')
    expect(find('troubleshooting-section').querySelector('[role="status"]').textContent).toContain('没有匹配')
    field.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'Escape', isComposing: true }))
    await nextTick()
    expect(field.value).toBe('unknown-symptom-for-local-search')
    find('drawer').querySelector('.drawer__close').click()
    await flushPromises()
    await open()
    expect(find('search').value).toBe('')
    expect(find('tab-quickstart').getAttribute('aria-selected')).toBe('true')
  })

  it('searches concepts, examples and feature notes independently from troubleshooting, and forgets local terms', async () => {
    wrapper = mount(HelpHarness, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    const open = () => wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    const find = id => document.querySelector('[data-testid="help-' + id + '"]')
    await open()
    find('tab-glossary').click()
    await flushPromises()
    const field = find('glossary-search')
    async function search(text) {
      field.value = text
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
    }

    await search('EMBY 8096')
    expect(find('glossary-reverseProxy').open).toBe(true)
    expect(find('glossary-relayChain')).toBeNull()
    expect(find('notes')).toBeNull()
    await search('备份 sqlite')
    expect(find('note-pkiArchive').open).toBe(true)
    expect(find('note-certUpload')).toBeNull()
    expect(find('glossary-reverseProxy')).toBeNull()
    find('tab-troubleshooting').click()
    await nextTick()
    expect(find('search').value).toBe('')
    find('tab-glossary').click()
    await nextTick()
    expect(field.value).toBe('备份 sqlite')
    await search('unknown.help.query')
    expect(find('glossary-section').querySelector('details')).toBeNull()
    expect(find('glossary-section').querySelector('[role="status"]').textContent).toContain('没有匹配')
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(field.value).toBe('')
    expect(document.activeElement).toBe(field)
    expect(find('glossary-relayChain')).toBeTruthy()
    await search('unknown.help.query')
    find('drawer').querySelector('.drawer__close').click()
    await flushPromises()
    await open()
    expect(find('glossary-search').value).toBe('')
    expect(mocks.push).not.toHaveBeenCalled()
    expect(JSON.stringify(localStorage)).not.toContain('unknown.help.query')
  })

  it('focuses the selected tab after using the glossary shortcut and forwards arrow navigation', async () => {
    mocks.routePath = '/agents'
    wrapper = mount(HelpHarness, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    document.querySelector('[data-testid="help-jump-glossary"]').click()
    await flushPromises()
    expect(document.activeElement.id).toBe('help-tab-glossary')
    expect(document.querySelector('[data-testid="help-glossary-localVsRemote"]').open).toBe(true)
    document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'ArrowRight' }))
    await flushPromises()
    expect(document.activeElement.id).toBe('help-tab-troubleshooting')
    expect(document.querySelector('[data-testid="help-guide-offline"]').open).toBe(true)
  })

  it.each([
    ['/services/new', { kind: 'port' }, 'guides/services-port', 'port'],
    ['/services/new', { kind: 'web', template: 'webEmby' }, 'guides/emby-jellyfin', 'dns'],
    ['/agents/host-id', {}, 'guides/agents', 'offline'],
    ['/certs', {}, 'guides/certificates', 'certificate'],
    ['/plugins/marketplace', {}, 'guides/plugins', null],
    ['/settings', {}, 'operations/backup-restore', null]
  ])('links to a localized guide for %s without forwarding private inputs or navigating away', async (path, query, documentPath, issue) => {
    mocks.routePath = path
    mocks.query = { ...query, token: 'private-value' }
    setLocale('en-US', { persist: false })
    wrapper = mount(HelpHarness, {
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })
    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await nextTick()
    const drawer = document.body.querySelector('[data-testid="help-drawer"]')
    const link = drawer.querySelector('[data-testid="help-context-guide"]')
    expect(link.href.endsWith('/en/' + documentPath)).toBe(true)
    expect(link.target).toBe('_blank')
    expect(link.rel).toContain('noreferrer')
    expect(drawer.textContent).not.toContain('private-value')
    expect(drawer.textContent).not.toContain('help.topics.')
    if (issue) {
      const troubleshooting = drawer.querySelector('[data-testid="help-troubleshooting-section"]')
      expect(troubleshooting.querySelector('details[open]')?.dataset.testid).toBe('help-guide-' + issue)
    }
    drawer.querySelector('[data-testid="help-return"]').click()
    await flushPromises()
    expect(mocks.push).not.toHaveBeenCalled()
    expect(mocks.query.token).toBe('private-value')
  })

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

  it('switches between Current Page, Beginner Glossary (5 plain-language cards with CTAs), and Troubleshooting tabs', async () => {
    setLocale('en-US', { persist: false })
    wrapper = mount(HelpHarness, {
      props: { completedSteps: 2 },
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })

    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await nextTick()

    const drawer = document.body.querySelector('[data-testid="help-drawer"]')
    const tabQuick = drawer.querySelector('[data-testid="help-tab-quickstart"]')
    const tabGlossary = drawer.querySelector('[data-testid="help-tab-glossary"]')
    const tabTrouble = drawer.querySelector('[data-testid="help-tab-troubleshooting"]')
    expect(tabQuick.getAttribute('aria-selected')).toBe('true')
    expect(tabGlossary.getAttribute('aria-selected')).toBe('false')

    tabGlossary.click()
    await nextTick()
    expect(tabGlossary.getAttribute('aria-selected')).toBe('true')
    for (const id of ['reverseProxy', 'webVsPort', 'autoHttps', 'localVsRemote', 'relayChain']) {
      expect(drawer.querySelector(`[data-testid="help-glossary-${id}"]`)).toBeTruthy()
      expect(drawer.querySelector(`[data-testid="help-glossary-cta-${id}"]`)).toBeTruthy()
    }

    tabTrouble.click()
    await nextTick()
    expect(tabTrouble.getAttribute('aria-selected')).toBe('true')
    expect(drawer.querySelector('[data-testid="help-guide-port"]')).toBeTruthy()
    expect(collectLeakedChinese(document.body)).toEqual([])
  })

  const NOTES = {
    '/agents': ['agentUpgradeGate'],
    '/notifications': ['alertMute'],
    '/logs': ['logTypes', 'logLimit'],
    '/certs': ['certRenewal', 'certUpload'],
    '/relay-listeners': ['relayAuto', 'relayManual'],
    '/egress-profiles': ['egress'],
    '/pki': ['pkiRotation', 'pkiArchive'],
    '/plugins/repositories': ['pluginPublish', 'pluginAttention', 'pluginRepositories'],
    '/services': []
  }

  it.each(Object.entries(NOTES))('explains %s on the current-page tab and lists every feature note in the glossary', async (path, expected) => {
    mocks.routePath = path
    for (const lang of ['zh-CN', 'en-US']) {
      setLocale(lang, { persist: false })
      wrapper = mount(HelpHarness, { attachTo: document.body, global: { stubs: { RouterLink: RouterLinkStub } } })
      await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
      await nextTick()
      const drawer = document.body.querySelector('[data-testid="help-drawer"]')
      const shown = [...drawer.querySelectorAll('[data-testid^="help-page-note-"]')]
      expect(shown.map((el) => el.dataset.testid.replace('help-page-note-', ''))).toEqual(expected)
      const all = [...drawer.querySelectorAll('[data-testid^="help-note-"]')]
      expect(all.map((el) => el.dataset.testid.replace('help-note-', '')).sort()).toEqual(Object.values(NOTES).flat().sort())
      for (const el of [...shown, ...all]) {
        expect(el.textContent).not.toContain('help.notes.')
        expect(el.textContent).not.toMatch(/\{\w+\}/)
      }
      const limit = drawer.querySelector('[data-testid="help-note-logLimit"]').textContent
      expect(limit).toContain(String(LOG_WINDOW_LIMIT))
      if (lang === 'en-US') expect(collectLeakedChinese(drawer)).toEqual([])
      wrapper.unmount()
      wrapper = null
      document.body.innerHTML = ''
    }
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
