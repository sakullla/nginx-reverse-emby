// Capture scenario: certificates, internal PKI, relay listeners and egress profiles.
import { isLargeScale, tagFacetOf } from '../fixtures.mjs'
import { defaultScaleFixtures } from '../scale.mjs'

// Node whose relay listeners the create/transport shots start from. The scale
// fleet (NRE_CAPTURE_SCALE=large) puts no listener on the local node.
function relayCreateAgentId() {
  return isLargeScale ? defaultScaleFixtures().listeners[0].agent_id : 'local'
}

function buildFixtureCertificates() {
  return [
    {
      id: 1,
      agent_id: 'local',
      domain: 'emby.example.com',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'acme',
      issuer_mode: 'master_cf_dns',
      enabled: true,
      status: 'active',
      last_issue_at: '2026-10-01T08:00:00Z',
      not_after: '2027-06-01T00:00:00Z',
      tags: ['media', 'https'],
      used_by_services: [
        { id: 12, name: 'Emby 家庭影院', kind: 'web', entry_agent_id: 'local' }
      ]
    },
    {
      id: 2,
      agent_id: 'edge-hk',
      domain: 'hk-app.example.com',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'acme',
      issuer_mode: 'local_http01',
      enabled: true,
      status: 'error',
      last_error: 'ACME DNS challenge failed',
      next_retry_at_unix: Math.floor(Date.parse('2026-12-17T10:30:00Z') / 1000),
      retry_count: 2,
      tags: ['edge'],
      used_by_services: [
        { id: 14, name: '香港边缘站点', kind: 'web', entry_agent_id: 'edge-hk' }
      ]
    },
    {
      id: 3,
      agent_id: 'local',
      domain: 'staging.example.com',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'uploaded',
      enabled: true,
      status: 'active',
      last_issue_at: '2026-11-15T06:00:00Z',
      not_after: '2027-11-15T06:00:00Z',
      tags: ['staging'],
      used_by_services: []
    }
  ]
}

function buildFixtureListeners() {
  return [
    {
      id: 2,
      agent_id: 'edge-hk',
      name: 'edge-hk-auto-40002',
      enabled: true,
      listen_host: '0.0.0.0',
      bind_hosts: ['0.0.0.0'],
      listen_port: 40002,
      public_host: 'hk-relay.example.com',
      public_port: 40002,
      transport_mode: 'quic',
      allow_transport_fallback: true,
      obfs_mode: 'off',
      tls_mode: 'pin_and_ca',
      certificate_id: 11,
      managed_by_service_id: 12,
      revision: 4,
      tags: ['auto', 'hk']
    },
    {
      id: 1,
      agent_id: 'local',
      name: 'local-relay-quic',
      enabled: true,
      listen_host: '0.0.0.0',
      bind_hosts: ['0.0.0.0'],
      listen_port: 40001,
      public_host: 'entry.example.com',
      public_port: 40001,
      transport_mode: 'tls_tcp',
      obfs_mode: 'early_window_v2',
      tls_mode: 'pin_and_ca',
      certificate_id: 10,
      revision: 4,
      tags: ['edge', 'primary']
    }
  ]
}

function buildFixtureEgressProfiles() {
  return [
    {
      id: 1,
      name: '日本 SOCKS5 出口',
      type: 'socks',
      proxy_url: 'socks5://jp-exit.internal:1080',
      enabled: true,
      revision: 3,
      description: '东京机房出站代理，用于跨区域媒体回源'
    },
    {
      id: 2,
      name: '香港直连备份',
      type: 'direct',
      proxy_url: '',
      enabled: false,
      revision: 1,
      description: '备用直连出口配置'
    }
  ]
}

function matchesQuery(url, values) {
  const q = (url.searchParams.get('q') || '').trim().toLowerCase()
  if (!q) return true
  return values.some((value) => String(value || '').toLowerCase().includes(q))
}

function csvParam(url, key) {
  return String(url.searchParams.get(key) || '').split(',').map((item) => item.trim()).filter(Boolean)
}

