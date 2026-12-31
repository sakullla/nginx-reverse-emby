import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import PkiPage from '../../pages/PkiPage.vue'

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
