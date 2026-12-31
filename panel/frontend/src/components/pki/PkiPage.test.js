// @vitest-environment jsdom

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { parse as parseSfc } from '@vue/compiler-sfc'
import postcss from 'postcss'
import PkiPage from '../../pages/PkiPage.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'
import baseModalSource from '../base/BaseModal.vue?raw'
import globalSearchSource from '../GlobalSearch.vue?raw'
import indexDocumentSource from '../../../index.html?raw'

const modalUtilitiesSource = readFileSync(resolve('src/styles/utilities.css'), 'utf8')

const accessActor = ref(null)
vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: accessActor })
}))
beforeEach(() => { accessActor.value = null })

const pki = vi.hoisted(() => ({
  overview: vi.fn(),
  authorities: vi.fn(),
  identities: vi.fn(),
  certificates: vi.fn(),
  alerts: vi.fn(),
  events: vi.fn(),
  enrollment: vi.fn(),
  confirmation: vi.fn(),
  revoke: vi.fn(),
  forceRotate: vi.fn(),
  rotateCA: vi.fn(),
  emergencyCA: vi.fn(),
  exportBackup: vi.fn(),
  importBackup: vi.fn(),
  archiveBlob: vi.fn()
}))

const tracked = vi.hoisted(() => ({
  operations: [],
  track: vi.fn(),
  refresh: vi.fn(),
  forget: vi.fn()
}))

const agents = vi.hoisted(() => {
  const { ref } = require('vue')
  return { data: ref([]) }
})

// Names resolve through /agents/options?ids= for the ids rows mention.
vi.mock('../../hooks/useAgentOptions', async () => {
  const { computed, unref } = await import('vue')
  return {
    useAgentOptionsByIds: (ids) => ({
      data: computed(() => {
        const wanted = unref(ids) || []
        return { items: (agents.data.value || []).filter((agent) => wanted.includes(agent.id)) }
      })
    })
  }
})

vi.mock('../../api/pki', () => ({
  PKI_CONFIRMATION_ACTION: {
    revoke: 'revoke',
    forceRotate: 'force_rotate',
    rotateCA: 'ca_rotate',
    emergencyRotateCA: 'emergency_ca_rotate'
  },
  fetchPkiOverview: pki.overview,
  fetchPkiAuthorities: pki.authorities,
  fetchPkiIdentities: pki.identities,
  fetchPkiCertificates: pki.certificates,
  fetchPkiAlerts: pki.alerts,
  fetchPkiEvents: pki.events,
  createPkiEnrollmentToken: pki.enrollment,
  issuePkiConfirmation: pki.confirmation,
  revokePkiIdentity: pki.revoke,
  forceRotatePkiIdentity: pki.forceRotate,
  rotatePkiAuthority: pki.rotateCA,
  emergencyRotatePkiAuthority: pki.emergencyCA,
  exportProtectedPki: pki.exportBackup,
  importProtectedPki: pki.importBackup,
  protectedArchiveBlob: pki.archiveBlob
}))

vi.mock('../../hooks/usePkiOperations', () => ({
  usePkiOperations: () => ({
    operations: ref(tracked.operations),
    errors: computed(() => ({})),
    track: tracked.track,
    refresh: tracked.refresh,
    forget: tracked.forget
  }),
  resetPkiOperationMemory: vi.fn(),
  recordPkiOperation: vi.fn((operation) => {
    tracked.operations = [operation, ...tracked.operations]
    return operation
  })
}))

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div />' } },
      { path: '/certs', name: 'certs', component: { template: '<div />' } },
      { path: '/pki', name: 'pki', component: { template: '<div />' } },
    ],
  })
}

const mounted = []
afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  document.body.innerHTML = ''
})

async function mountPage(path = '/pki') {
  const router = createTestRouter()
  await router.push(path)
  await router.isReady()
  document.body.innerHTML = '<div id="app"></div>'
  const wrapper = mount(PkiPage, {
    attachTo: document.getElementById('app'),
    global: {
      plugins: [router],
      stubs: {
        PkiAutomaticMigration: { template: '<div />', methods: { refresh: vi.fn() } }
      }
    }
  })
  mounted.push(wrapper)
  return wrapper
}

async function selectSection(wrapper, id) {
  await wrapper.get('[data-test="pki-tab-' + id + '"]').trigger('click')
  await flushPromises()
  expect(wrapper.get('[role="tab"][aria-selected="true"]').attributes('data-test')).toBe('pki-tab-' + id)
}

async function openIdentityAction(wrapper, action) {
  await wrapper.get('[data-test="identity-details"]').trigger('click')
  await flushPromises()
  findInPage('[data-test="identity-' + action + '"]').click()
  await flushPromises()
}

function buttonByText(wrapper, label) {
  // Prefer page-level buttons (including teleported BaseModal footer buttons).
  const fromDoc = Array.from(document.body.querySelectorAll('button')).find(button => button.textContent.includes(label))
  if (fromDoc) return {
    exists: () => true,
    attributes: (name) => fromDoc.getAttribute(name) ?? (name in fromDoc ? String(fromDoc[name]) : undefined),
    text: () => fromDoc.textContent || '',
    async trigger(eventName) {
      fromDoc.dispatchEvent(new MouseEvent(eventName, { bubbles: true, cancelable: true }))
    },
    element: fromDoc,
  }
  return wrapper.findAll('button').find(button => button.text().includes(label))
}

function findInPage(selector) {
  // BaseModal teleports to <body>; query the live document after attachTo.
  return document.body.querySelector(selector)
}

function setInputValue(selector, value) {
  const el = findInPage(selector)
  if (!el) throw new Error(`Missing element: ${selector}`)
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
}

function stylesFromSfc(source, filename) {
  const { descriptor } = parseSfc(source, { filename })
  return postcss.parse(descriptor.styles.map(style => style.content).join('\n'))
}

function declarationsFor(root, selector, property, mediaQuery) {
  const values = []
  root.walkRules((rule) => {
    const selectors = rule.selector.split(',').map(value => value.trim())
    if (!selectors.includes(selector)) return
    if (mediaQuery && (rule.parent.type !== 'atrule' || rule.parent.params !== mediaQuery)) return
    rule.walkDecls(property, declaration => values.push(declaration.value))
  })
  return values
}