// The paged /certificates and /relay-listeners contract: "#id=N" is exact,
// tags (any of) filters after the facets=tags counts, then one page.
function pagedList(url, items, searchValues) {
  const exact = /^#id=(\d+)$/i.exec((url.searchParams.get('q') || '').trim())
  const matched = exact ? items.filter((item) => String(item.id) === exact[1]) : items.filter((item) => matchesQuery(url, searchValues(item)))
  const facets = csvParam(url, 'facets').includes('tags') ? { tags: tagFacetOf(matched) } : undefined
  const tags = csvParam(url, 'tags')
  const filtered = tags.length ? matched.filter((item) => (item.tags || []).some((tag) => tags.includes(tag))) : matched
  const page = Math.max(Number(url.searchParams.get('page')) || 1, 1)
  const size = Math.min(Math.max(Number(url.searchParams.get('page_size')) || 20, 1), 100)
  return {
    items: filtered.slice((page - 1) * size, page * size),
    total: filtered.length,
    page,
    page_size: size,
    ...(facets ? { facets } : {})
  }
}

export function createFixtureState() {
  return {
    migration: { enabled: false, phase: 'disabled', mode: 'compat', ready: 0, required: 0 },
    certificates: buildFixtureCertificates(),
    listeners: buildFixtureListeners(),
    egressProfiles: buildFixtureEgressProfiles()
  }
}

export function handleApi({ route, url, pathname, method, state, json }) {
  if (pathname === '/certificates' && method === 'GET') {
    const agentId = (url.searchParams.get('agent_id') || '').trim()
    const status = (url.searchParams.get('status') || '').trim()
    const items = state.certificates
      .filter((cert) => !agentId || cert.agent_id === agentId)
      .filter((cert) => !status || cert.status === status)
    const { items: certificates, ...meta } = pagedList(url, items, (cert) => [cert.domain, ...(cert.tags || [])])
    return json(route, { certificates, ...meta })
  }
  const agentCertsMatch = pathname.match(/^\/agents\/([^/]+)\/certificates$/)
  if (agentCertsMatch && method === 'GET') {
    const agentId = decodeURIComponent(agentCertsMatch[1])
    return json(route, { certificates: state.certificates.filter((cert) => cert.agent_id === agentId) })
  }
  if (pathname === '/relay-listeners' && method === 'GET') {
    const agentId = (url.searchParams.get('agent_id') || '').trim()
    const certificateId = Number(url.searchParams.get('certificate_id')) || 0
    const items = state.listeners
      .filter((item) => !agentId || item.agent_id === agentId)
      .filter((item) => !certificateId || Number(item.certificate_id) === certificateId)
    const { items: listeners, ...meta } = pagedList(url, items, (item) => [item.name, String(item.listen_port), ...(item.tags || [])])
    return json(route, { listeners, ...meta })
  }
  const agentRelaysMatch = pathname.match(/^\/agents\/([^/]+)\/relay-listeners$/)
  if (agentRelaysMatch && method === 'GET') {
    const agentId = decodeURIComponent(agentRelaysMatch[1])
    return json(route, { listeners: state.listeners.filter((item) => item.agent_id === agentId) })
  }
  if (pathname === '/egress-profiles' && method === 'GET') {
    return json(route, { profiles: state.egressProfiles })
  }
  if (pathname === '/pki/control-migration') return json(route, { migration: state.migration })
  if (pathname === '/pki/control-migration/enable' && method === 'POST') {
    state.migration = {
      enabled: true, phase: 'verifying_links', mode: 'compat', ready: 2, required: 3,
      blockers: [{ agent_id: 'edge-hk', kind: 'relay', code: 'relay_handshake_pending', resource: '21/quic', last_proof: '2026-10-01T08:00:00Z' }]
    }
    return json(route, { migration: state.migration })
  }
  if (pathname === '/pki/overview') {
    return json(route, {
      overview: {
        pki_domain_id: 'fixture-domain',
        pki_epoch: 4,
        security_revision: 18,
        upgrade_state: 'tunnel_mtls_only',
        identity_count: 2,
        certificate_count: 2,
        runtime_status: 'healthy'
      }
    })
  }
  if (pathname === '/pki/authorities') {
    return json(route, {
      authorities: [
        { id: 'ca-2', generation: 2, status: 'active', fingerprint_sha256: 'a8d9e1f2c3b4a5d6e7f8091a2b3c4d5e', not_after: '2036-01-01T00:00:00Z' },
        { id: 'ca-1', generation: 1, status: 'retired', fingerprint_sha256: '11223344556677889900aabbccddeeff', not_after: '2031-01-01T00:00:00Z' }
      ]
    })
  }
  if (pathname === '/pki/identities') {
    return json(route, {
      identities: [
        { id: 'id-local', kind: 'agent', agent_id: 'local', state: 'active', current_certificate_id: 'pki-cert-1', rotation_phase: 'idle' },
        { id: 'id-hk', kind: 'agent', agent_id: 'edge-hk', state: 'active', current_certificate_id: 'pki-cert-2', rotation_phase: 'renewing' }
      ]
    })
  }
  if (pathname === '/pki/certificates') {
    return json(route, {
      certificates: [
        { id: 'pki-cert-1', identity_id: 'id-local', purpose: 'client_auth', ca_generation: 2, serial_hex: '01ab', public_key_fingerprint_sha256: 'ff112233', status: 'active', not_before: '2026-08-01T00:00:00Z', not_after: '2027-02-01T00:00:00Z', next_action: 'renew at one-third lifetime' },
        { id: 'pki-cert-2', identity_id: 'id-hk', purpose: 'both', ca_generation: 2, serial_hex: '01ac', public_key_fingerprint_sha256: 'ee445566', status: 'active', not_before: '2026-08-01T00:00:00Z', not_after: '2027-02-01T00:00:00Z', next_action: 'renew at one-third lifetime' }
      ]
    })
  }
  if (pathname === '/pki/alerts') {
    return json(route, {
      alerts: [
        { id: 'alert-1', level: 'warning', kind: 'renewal_due', object_type: 'identity', object_id: 'id-hk', reason: 'certificate nearing one-third lifetime', last_seen: '2026-12-16T08:00:00Z' }
      ]
    })
  }
  if (pathname === '/pki/events') {
    return json(route, {
      events: [
        { id: 'ev-1', type: 'rotate', object_type: 'identity', object_id: 'id-hk', result: 'success', source: 'scheduler', occurred_at: '2026-12-16T07:30:00Z', reason: 'scheduled renew' },
        { id: 'ev-2', type: 'enrollment', object_type: 'identity', object_id: 'id-local', result: 'success', source: 'control-plane', occurred_at: '2026-12-15T12:00:00Z', reason: 'auto enrollment' }
      ]
    })
  }
  if (pathname.startsWith('/pki/')) return json(route, {})
  return undefined
}