describe('PkiPage behavior boundary', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    tracked.operations = []
    pki.overview.mockResolvedValue({
      pki_domain_id: 'domain-1',
      pki_epoch: 4,
      security_revision: 11,
      upgrade_state: 'tunnel_mtls_only',
      runtime_status: 'healthy',
      identity_count: 1,
      certificate_count: 1
    })
    pki.authorities.mockResolvedValue([{
      id: 'ca-2', generation: 2, status: 'active', fingerprint_sha256: 'ca-fingerprint', not_after: '2036-01-01T00:00:00Z'
    }])
    pki.identities.mockResolvedValue([{
      id: 'identity-1', kind: 'agent', agent_id: 'agent-1', state: 'active', current_certificate_id: 'cert-1', rotation_phase: 'idle'
    }])
    pki.certificates.mockResolvedValue([{
      id: 'cert-1', identity_id: 'identity-1', purpose: 'client_auth', ca_generation: 2,
      serial_hex: '01ab', public_key_fingerprint_sha256: 'cert-fingerprint', status: 'active',
      not_before: '2026-08-01T00:00:00Z', not_after: '2026-11-01T00:00:00Z', next_action: 'renew at one-third lifetime'
    }])
    pki.alerts.mockResolvedValue([])
    pki.events.mockResolvedValue([])
    agents.data.value = [
      { id: 'agent-1', name: '香港边缘节点' },
      { id: 'agent-2', name: '东京备用节点' },
      { id: 'local', name: '本机 Agent', is_local: true }
    ]
    pki.enrollment.mockResolvedValue({ token: 'one-time-secret', scope: 'new_agent', expires_at: '2026-08-03T02:00:00Z' })
    pki.confirmation.mockResolvedValue({ nonce: 'nonce-1', action: 'revoke', target_id: 'identity-1' })
    pki.revoke.mockResolvedValue({ id: 'op-revoke', state: 'accepted', kind: 'revoke' })
  })

  it('keeps resource writers out of the PKI deep link, discards revoked identities and ignores a late confirmation', async () => {
    accessActor.value = { permissions: ['resource.read', 'resource.write'] }
    const wrapper = await mountPage()
    await flushPromises()
    expect(pki.overview).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('已无法访问')
    accessActor.value = { permissions: ['resource.read', 'system.admin'] }
    await flushPromises()
    expect(wrapper.text()).toContain('香港边缘节点')
    await openIdentityAction(wrapper, 'revoke')
    expect(document.body.querySelector('[data-test="action-reason"]')).toBeTruthy()
    let releaseNonce
    pki.confirmation.mockReturnValueOnce(new Promise(resolve => { releaseNonce = resolve }))
    setInputValue('[data-test="action-reason"]', 'retire node')
    setInputValue('[data-test="action-confirmation"]', 'identity-1')
    await flushPromises()
    findInPage('[data-test="action-submit"]').click()
    await flushPromises()
    expect(pki.confirmation).toHaveBeenCalledOnce()
    accessActor.value = { permissions: ['resource.read'] }
    await flushPromises()
    releaseNonce({ nonce: 'late-response' })
    await flushPromises()
    expect(document.body.querySelector('[data-test="action-reason"]')).toBeNull()
    expect(document.body.textContent).not.toContain('香港边缘节点')
    expect(pki.revoke).not.toHaveBeenCalled()
  })

  it('withdraws the PKI snapshot on a denied refresh even if preview data is requested', async () => {
    const wrapper = await mountPage('/pki?preview=1')
    await flushPromises()
    expect(wrapper.text()).toContain('香港边缘节点')
    pki.overview.mockRejectedValueOnce({ response: { status: 403 } })
    await wrapper.get('.page-header button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('已无法访问')
    expect(wrapper.find('[data-test="identity-row"]').exists()).toBe(false)
  })

  it('displays SkeletonList during initial load instead of flashing zeroed metrics', async () => {
    let resolveOverview
    pki.overview.mockReturnValue(new Promise(resolve => { resolveOverview = resolve }))

    const wrapper = await mountPage()
    await flushPromises()

    expect(wrapper.find('[data-test="pki-loading-skeleton"]').exists()).toBe(true)
    expect(wrapper.find('.pki-overview').exists()).toBe(false)
    expect(wrapper.find('[data-test="identity-row"]').exists()).toBe(false)

    resolveOverview({
      pki_domain_id: 'domain-1',
      pki_epoch: 4,
      security_revision: 11,
      upgrade_state: 'tunnel_mtls_only',
      runtime_status: 'healthy',
      identity_count: 1,
      certificate_count: 1
    })
    await flushPromises()

    expect(wrapper.find('[data-test="pki-loading-skeleton"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('香港边缘节点')
  })

  it('surfaces the load error with retry instead of mock data when reads fail', async () => {
    pki.overview.mockRejectedValue(new Error('pki api unavailable'))
    const wrapper = await mountPage()
    await flushPromises()

    const errorState = wrapper.find('[data-test="pki-error-state"]')
    expect(errorState.exists()).toBe(true)
    expect(errorState.attributes('role')).toBe('alert')
    expect(errorState.text()).toContain('内部 PKI 数据暂时不可用')
    expect(errorState.text()).toContain('pki api unavailable')
    // Mock preview identities must not leak into a real failure view.
    expect(wrapper.text()).not.toContain('identity-agent-edge-1')
    expect(wrapper.find('[data-test="identity-row"]').exists()).toBe(false)

    pki.overview.mockResolvedValue({
      pki_domain_id: 'domain-1',
      pki_epoch: 4,
      security_revision: 11,
      upgrade_state: 'tunnel_mtls_only',
      runtime_status: 'healthy',
      identity_count: 1,
      certificate_count: 1
    })
    await errorState.get('button').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="pki-error-state"]').exists()).toBe(false)
    // Real identities are back (rendered through the shared agent names).
    expect(wrapper.text()).toContain('香港边缘节点')
  })

  it('retries a failed alert or authority request without reloading valid identity data', async () => {
    pki.alerts.mockRejectedValueOnce(new Error('alerts unavailable')).mockResolvedValue([{
      id: 'alert-later', kind: 'renewal_due', level: 'warning', object_type: 'identity', object_id: 'identity-1'
    }])
    pki.authorities.mockRejectedValueOnce(new Error('roots unavailable'))
    const wrapper = await mountPage()
    await flushPromises()
    expect(wrapper.find('[data-test="pki-error-state"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="identity-row"]').text()).toContain('香港边缘节点')
    await wrapper.get('[data-test="pki-alert-error"] button').trigger('click')
    await flushPromises()
    expect(pki.alerts).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-test="alert-row"]').text()).toContain('即将续签')
    await selectSection(wrapper, 'trust')
    expect(wrapper.find('[data-test="root-rotate"]').exists()).toBe(false)
    await wrapper.get('[data-test="pki-root-error"] button').trigger('click')
    await flushPromises()
    expect(pki.authorities).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-test="authority-row"]').text()).toContain('第 2 代')
    expect(pki.certificates).toHaveBeenCalledTimes(1)
    expect(pki.identities).toHaveBeenCalledTimes(1)
  })

  it('keeps mounted dialogs inside the mobile viewport and safe area', async () => {
    const wrapper = await mountPage()
    await flushPromises()
    await openIdentityAction(wrapper, 'revoke')
    await flushPromises()

    const dialog = findInPage('[data-test="action-dialog"] [role="dialog"]')
    expect(dialog).toBeTruthy()
    expect(dialog.classList.contains('modal')).toBe(true)

    const viewport = new DOMParser()
      .parseFromString(indexDocumentSource, 'text/html')
      .querySelector('meta[name="viewport"]')
    const viewportDirectives = viewport.content.split(',').map(value => value.trim())
    expect(viewportDirectives).toContain('viewport-fit=cover')

    const modalStyles = stylesFromSfc(baseModalSource, 'BaseModal.vue')
    expect(declarationsFor(modalStyles, '.modal', 'max-height', '(max-width: 640px)')).toEqual([
      'calc(100vh - var(--space-8))',
      'calc(100dvh - var(--space-8))'
    ])
    expect(declarationsFor(modalStyles, '.modal-backdrop', 'padding-bottom', '(max-width: 640px)'))
      .toEqual(['max(var(--space-4), env(safe-area-inset-bottom, 0px))'])
    expect(declarationsFor(modalStyles, '.modal', 'max-height', '(max-width: 375px) and (max-height: 812px)'))
      .toEqual(['100vh', '100dvh'])

    const sharedModalStyles = postcss.parse(modalUtilitiesSource)
    expect(declarationsFor(sharedModalStyles, '.modal', 'max-height')).toEqual([
      'min(90vh, 920px)',
      'min(90dvh, 920px)',
      'calc(100dvh - 5.5rem - env(safe-area-inset-bottom, 0px))'
    ])
    expect(declarationsFor(sharedModalStyles, '.modal-overlay', 'padding-bottom'))
      .toContain('max(clamp(0.75rem, 2vw, 1.5rem), env(safe-area-inset-bottom, 0px))')

    // Policy forms mount through BaseModal, whose mobile viewport contract is
    // asserted above, so pages no longer ship local modal CSS.
    const overlayContracts = [
      [globalSearchSource, 'GlobalSearch.vue', '.global-search-panel', undefined, ['80vh', '80dvh']]
    ]
    for (const [source, filename, selector, mediaQuery, expected] of overlayContracts) {
      expect(declarationsFor(stylesFromSfc(source, filename), selector, 'max-height', mediaQuery), filename)
        .toEqual(expected)
    }
  })

  it('renders the PKI boundary, lifecycle fields, and shared owner labels', async () => {
    pki.identities.mockResolvedValue([
      {
        id: 'identity-1', kind: 'agent', agent_id: 'agent-1', state: 'active', current_certificate_id: 'cert-1', rotation_phase: 'idle'
      },
      {
        id: 'identity-local', kind: 'agent', agent_id: 'local', state: 'active', current_certificate_id: 'cert-local', rotation_phase: 'idle'
      }
    ])
    pki.certificates.mockResolvedValue([
      {
        id: 'cert-1', identity_id: 'identity-1', purpose: 'client_auth', ca_generation: 2,
        serial_hex: '01ab', public_key_fingerprint_sha256: 'cert-fingerprint', status: 'active',
        not_before: '2026-08-01T00:00:00Z', not_after: '2026-11-01T00:00:00Z', next_action: 'renew at one-third lifetime'
      },
      {
        id: 'cert-local', identity_id: 'identity-local', purpose: 'client_auth', ca_generation: 2,
        serial_hex: '0a0a', public_key_fingerprint_sha256: 'local-fingerprint', status: 'active',
        not_before: '2026-08-01T00:00:00Z', not_after: '2026-11-01T00:00:00Z'
      }
    ])
    pki.alerts.mockResolvedValue([{
      id: 'alert-1', level: 'warning', kind: 'renewal_due', object_type: 'identity', object_id: 'identity-1',
      reason: 'certificate nearing one-third lifetime', last_seen: '2026-08-03T01:00:00Z'
    }])
    pki.events.mockResolvedValue([{
      id: 'event-1', type: 'rotate', object_type: 'identity', object_id: 'identity-1', result: 'success',
      source: 'panel', occurred_at: '2026-08-03T01:05:00Z', reason: 'scheduled renew'
    }])

    const wrapper = await mountPage()
    await flushPromises()

    // Explanations are in the help drawer; the header links directly to public certificates without a duplicate More menu.
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="pki-health"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="cert-center-menu"]').exists()).toBe(false)
    await wrapper.get('[data-testid="cert-center-switch"]').trigger('click')
    await flushPromises()
    expect(wrapper.vm.$router.currentRoute.value.path).toBe('/certs')
    expect(wrapper.text()).toContain('内部 PKI')
    expect(wrapper.text()).toContain('香港边缘节点')
    expect(wrapper.text()).toContain('本机 Agent')
    expect(wrapper.find('[data-test="identity-row"]').text()).toContain('客户端认证')
    expect(wrapper.find('[data-test="identity-row"]').text()).not.toContain('identity-1')
    expect(wrapper.find('[data-test="identity-row"] .identity-owner-id').text()).toBe('agent-1')
    expect(wrapper.text()).toContain('即将续签')

    await wrapper.find('[data-test="identity-row"]').trigger('click')
    await flushPromises()
    const inspect = findInPage('[data-test="identity-inspect"]')
    expect(inspect?.textContent).toContain('到期前自动续签')
    expect(inspect?.textContent).toContain('client_auth')
    expect(inspect?.textContent).toContain('第 2 代')
    expect(inspect?.textContent).not.toContain('CA generation')
    expect(inspect?.textContent).toContain('01ab')
    expect(inspect?.textContent).toContain('cert-fingerprint')
    expect(inspect?.textContent).toContain('renew at one-third lifetime')
  })

  it.each([
    [{ pki_domain_id: 'domain-1', runtime_status: 'degraded' }, 'warning', '降级'],
    [{ pki_domain_id: 'domain-1', runtime_status: 'unavailable' }, 'danger', '不可用'],
    [{ pki_domain_id: 'domain-1' }, 'neutral', '未知'],
    [{}, 'warning', '尚未初始化']
  ])('shows the health badge only when something is wrong: %o', async (overview, tone, label) => {
    pki.overview.mockResolvedValue(overview)
    const wrapper = await mountPage()
    await flushPromises()
    const badge = wrapper.get('[data-test="pki-health"]')
    expect(badge.text()).toBe(label)
    expect(badge.attributes('data-status')).toBe(tone)
  })

  it('opens the identity details modal from a keyboard-focusable Details button', async () => {
    pki.identities.mockResolvedValue([{
      id: 'identity-1', kind: 'agent', agent_id: 'agent-1', state: 'active', current_certificate_id: 'cert-1', rotation_phase: 'idle'
    }])
    pki.certificates.mockResolvedValue([{
      id: 'cert-1', identity_id: 'identity-1', purpose: 'client_auth', ca_generation: 3,
      serial_hex: '01ab', public_key_fingerprint_sha256: 'cert-fingerprint', status: 'active',
      not_before: '2026-08-01T00:00:00Z', not_after: '2026-11-01T00:00:00Z', next_action: 'renew later'
    }])

    const wrapper = await mountPage()
    await flushPromises()

    const details = wrapper.get('[data-test="identity-row"] [data-test="identity-details"]')
    const el = details.element
    // A native, enabled <button> outside any tabindex=-1 is in the tab order and
    // activates on Enter/Space.
    expect(el.tagName).toBe('BUTTON')
    expect(el.disabled).toBe(false)
    expect(el.getAttribute('tabindex')).not.toBe('-1')
    expect(el.getAttribute('aria-label')).toContain('香港边缘节点')
    el.focus()
    expect(document.activeElement).toBe(el)
    expect(findInPage('[data-test="identity-inspect"]')).toBeNull()

    // Browsers turn Enter on a focused button into a click; jsdom does not, so
    // dispatch the keydown followed by the activation click it produces.
    await details.trigger('keydown', { key: 'Enter' })
    await details.trigger('click')
    await flushPromises()

    const inspect = findInPage('[data-test="identity-inspect"]')
    expect(inspect).not.toBeNull()
    expect(inspect.textContent).toContain('第 3 代')
    expect(inspect.textContent).toContain('cert-fingerprint')
    // The Details button opens the modal only; it does not rotate or revoke.
    expect(pki.confirmation).not.toHaveBeenCalled()
    expect(pki.forceRotate).not.toHaveBeenCalled()
    expect(pki.revoke).not.toHaveBeenCalled()
  })

  it('counts affected identities once, searches formatted fingerprints, and never substitutes an old certificate for a missing current one', async () => {
    pki.identities.mockResolvedValue([
      { id: 'id-a', state: 'active', agent_id: 'agent-1', current_certificate_id: 'cert-a', rotation_phase: 'renewing' },
      { id: 'id-b', state: 'active', agent_id: 'agent-2', current_certificate_id: 'missing' },
      { id: 'id-c', state: 'active', agent_id: 'local', current_certificate_id: 'cert-c' }
    ])
    pki.certificates.mockResolvedValue([
      { id: 'cert-a', identity_id: 'id-a', status: 'active', public_key_fingerprint_sha256: '01abcc44', not_after: '2099-01-01T00:00:00Z' },
      { id: 'old', identity_id: 'id-b', status: 'active', public_key_fingerprint_sha256: 'retired-fingerprint' },
      { id: 'cert-c', identity_id: 'id-c', status: 'active', not_after: '2099-01-02T00:00:00Z' }
    ])
    pki.alerts.mockResolvedValue([
      { id: 'a', level: 'warning', kind: 'renewal_due', object_type: 'identity', object_id: 'id-a' },
      { id: 'b', level: 'warning', kind: 'renewal_due', object_type: 'certificate', object_id: 'cert-a' }
    ])
    const wrapper = await mountPage()
    await flushPromises()
    const rows = () => wrapper.findAll('[data-test="identity-row"]')
    expect(rows()).toHaveLength(3)
    await wrapper.get('[data-test="pki-alert-toggle"]').trigger('click')
    expect(wrapper.get('[data-test="pki-alert-toggle"]').attributes('aria-expanded')).toBe('false')
    await wrapper.get('[data-test="identity-filter-attention"]').trigger('click')
    expect(rows()).toHaveLength(2)
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('01:AB:cc:44')
    expect(rows()).toHaveLength(1)
    expect(rows()[0].text()).toContain('香港边缘节点')
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('东京')
    await rows()[0].get('[data-test="identity-details"]').trigger('click')
    await flushPromises()
    expect(findInPage('[data-test="identity-inspect"]').textContent).not.toContain('retired-fingerprint')
    expect(findInPage('[data-test="identity-force-rotate"]').disabled).toBe(true)
    expect(pki.identities).toHaveBeenCalledTimes(1)
  })

  it('opens the exact identity from an alert outside the search and loads history only on demand', async () => {
    pki.alerts.mockResolvedValue([{
      id: 'a', object_type: 'identity', object_id: 'identity-1', level: 'critical', kind: 'renewal_due'
    }])
    pki.events.mockResolvedValue([{
      id: 'ev-1', type: 'rotate', object_id: 'identity-1', object_type: 'identity', result: 'success', source: 'panel'
    }])
    const wrapper = await mountPage('/pki?tab=invalid&origin=example')
    await flushPromises()
    expect(pki.events).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('no matching owner')
    expect(wrapper.find('[data-test="identity-row"]').exists()).toBe(false)
    await wrapper.get('[data-test="alert-target"]').trigger('click')
    await flushPromises()
    expect(findInPage('[data-test="identity-inspect"]').textContent).toContain('identity-1')
    findInPage('[data-test="identity-history"]').click()
    await flushPromises()
    expect(pki.events).toHaveBeenCalledWith(expect.objectContaining({ identity_id: 'identity-1' }))
    expect(wrapper.vm.$route.query).toMatchObject({ tab: 'audit', origin: 'example' })
    expect(wrapper.get('[data-test="event-row"]').text()).toContain('香港边缘节点')
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('香港')
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(1)
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('东京')
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(0)
    expect(pki.events).toHaveBeenCalledTimes(1)
    await selectSection(wrapper, 'identities')
    expect(wrapper.get('[data-testid="filter-toolbar-search"]').element.value).toBe('no matching owner')
    expect(findInPage('[data-test="identity-inspect"]')).toBeNull()
  })

  it('isolates audit failures from the identity list and ignores a stale response after a filter change', async () => {
    let resolveStale
    pki.events.mockRejectedValueOnce(new Error('audit not available'))
      .mockImplementationOnce(() => new Promise(resolve => { resolveStale = resolve }))
      .mockResolvedValueOnce([{ id: 'current', type: 'rotate', object_id: 'identity-1', result: 'success' }])
    const wrapper = await mountPage('/pki?tab=audit')
    await flushPromises()
    expect(wrapper.find('[data-test="pki-error-state"]').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('audit not available')
    await selectSection(wrapper, 'identities')
    expect(wrapper.get('[data-test="identity-row"]').text()).toContain('香港边缘节点')
    await selectSection(wrapper, 'audit')
    await selectSection(wrapper, 'identities')
    await wrapper.get('[data-test="identity-details"]').trigger('click')
    await flushPromises()
    findInPage('[data-test="identity-history"]').click()
    await flushPromises()
    expect(wrapper.get('[data-test="event-row"]').text()).toContain('current')
    resolveStale([{ id: 'stale', type: 'enrollment' }])
    await flushPromises()
    expect(wrapper.get('[data-test="event-row"]').text()).toContain('current')
    expect(wrapper.text()).not.toContain('stale')
  })

  it('narrows audit failures locally and follows an event back to its identity', async () => {
    pki.events.mockResolvedValue([
      { id: 'ev-pass', type: 'rotate', object_type: 'identity', object_id: 'identity-1', result: 'success' },
      { id: 'ev-bad', type: 'rotate', object_type: 'identity', object_id: 'identity-1', result: 'rejected' }
    ])
    const wrapper = await mountPage('/pki?tab=audit')
    await flushPromises()
    await wrapper.get('[data-test="event-failures"]').trigger('click')
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(1)
    expect(wrapper.get('[data-test="event-row"]').text()).toContain('ev-bad')
    expect(pki.events).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-test="event-open-identity"]').trigger('click')
    await flushPromises()
    expect(findInPage('[data-test="identity-inspect"]').textContent).toContain('identity-1')
    findInPage('[data-test="identity-history"]').click()
    await flushPromises()
    expect(wrapper.get('[data-test="event-failures"]').attributes('aria-pressed')).toBe('false')
    expect(pki.events).toHaveBeenLastCalledWith(expect.objectContaining({ identity_id: 'identity-1' }))
  })

  it('shows a failed action returned in an accepted response and does not resubmit on mismatched text', async () => {
    pki.revoke.mockResolvedValue({ id: 'failed-op', state: 'failed', last_error: 'operation stopped' })
    const wrapper = await mountPage()
    await flushPromises()
    await openIdentityAction(wrapper, 'revoke')
    setInputValue('[data-test="action-reason"]', 'maintenance')
    setInputValue('[data-test="action-confirmation"]', 'wrong')
    findInPage('[data-test="action-confirmation"]').dispatchEvent(new Event('blur'))
    await flushPromises()
    expect(findInPage('#pki-confirm-error')).toBeTruthy()
    expect(pki.confirmation).not.toHaveBeenCalled()
    setInputValue('[data-test="action-confirmation"]', 'identity-1')
    await flushPromises()
    findInPage('[data-test="action-submit"]').click()
    await flushPromises()
    expect(findInPage('[data-test="pki-action-error"]').textContent).toContain('operation stopped')
    expect(findInPage('[data-test="action-reason"]').value).toBe('maintenance')
    expect(tracked.track).toHaveBeenCalledWith(expect.objectContaining({ id: 'failed-op' }))
    expect(pki.revoke).toHaveBeenCalledTimes(1)
  })

  it('sorts status-sensitive resources and limits every non-CA list to five rows per page', async () => {
    pki.authorities.mockResolvedValue(Array.from({ length: 7 }, (_, index) => {
      const generation = index + 1
      return {
        id: `ca-${generation}`,
        generation,
        status: generation === 7 ? 'active' : 'revoked',
        fingerprint_sha256: `ca-${generation}-fingerprint`,
        not_before: generation === 6 ? '2026-07-01T00:00:00Z' : `2026-08-0${generation}T00:00:00Z`,
        not_after: generation === 6 ? '2036-07-01T00:00:00Z' : `2036-08-0${generation}T00:00:00Z`
      }
    }))
    pki.identities.mockResolvedValue(Array.from({ length: 7 }, (_, index) => {
      const number = index + 1
      return {
        id: `identity-${number}`,
        kind: 'agent',
        agent_id: `agent-${number}`,
        state: number === 7 ? 'active' : 'revoked',
        current_certificate_id: `cert-${number}`,
        revoked_at: number === 7 ? null : `2026-08-0${number}T01:00:00Z`
      }
    }))
    pki.certificates.mockResolvedValue(Array.from({ length: 7 }, (_, index) => {
      const number = index + 1
      return {
        id: `cert-${number}`,
        identity_id: `identity-${number}`,
        purpose: 'client_auth',
        ca_generation: number,
        serial_hex: `0${number}`,
        status: number === 7 ? 'active' : 'revoked',
        not_before: `2026-08-0${number}T00:00:00Z`,
        not_after: `2026-11-0${number}T00:00:00Z`
      }
    }))
    pki.alerts.mockResolvedValue(Array.from({ length: 7 }, (_, index) => {
      const number = index + 1
      return {
        id: `alert-${number}`,
        kind: `alert-${number}`,
        object_type: 'certificate',
        object_id: `cert-${number}`,
        level: number === 7 ? 'critical' : 'warning',
        reason: `reason-${number}`,
        last_seen: `2026-08-0${number}T02:00:00Z`
      }
    }))
    pki.events.mockResolvedValue(Array.from({ length: 7 }, (_, index) => {
      const number = index + 1
      return {
        id: `event-${number}`,
        type: `event-${number}`,
        object_type: 'certificate',
        object_id: `cert-${number}`,
        result: 'success',
        source: 'panel',
        occurred_at: `2026-08-0${number}T03:00:00Z`
      }
    }))
    tracked.operations = Array.from({ length: 7 }, (_, index) => {
      const number = index + 1
      return {
        id: `operation-${number}`,
        kind: 'ca_rotate',
        state: number === 7 ? 'failed' : 'succeeded',
        terminal: true,
        updated_at: `2026-08-0${number}T04:00:00Z`
      }
    })

    const wrapper = await mountPage()
    await flushPromises()

    await selectSection(wrapper, 'trust')
    expect(wrapper.findAll('[data-test="authority-row"]')).toHaveLength(5)
    expect(wrapper.findAll('[data-test="authority-row"]')[0].text()).toContain('第 7 代')
    expect(wrapper.findAll('[data-test="authority-row"]')[1].text()).toContain('第 5 代')
    expect(wrapper.text()).not.toContain('第 1 代')
    expect(wrapper.text()).not.toContain('第 6 代')

    await selectSection(wrapper, 'identities')
    expect(wrapper.findAll('[data-test="identity-row"]')).toHaveLength(5)
    expect(wrapper.findAll('[data-test="identity-row"]')[0].text()).toContain('agent-7')
    expect(wrapper.findAll('[data-test="identity-row"]')[0].text()).not.toContain('identity-7')
    expect(wrapper.findAll('[data-test="alert-row"]')).toHaveLength(5)
    expect(wrapper.findAll('[data-test="alert-row"]')[0].text()).toContain('alert-7')
    expect(wrapper.findAll('[data-test="operation-row"]')).toHaveLength(5)
    expect(wrapper.findAll('[data-test="operation-row"]')[0].text()).toContain('已失败')

    await wrapper.find('[data-test="identity-pagination"]').get('button[aria-label="下一页"]').trigger('click')
    expect(wrapper.findAll('[data-test="identity-row"]')).toHaveLength(2)
    await wrapper.find('[data-test="alert-pagination"]').get('button[aria-label="下一页"]').trigger('click')
    expect(wrapper.findAll('[data-test="alert-row"]')).toHaveLength(2)
    await wrapper.find('[data-test="operation-pagination"]').get('button[aria-label="下一页"]').trigger('click')
    expect(wrapper.findAll('[data-test="operation-row"]')).toHaveLength(2)

    await selectSection(wrapper, 'audit')
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(5)
    expect(wrapper.findAll('[data-test="event-row"]')[0].text()).toContain('event-7')
    await wrapper.find('[data-test="event-pagination"]').get('button[aria-label="下一页"]').trigger('click')
    expect(wrapper.findAll('[data-test="event-row"]')).toHaveLength(2)
  })

  it('disables invalid identity actions and explains automatic migration activation', async () => {
    pki.identities.mockResolvedValue([{
      id: 'identity-revoked', kind: 'agent', agent_id: 'agent-1', state: 'revoked', current_certificate_id: 'cert-revoked'
    }])
    pki.certificates.mockResolvedValue([{
      id: 'cert-revoked', identity_id: 'identity-revoked', purpose: 'client_auth', ca_generation: 1,
      status: 'revoked', revoked_at: '2026-08-05T00:00:00Z'
    }])

    const wrapper = await mountPage()
    await flushPromises()

    await wrapper.get('[data-test="identity-details"]').trigger('click')
    await flushPromises()
    expect(findInPage('[data-test="identity-force-rotate"]').disabled).toBe(true)
    expect(findInPage('[data-test="identity-revoke"]').disabled).toBe(true)
    expect(buttonByText(wrapper, '迁移激活')).toBeUndefined()

    pki.identities.mockResolvedValue([{
      id: 'identity-enrollment-required', kind: 'agent', agent_id: 'agent-2', state: 'enrollment_required'
    }])
    pki.certificates.mockResolvedValue([])
    const enrollmentWrapper = await mountPage()
    await flushPromises()

    await enrollmentWrapper.get('[data-test="identity-details"]').trigger('click')
    await flushPromises()
    expect(findInPage('[data-test="identity-force-rotate"]').disabled).toBe(true)
    expect(findInPage('[data-test="identity-revoke"]').disabled).toBe(false)

    pki.overview.mockResolvedValue({
      pki_domain_id: 'domain-1',
      pki_epoch: 4,
      security_revision: 11,
      upgrade_state: 'migration_required',
      runtime_status: 'healthy'
    })
    const migrationWrapper = await mountPage()
    await flushPromises()
    expect(buttonByText(migrationWrapper, '迁移激活')).toBeUndefined()
    expect(migrationWrapper.find('[data-test="automatic-activation-notice"]').text()).toContain('就绪后自动激活')
  })

  it('obtains a target-bound nonce before submitting revoke', async () => {
    const wrapper = await mountPage()
    await flushPromises()

    await openIdentityAction(wrapper, 'revoke')
    await flushPromises()
    setInputValue('[data-test="action-reason"]', 'certificate compromised')
    setInputValue('[data-test="action-confirmation"]', 'identity-1')
    findInPage('[data-test="action-dialog"] form')?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(pki.confirmation).toHaveBeenCalledWith('revoke', 'identity-1')
    expect(pki.revoke).toHaveBeenCalledWith('identity-1', {
      reason: 'certificate compromised',
      confirmationNonce: 'nonce-1'
    })
    expect(pki.confirmation.mock.invocationCallOrder[0]).toBeLessThan(pki.revoke.mock.invocationCallOrder[0])
    expect(tracked.track).toHaveBeenCalledWith(expect.objectContaining({ id: 'op-revoke' }))
  })

  it('obtains an identity-bound nonce before forcing endpoint rotation', async () => {
    pki.forceRotate.mockResolvedValue({ id: 'op-force-rotate', state: 'accepted', kind: 'force_rotate' })
    const wrapper = await mountPage()
    await flushPromises()

    await openIdentityAction(wrapper, 'force-rotate')
    await flushPromises()
    const target = findInPage('[data-test="pki-impact-scope"]')
    expect(target.textContent).toContain('agent-1')
    expect(target.textContent).not.toContain('agent-2')
    setInputValue('[data-test="action-reason"]', 'renew endpoint credential now')
    setInputValue('[data-test="action-confirmation"]', 'identity-1')
    findInPage('[data-test="action-dialog"] form')?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(pki.confirmation).toHaveBeenCalledWith('force_rotate', 'identity-1')
    expect(pki.forceRotate).toHaveBeenCalledWith('identity-1', {
      reason: 'renew endpoint credential now',
      confirmationNonce: 'nonce-1'
    })
    expect(pki.confirmation.mock.invocationCallOrder[0]).toBeLessThan(pki.forceRotate.mock.invocationCallOrder[0])
  })

  it('obtains a domain-bound nonce before normal CA rotation', async () => {
    pki.rotateCA.mockResolvedValue({ id: 'op-ca-rotate', state: 'accepted', kind: 'ca_rotate' })
    const wrapper = await mountPage()
    await flushPromises()

    await selectSection(wrapper, 'trust')
    await buttonByText(wrapper, '日常 CA 轮转').trigger('click')
    await flushPromises()
    expect(findInPage('[data-test="pki-impact-scope"]').textContent).toContain('香港边缘节点')
    setInputValue('[data-test="action-reason"]', 'scheduled authority maintenance')
    setInputValue('[data-test="action-confirmation"]', 'ROTATE CA')
    findInPage('[data-test="action-dialog"] form')?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(pki.confirmation).toHaveBeenCalledWith('ca_rotate', 'domain')
    expect(pki.rotateCA).toHaveBeenCalledWith({
      reason: 'scheduled authority maintenance',
      confirmationNonce: 'nonce-1'
    })
    expect(pki.confirmation.mock.invocationCallOrder[0]).toBeLessThan(pki.rotateCA.mock.invocationCallOrder[0])
  })

  it('does not request a nonce or mutation when a high-risk dialog is cancelled', async () => {
    const wrapper = await mountPage()
    await flushPromises()

    await selectSection(wrapper, 'trust')
    await buttonByText(wrapper, '紧急 CA 轮转').trigger('click')
    await flushPromises()
    const cancel = Array.from(document.body.querySelectorAll('button')).find(btn => btn.textContent.includes('取消'))
    cancel?.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(pki.confirmation).not.toHaveBeenCalled()
    expect(pki.emergencyCA).not.toHaveBeenCalled()
  })

  it('enforces a non-empty reason with inline FieldError and disabled submit state', async () => {
    const wrapper = await mountPage()
    await flushPromises()

    await openIdentityAction(wrapper, 'revoke')
    await flushPromises()

    const submitButton = findInPage('[data-test="action-submit"]')
    const reasonInput = findInPage('[data-test="action-reason"]')
    expect(submitButton?.disabled).toBe(true)

    setInputValue('[data-test="action-confirmation"]', 'identity-1')
    await flushPromises()
    expect(submitButton?.disabled).toBe(true)

    setInputValue('[data-test="action-reason"]', '   ')
    await flushPromises()
    expect(submitButton?.disabled).toBe(true)

    findInPage('[data-test="action-dialog"] form')?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    const reasonError = findInPage('[data-test="action-reason-error"]')
    expect(reasonError).toBeTruthy()
    expect(reasonError?.getAttribute('role')).toBe('alert')
    expect(reasonError?.textContent).toContain('请填写操作原因')
    expect(reasonInput?.getAttribute('aria-invalid')).toBe('true')
    expect(reasonInput?.getAttribute('aria-describedby')).toBe('pki-action-reason-error')
    expect(pki.confirmation).not.toHaveBeenCalled()
    expect(pki.revoke).not.toHaveBeenCalled()

    setInputValue('[data-test="action-reason"]', 'key leaked')
    await flushPromises()
    expect(findInPage('[data-test="action-reason-error"]')).toBeFalsy()
    expect(submitButton?.disabled).toBe(false)
  })

  it('locks a submitted high-risk action and uses its original reason after a delayed nonce', async () => {
    let resolveConfirmation
    pki.confirmation.mockReturnValue(new Promise(resolve => { resolveConfirmation = resolve }))
    const wrapper = await mountPage()
    await flushPromises()

    await openIdentityAction(wrapper, 'revoke')
    await flushPromises()
    const dialog = findInPage('[data-test="action-dialog"]')
    const reason = findInPage('[data-test="action-reason"]')
    const confirmation = findInPage('[data-test="action-confirmation"]')
    setInputValue('[data-test="action-reason"]', 'original compromise reason')
    setInputValue('[data-test="action-confirmation"]', 'identity-1')
    dialog?.querySelector('form')?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(reason?.disabled).toBe(true)
    expect(confirmation?.disabled).toBe(true)
    const cancel = Array.from(document.body.querySelectorAll('button')).find(btn => btn.textContent.includes('取消'))
    expect(cancel?.disabled).toBe(true)
    setInputValue('[data-test="action-reason"]', 'mutated while pending')
    dialog?.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(findInPage('[data-test="action-dialog"]')).toBeTruthy()

    resolveConfirmation({ nonce: 'delayed-nonce', action: 'revoke', target_id: 'identity-1' })
    await flushPromises()

    expect(pki.revoke).toHaveBeenCalledWith('identity-1', {
      reason: 'original compromise reason',
      confirmationNonce: 'delayed-nonce'
    })
    expect(findInPage('[data-test="action-dialog"]')).toBeFalsy()
  })

  it('clears export passphrases after a failed request without persisting or echoing them', async () => {
    pki.exportBackup.mockRejectedValue(new Error('service unavailable'))
    const wrapper = await mountPage()
    await flushPromises()

    const secret = 'request-only-passphrase'
    await selectSection(wrapper, 'backup')
    const form = wrapper.get('form.backup-card')
    await form.find('[data-test="export-passphrase"]').setValue(secret)
    await form.findAll('input[type="password"]')[1].setValue(secret)
    await form.trigger('submit')
    await flushPromises()

    expect(pki.exportBackup).toHaveBeenCalledWith(secret)
    expect(form.find('[data-test="export-passphrase"]').element.value).toBe('')
    expect(form.findAll('input[type="password"]')[1].element.value).toBe('')
    expect(localStorage.getItem('nre.pki.operations.v1') || '').not.toContain(secret)
    expect(wrapper.text()).not.toContain(secret)
  })

  it('checks export passphrases locally and handles failed operations even when the request resolves', async () => {
    pki.exportBackup.mockResolvedValue({ id: 'op-export', state: 'failed', result: { archive: 'not-a-download' } })
    const wrapper = await mountPage('/pki?tab=backup')
    await flushPromises()
    const form = wrapper.get('form.backup-card')
    const [first, second] = form.findAll('input[type="password"]')
    await first.setValue('   ')
    await second.setValue('   ')
    await form.trigger('submit')
    expect(form.get('[role="alert"]').text()).toContain('请输入备份口令')
    await first.setValue('example')
    await form.trigger('submit')
    expect(form.get('[role="alert"]').text()).toContain('不一致')
    expect(pki.exportBackup).not.toHaveBeenCalled()
    await second.setValue('example')
    await form.trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('未能导出')
    expect(first.element.value).toBe('')
    expect(second.element.value).toBe('')
    expect(wrapper.find('[data-test="download-pki"]').exists()).toBe(false)
    expect(tracked.track).toHaveBeenCalledWith(expect.objectContaining({ id: 'op-export', result: null }))
    expect(pki.archiveBlob).not.toHaveBeenCalled()
  })

  it('keeps a generated archive out of the tracked result and only offers it for download once', async () => {
    const operation = { id: 'generated', state: 'succeeded', result: { archive: 'encrypted-content' } }
    pki.exportBackup.mockResolvedValue(operation)
    const archive = new Blob(['demo'])
    pki.archiveBlob.mockReturnValueOnce(archive)
    const wrapper = await mountPage('/pki?tab=backup')
    await flushPromises()
    for (const input of wrapper.findAll('input[type="password"]')) await input.setValue('demo-value')
    await wrapper.get('.backup-card').trigger('submit')
    await flushPromises()
    expect(tracked.track).toHaveBeenCalledWith({ ...operation, result: null })
    expect(pki.archiveBlob).toHaveBeenCalledWith(operation)
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)
    const createObjectURL = vi.fn(() => 'blob:opaque')
    const revokeObjectURL = vi.fn()
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = createObjectURL
      static revokeObjectURL = revokeObjectURL
    })
    try {
      await wrapper.get('[data-test="download-pki"]').trigger('click')
      expect(click).toHaveBeenCalledOnce()
      expect(createObjectURL).toHaveBeenCalledWith(archive)
      expect(revokeObjectURL).toHaveBeenCalledWith('blob:opaque')
      expect(wrapper.find('[data-test="download-pki"]').exists()).toBe(false)
      expect(wrapper.get('[data-test="export-passphrase"]').element.value).toBe('')
    } finally {
      click.mockRestore()
      vi.unstubAllGlobals()
    }
  })

  it('keeps a generated archive available for retry if download fails and requires explicit discard', async () => {
    pki.exportBackup.mockResolvedValue({ id: 'ready', state: 'succeeded' })
    pki.archiveBlob.mockReturnValueOnce(new Blob(['sample']))
    const wrapper = await mountPage('/pki?tab=backup')
    await flushPromises()
    for (const input of wrapper.findAll('input[type="password"]')) await input.setValue('fixture-value')
    await wrapper.get('.backup-card').trigger('submit')
    await flushPromises()
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL() { throw new Error('blocked') }
    })
    try {
      await wrapper.get('[data-test="download-pki"]').trigger('click')
      expect(wrapper.get('[role="alert"]').text()).toContain('重试')
      await wrapper.get('[data-test="discard-pki"]').trigger('click')
      findInPage('[data-test="confirm-dialog-cancel"]').click()
      await flushPromises()
      expect(wrapper.find('[data-test="download-pki"]').exists()).toBe(true)
      await wrapper.get('[data-test="discard-pki"]').trigger('click')
      findInPage('[data-test="confirm-dialog-confirm"]').click()
      await flushPromises()
      expect(wrapper.find('[data-test="download-pki"]').exists()).toBe(false)
      expect(wrapper.get('[data-test="export-passphrase"]').element.value).toBe('')
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('rejects empty and oversized files, preserves a cancelled restore and clears inputs on tab exit', async () => {
    const wrapper = await mountPage('/pki?tab=backup')
    await flushPromises()
    const mode = '[data-test="pki-backup-mode"] [data-value="import"]'
    await wrapper.get(mode).trigger('click')
    const form = wrapper.get('.backup-card--import')
    for (const size of [0, 32 * 1024 * 1024 + 1]) {
      await form.get('.file-picker').trigger('drop', { dataTransfer: { files: [{ name: 'bad.bin', size }] } })
      expect(form.get('[role="alert"]').text()).toContain('32 MiB')
      expect(form.get('button[type="submit"]').element.disabled).toBe(true)
    }
    await form.get('.file-picker').trigger('drop', { dataTransfer: { files: [new File(['test'], 'selected.nre-pki')] } })
    expect(form.text()).toContain('selected.nre-pki')
    await form.get('[data-test="import-passphrase"]').setValue('local draft')
    await form.get('[data-test="import-reason"]').setValue('maintenance')
    await form.trigger('submit')
    await flushPromises()
    findInPage('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(pki.importBackup).not.toHaveBeenCalled()
    expect(form.get('[data-test="import-passphrase"]').element.value).toBe('local draft')
    await selectSection(wrapper, 'trust')
    await selectSection(wrapper, 'backup')
    await wrapper.get(mode).trigger('click')
    expect(wrapper.get('[data-test="import-passphrase"]').element.value).toBe('')
    expect(wrapper.text()).not.toContain('selected.nre-pki')
  })

  it('tracks a protected import and clears its request-only inputs and file selection', async () => {
    pki.importBackup.mockResolvedValue({ id: 'op-import', state: 'accepted', kind: 'protected_import' })
    const wrapper = await mountPage()
    await flushPromises()

    await selectSection(wrapper, 'backup')
    await wrapper.get('[data-test="pki-backup-mode"] [data-value="import"]').trigger('click')
    const form = wrapper.get('form.backup-card--import')
    const archive = new File(['encrypted archive'], 'backup.nre-pki', { type: 'application/octet-stream' })
    const fileInput = form.find('[data-test="import-archive"]')
    Object.defineProperty(fileInput.element, 'files', { configurable: true, value: [archive] })
    await fileInput.trigger('change')
    await form.find('[data-test="import-passphrase"]').setValue('import-request-secret')
    await form.find('[data-test="import-reason"]').setValue('planned restore')
    await form.trigger('submit')
    await flushPromises()
    expect(pki.importBackup).not.toHaveBeenCalled()
    expect(findInPage('[data-test="pki-restore-confirm"]').textContent).toContain(archive.name)
    const confirm = findInPage('[data-test="confirm-dialog-confirm"]')
    confirm.click()
    confirm.click()
    await flushPromises()
    expect(findInPage('[data-test="pki-restore-confirm"]')).toBeNull()
    expect(pki.importBackup).toHaveBeenCalledTimes(1)
    expect(pki.importBackup).toHaveBeenCalledWith({
      archive,
      passphrase: 'import-request-secret',
      reason: 'planned restore'
    })
    expect(tracked.track).toHaveBeenCalledWith(expect.objectContaining({ id: 'op-import' }))
    expect(form.find('[data-test="import-passphrase"]').element.value).toBe('')
    expect(form.find('[data-test="import-reason"]').element.value).toBe('')
    expect(localStorage.getItem('nre.pki.operations.v1') || '').not.toContain('import-request-secret')
    expect(wrapper.text()).not.toContain('import-request-secret')

    await form.find('[data-test="import-passphrase"]').setValue('second-secret')
    await form.find('[data-test="import-reason"]').setValue('retry without file')
    await form.trigger('submit')
    expect(pki.importBackup).toHaveBeenCalledTimes(1)
  })

  it('clears a failed protected import password and file selection without tracking or echoing secrets', async () => {
    pki.importBackup.mockRejectedValue(new Error('restore failed'))
    const wrapper = await mountPage()
    await flushPromises()

    await selectSection(wrapper, 'backup')
    await wrapper.get('[data-test="pki-backup-mode"] [data-value="import"]').trigger('click')
    const form = wrapper.get('form.backup-card--import')
    const archive = new File(['encrypted archive'], 'failed.nre-pki', { type: 'application/octet-stream' })
    const fileInput = form.find('[data-test="import-archive"]')
    Object.defineProperty(fileInput.element, 'files', { configurable: true, value: [archive] })
    await fileInput.trigger('change')
    const secret = 'failed-import-secret'
    await form.find('[data-test="import-passphrase"]').setValue(secret)
    await form.find('[data-test="import-reason"]').setValue('failed restore')
    await form.trigger('submit')
    await flushPromises()
    expect(pki.importBackup).not.toHaveBeenCalled()
    expect(findInPage('[data-test="pki-restore-confirm"]').textContent).toContain(archive.name)
    findInPage('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()

    expect(pki.importBackup).toHaveBeenCalledTimes(1)
    expect(tracked.track).not.toHaveBeenCalled()
    expect(form.find('[data-test="import-passphrase"]').element.value).toBe('')
    expect(localStorage.getItem('nre.pki.operations.v1') || '').not.toContain(secret)
    expect(wrapper.text()).not.toContain(secret)

    await form.find('[data-test="import-passphrase"]').setValue('retry-secret')
    await form.trigger('submit')
    expect(pki.importBackup).toHaveBeenCalledTimes(1)
  })
})

describe('PkiPage en-US zero-leak rendering', () => {
  useEnglishLocale()

  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    tracked.operations = [{
      id: 'op-1',
      kind: 'ca_rotate',
      state: 'running',
      terminal: false,
      updated_at: '2026-08-03T01:00:00Z'
    }]
    pki.overview.mockResolvedValue({
      pki_domain_id: 'domain-1',
      pki_epoch: 4,
      security_revision: 11,
      upgrade_state: 'migration_required',
      runtime_status: 'healthy',
      identity_count: 1,
      certificate_count: 1
    })
    pki.authorities.mockResolvedValue([{
      id: 'ca-2', generation: 2, status: 'active', fingerprint_sha256: 'ca-fingerprint', not_after: '2036-01-01T00:00:00Z'
    }])
    pki.identities.mockResolvedValue([{
      id: 'identity-1', kind: 'agent', agent_id: 'agent-1', state: 'active', current_certificate_id: 'cert-1', rotation_phase: 'idle'
    }])
    pki.certificates.mockResolvedValue([{
      id: 'cert-1', identity_id: 'identity-1', purpose: 'client_auth', ca_generation: 2,
      serial_hex: '01ab', public_key_fingerprint_sha256: 'cert-fingerprint', status: 'active',
      not_before: '2026-08-01T00:00:00Z', not_after: '2026-11-01T00:00:00Z', next_action: 'renew at one-third lifetime'
    }])
    pki.alerts.mockResolvedValue([{
      id: 'alert-1', level: 'warning', kind: 'renewal_due', object_type: 'identity', object_id: 'identity-1',
      reason: 'certificate nearing one-third lifetime', last_seen: '2026-08-03T01:00:00Z'
    }])
    pki.events.mockResolvedValue([{
      id: 'event-1', type: 'rotate', object_type: 'identity', object_id: 'identity-1', result: 'success',
      source: 'panel', occurred_at: '2026-08-03T01:05:00Z', reason: 'scheduled renew'
    }])
    agents.data.value = [{ id: 'agent-1', name: 'HK Edge Node' }]
  })

  it('renders PkiPage panels and modals in en-US without Chinese leaks', async () => {
    const wrapper = await mountPage()
    await flushPromises()

    expect(wrapper.text()).toContain('Internal PKI')
    await selectSection(wrapper, 'trust')
    expect(wrapper.text()).toContain('Generation 2')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await selectSection(wrapper, 'identities')
    expect(wrapper.text()).toContain('HK Edge Node')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await openIdentityAction(wrapper, 'revoke')
    await flushPromises()
    const dialog = findInPage('[data-test="action-dialog"]')
    expect(dialog).toBeTruthy()
    expect(collectLeakedChinese(dialog)).toEqual([])

  })
})