const SCOPE_CHIP = '[data-testid="filter-chip-agentId"]'

// The remembered node scopes the list on open; its chip clears it to all nodes.
async function clearNodeScope(page) {
  await page.waitForTimeout(500)
  const chip = page.locator(SCOPE_CHIP)
  if (!(await chip.count())) return
  await chip.locator('button').click()
  await chip.waitFor({ state: 'detached', timeout: 4000 })
}

// Picks a node in the Filters panel with the mouse and checks the result: a
// chip, the count on the button, the URL and only rows of that node. Then
// "clear" goes back to every node and a reload keeps it that way.
async function captureNodeScope(page, capture, name, rowSelector) {
  // The scale fixtures have other nodes; scale.mjs picks from those.
  if (process.env.NRE_CAPTURE_SCALE === 'large') return
  const allRows = await page.locator(rowSelector).count()
  await openFilters(page)
  const field = page.locator('[data-group="agentId"]').filter({ visible: true }).first()
  await field.locator('.resource-picker__trigger').click()
  await page.locator('.resource-picker__panel .resource-picker__search-input').fill('edge-1')
  await page.waitForTimeout(500)
  const option = page.locator('.resource-picker__panel [role="option"]').first()
  await option.waitFor({ timeout: 8000 })
  await option.click()
  await page.locator('.resource-picker__panel').waitFor({ state: 'detached', timeout: 4000 })
  await closeFilters(page)
  await page.locator(SCOPE_CHIP).waitFor({ timeout: 4000 })
  const count = ((await page.locator('.filter-toolbar__count').first().textContent()) || '').trim()
  if (count !== '1') throw new Error(`node scope is not counted as a condition: ${count}`)
  if (!new URL(page.url()).searchParams.get('agentId')) throw new Error('node scope is missing from the URL')
  await page.waitForTimeout(500)
  if ((await page.locator(rowSelector).count()) >= allRows) throw new Error('node scope did not narrow the list')
  await capture(name)
  await page.locator(`${SCOPE_CHIP} button`).click()
  await page.locator(SCOPE_CHIP).waitFor({ state: 'detached', timeout: 4000 })
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.locator(rowSelector).nth(allRows - 1).waitFor({ timeout: 15000 })
  if (await page.locator(SCOPE_CHIP).count()) throw new Error('the cleared node scope came back after a reload')
}

// The toolbar is search, segments, Filters and More at most.
async function checkToolbar(page) {
  const controls = await page.locator('.filter-toolbar__bar').first().evaluate((bar) => (
    bar.querySelectorAll('.filter-toolbar__search, .filter-toolbar__segments, .filter-toolbar__trigger, .list-more__trigger, .filter-toolbar__tools > *:not(.filter-toolbar__filter, .list-more)').length
  ))
  if (controls > 4) throw new Error(`list toolbar has ${controls} controls`)
}

// Bulk mode with one or two selected rows (the dev fixtures may hold a single row).
async function captureRowsBulk(page, L, capture, chooseListMore, name, checkboxSelector) {
  await chooseListMore('bulk')
  const boxes = page.locator(checkboxSelector)
  await boxes.first().waitFor({ timeout: 4000 })
  await boxes.nth(0).check()
  if ((await boxes.count()) > 1) await boxes.nth(1).check()
  const toolbar = page.getByRole('toolbar', { name: L('批量操作', 'Bulk actions') })
  await toolbar.waitFor({ timeout: 4000 })
  await capture(name)
  await toolbar.locator('[data-bulk-action="cancel"]').click()
  await boxes.first().waitFor({ state: 'detached', timeout: 4000 })
}

// Row actions live in the one menu at the end of the row.
async function rowAction(page, row, menuItemId, capture, menuCaptureName = '') {
  const trigger = row.locator('.base-action-menu__trigger').first()
  const item = page.locator(`[data-testid="base-action-menu-item-${menuItemId}"]:visible`).first()
  await trigger.click()
  await item.waitFor({ timeout: 4000 })
  if (menuCaptureName) {
    await capture(menuCaptureName)
    // capture() scrolls the page for the "-end" shot, which leaves the
    // fixed-position menu stale; reopen it before choosing the item.
    await page.keyboard.press('Escape')
    await item.waitFor({ state: 'hidden', timeout: 2000 }).catch(() => {})
    await trigger.click()
    await item.waitFor({ timeout: 4000 })
  }
  await item.click()
}

// Technical fields of a row open from the caret after its title.
async function captureRowDetails(page, capture, name, rowSelector) {
  const row = page.locator(rowSelector).first()
  await row.hover()
  await row.locator('[data-testid="row-details-toggle"]').click()
  await capture(name)
  await row.hover()
  await row.locator('[data-testid="row-details-toggle"]').click()
}

// Opens the list Filters panel (popover on wide screens, bottom drawer on phones).
async function openFilters(page) {
  await page.locator('[data-testid="filter-toolbar-trigger"]').first().click()
  await page.locator('[data-testid="filter-toolbar-panel"], [data-testid="filter-toolbar-drawer"]').filter({ visible: true }).first().waitFor({ timeout: 4000 })
}

async function closeFilters(page) {
  const done = page.locator('[data-testid="filter-toolbar-done"]').filter({ visible: true }).first()
  try {
    await done.click({ timeout: 5000 })
  } catch {
    // The phone drawer may still be animating; Escape closes either mode.
    await page.keyboard.press('Escape')
  }
  await page.locator('[data-testid="filter-toolbar-panel"]').waitFor({ state: 'detached', timeout: 4000 }).catch(() => {})
  await page.locator('[data-testid="filter-toolbar-drawer"]').filter({ visible: true }).first().waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
}

async function closeDeleteDialog(page) {
  await page.locator('.delete-dialog__btn--cancel').click()
  await page.locator('.delete-dialog').waitFor({ state: 'detached', timeout: 4000 })
}

// The explanation of a page is in the help drawer.
async function openHelp(page) {
  await page.locator('[data-testid="help-entry-btn"]').click()
  await page.locator('[data-testid="help-drawer"]').waitFor({ timeout: 5000 })
}

export const steps = [
  {
    name: 'certs',
    order: 600,
    async run({ page, L, capture, open, closeDialog, visibleMenu, closeMenu, openListMore, closeListMore, chooseListMore }) {
      await open('/certs', L('公网证书', 'Public Certificates'))
      await clearNodeScope(page)
      await checkToolbar(page)
      await page.locator('[data-testid="cert-row"]').first().waitFor()
      await capture('certs')

      // Internal PKI link sits in the header; wildcard and upload live in the single toolbar More menu.
      await page.locator('[data-testid="cert-center-switch"]').waitFor({ timeout: 4000 })
      await openListMore()
      await page.locator('[data-testid="list-more-item-https"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="list-more-item-uploaded"]').waitFor({ timeout: 4000 })
      await capture('certs-domain-tip')
      await closeListMore()

      await captureRowDetails(page, capture, 'certs-details', '[data-testid="cert-row"]')
      await captureNodeScope(page, capture, 'certs-node-scope', '[data-testid="cert-row"]')

      await openListMore()
      await capture('certs-more')
      await closeListMore()

      await openFilters(page)
      await capture('certs-filter')
      await page.locator('[data-group="status"] [data-value="error"]').filter({ visible: true }).first().click()
      await closeFilters(page)
      await page.locator('[data-testid="filter-chip-status"]').waitFor()
      await page.locator('[data-testid="cert-row"]').first().waitFor()
      await capture('certs-filtered')
      await page.locator('[data-testid="filter-chip-status"] button').click()
      await page.locator('[data-testid="filter-chip-status"]').waitFor({ state: 'detached' })

      await chooseListMore('view-card')
      await page.locator('.cert-grid .base-list-card').first().waitFor()
      await capture('certs-cards')
      await chooseListMore('view-list')
      await page.locator('[data-testid="cert-row"]').first().waitFor()

      await captureRowsBulk(page, L, capture, chooseListMore, 'certs-bulk', '[data-testid="cert-row"] [data-testid="resource-row-select"]')

      await rowAction(page, page.locator('[data-testid="cert-row"]').first(), 'delete', capture, 'certs-row-menu')
      await page.locator('.delete-dialog').waitFor()
      await page.locator('[data-testid="impact-review"]').waitFor()
      await capture('certs-delete')
      await closeDeleteDialog(page)

      await open('/certs?agentId=local', L('公网证书', 'Public Certificates'))
      await page.locator('[data-testid="cert-row"]').first().waitFor()
      await page.getByRole('button', { name: L('新建证书', 'New Certificate') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('certs-create')
      await page.locator('[data-test="cert-form-advanced"] .workbench-section__trigger').click()
      await capture('certs-create-advanced')
      await closeDialog()

      await open('/certs?search=no-such-domain', L('没有匹配的证书', 'No matching certificates'))
      await capture('certs-no-match')
    }
  },
  {
    name: 'pki',
    order: 610,
    async run({ page, L, capture, open, closeDialog }) {
      await open('/pki', L('内部 PKI', 'Internal PKI'))
      await page.locator('[data-test="identity-row"]').first().waitFor()
      await capture('pki')
      await page.locator('[data-test="pki-tab-trust"]').click()
      const enableMigration = page.getByRole('button', { name: L('启用自动迁移', 'Enable Auto Migration') })
      await enableMigration.waitFor()
      await capture('pki-trust')
      await enableMigration.click()
      const review = page.locator('[data-test="migration-confirm"]')
      await review.locator('[data-test="pki-impact-scope"]').getByText('edge-hk', { exact: false }).first().waitFor()
      await capture('pki-migration-confirm')
      await review.locator('[data-test="confirm-dialog-confirm"]').click()
      await page.getByText(L('正在验证链路', 'Verifying Links'), { exact: true }).waitFor()
      await page.locator('[data-test="authority-row"] summary').first().click()
      await capture('pki-automatic-migration')
      await page.locator('[data-test="pki-tab-identities"]').click()

      const firstIdentity = page.locator('[data-test="identity-row"]').first()
      await firstIdentity.scrollIntoViewIfNeeded()
      await capture('pki-identities')

      // Open the details modal from the keyboard via the row's Details button.
      const details = firstIdentity.locator('[data-test="identity-details"]')
      await details.focus()
      await page.keyboard.press('Enter')
      await page.locator('[data-test="identity-inspect"]').getByRole('dialog').or(page.getByRole('dialog')).first().waitFor()
      await page.locator('.identity-inspect summary').click()
      await capture('pki-identity-inspect')
      await page.locator('[data-test="identity-revoke"]').click()
      await page.locator('[data-test="action-reason"]').waitFor()
      await capture('pki-action-dialog')
      await closeDialog()

      await page.locator('[data-test="pki-tab-audit"]').click()
      await page.locator('[data-test="event-row"] summary').first().click()
      await capture('pki-audit')
      await openFilters(page)
      await capture('pki-audit-filters')
      await closeFilters(page)
      await page.locator('[data-test="pki-tab-backup"]').click()
      await page.locator('[data-test="export-passphrase"]').waitFor()
      await capture('pki-backup')
      await page.locator('[data-test="pki-backup-mode"] [data-value="import"]').click()
      await capture('pki-restore')
    }
  },
  {
    name: 'relays',
    order: 620,
    async run({ page, L, capture, open, closeDialog, chooseListMore }) {
      await open('/relay-listeners', L('Relay 监听器', 'Relay Listeners'))
      await clearNodeScope(page)
      await checkToolbar(page)
      await page.locator('[data-testid="relay-row"]').first().waitFor()
      await capture('relays')

      await openHelp(page)
      await capture('relays-auto-manage-tip')
      await closeDialog()

      await captureRowDetails(page, capture, 'relays-details', '[data-testid="relay-row"]')
      await captureNodeScope(page, capture, 'relays-node-scope', '[data-testid="relay-row"]')

      await openFilters(page)
      await capture('relays-filter')
      // The certificate filter is a searchable picker over /certificates.
      await page.locator('[data-field-key="certificate_id"] .resource-picker__trigger').filter({ visible: true }).first().click()
      await page.locator('[role="option"]').filter({ visible: true }).first().waitFor({ timeout: 4000 })
      await capture('relays-filter-certificate')
      await page.keyboard.press('Escape')
      await closeFilters(page)

      await chooseListMore('view-card')
      await page.locator('.relay-grid .base-list-card').first().waitFor()
      await capture('relays-cards')
      await chooseListMore('view-list')
      await page.locator('[data-testid="relay-row"]').first().waitFor()

      await captureRowsBulk(page, L, capture, chooseListMore, 'relays-bulk', '[data-testid="relay-row"] [data-testid="resource-row-select"]')

      await rowAction(page, page.locator('[data-testid="relay-row"]').first(), 'traffic', capture, 'relays-row-menu')
      await page.getByRole('dialog').waitFor()
      await capture('relays-traffic')
      await closeDialog()

      const editable = page.locator('[data-testid="relay-row"]').filter({ has: page.locator('[data-testid="relay-row-toggle"]') }).first()
      await rowAction(page, editable, 'delete', capture)
      await page.locator('.delete-dialog').waitFor()
      await page.locator('[data-testid="impact-review"]').waitFor()
      await capture('relays-delete')
      await closeDeleteDialog(page)

      await open(`/relay-listeners?agentId=${relayCreateAgentId()}`, L('Relay 监听器', 'Relay Listeners'))
      await page.locator('[data-testid="relay-row"]').first().waitFor()
      await page.getByRole('button', { name: L('新建监听器', 'New Listener') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('relays-create')
      await page.locator('[data-test="relay-form-advanced"] .workbench-section__trigger').click()
      // The trigger's accessible name also includes the current protocol.
      await page.getByRole('dialog').locator('#relay-transport-mode').scrollIntoViewIfNeeded()
      await capture('relays-transport')
      await page.locator('#relay-tags').scrollIntoViewIfNeeded()
      await capture('relays-trust')
      await closeDialog()

      await open('/relay-listeners?search=no-such-listener', L('没有匹配的 Relay 监听器', 'No matching Relay listeners'))
      await capture('relays-no-match')
    }
  },
  {
    name: 'egress',
    order: 630,
    async run({ page, L, capture, open, closeDialog }) {
      await open('/egress-profiles', L('出口', 'Egress'))
      await page.locator('[data-testid="egress-card"]').first().waitFor()
      await checkToolbar(page)
      await capture('egress')

      await rowAction(page, page.locator('[data-testid="egress-card"]').first(), 'services', capture)
      await page.locator('[data-testid="egress-service-refs"]').waitFor({ timeout: 4000 })
      await capture('egress-services')

      await rowAction(page, page.locator('[data-testid="egress-card"]').first(), 'edit', capture, 'egress-row-menu')
      await page.getByRole('dialog').waitFor()
      await capture('egress-edit')
      await closeDialog()

      await rowAction(page, page.locator('[data-testid="egress-card"]').first(), 'delete', capture)
      await page.locator('.delete-dialog').waitFor()
      await page.locator('[data-testid="impact-review"]').waitFor()
      await capture('egress-delete')
      await closeDeleteDialog(page)

      await page.locator('[data-testid="filter-toolbar-search"]').fill('no-such-profile')
      await page.locator('[data-testid="egress-clear-filters"]').waitFor()
      await capture('egress-no-match')

      // The same list inside Settings.
      await open('/settings?tab=egress', L('出口', 'Egress'))
      await page.locator('[data-testid="egress-card"]').first().waitFor()
      await capture('egress-settings')
    }
  }
]
