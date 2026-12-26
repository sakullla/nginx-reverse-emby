// Capture scenario: nodes list (rows, cards, filters, bulk, join, edit,
// upgrade guide, empty filter result) and node detail (header, More menu,
// the four tabs, DDNS and edit modals, needs-upgrade node).
// Under NRE_CAPTURE_SCALE=large the remote and needs-upgrade nodes come from
// the scale fleet of ../scale.mjs instead of the default fixture names.
import { isLargeScale } from '../fixtures.mjs'
import { defaultScaleFixtures } from '../scale.mjs'

// Detail targets: { path, ready } for the remote node with a sync failure and
// for a node gated by needs_upgrade.
function detailTargets(L) {
  if (isLargeScale) {
    const { agents } = defaultScaleFixtures()
    const remote = agents.find((agent) => !agent.is_local && agent.status === 'online' && agent.last_apply_status === 'failed')
    const upgrade = agents.find((agent) => !agent.is_local && agent.status === 'online' && agent.config_blocked)
    return {
      remote: { path: `/agents/${remote.id}?tab=overview`, ready: remote.name },
      upgrade: { path: `/agents/${upgrade.id}`, ready: upgrade.name }
    }
  }
  return {
    remote: { path: '/agents/edge-1?tab=overview', ready: L('边缘节点-01', /边缘节点-01|Edge Node-01|edge-1/i) },
    upgrade: { path: '/agents/us-east-01', ready: L('美东-01', /美东-01|US East-01|us-east-01/i) }
  }
}

// Opens the list Filters panel (popover on wide screens, bottom drawer on phones).
async function openFilters(page) {
  await page.locator('[data-testid="filter-toolbar-trigger"]').first().click()
  await page.locator('[data-field-key="status"]').filter({ visible: true }).first().waitFor({ timeout: 4000 })
}

async function closeFilters(page) {
  const done = page.locator('[data-testid="filter-toolbar-done"]').filter({ visible: true }).first()
  if (await done.isVisible().catch(() => false)) await done.click()
  await page.locator('[data-field-key="status"]').filter({ visible: true }).first()
    .waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
}

async function openTab(page, name) {
  await page.getByRole('tab', { name }).first().click()
  await page.waitForTimeout(250)
}

export const steps = [
  {
    name: 'agents',
    order: 200,
    async run({ page, desktop, L, capture, open, closeDialog, captureBulk }) {
      await open('/agents', L('节点管理', 'Nodes'))
      await page.locator('[data-testid="agent-table"]').waitFor({ timeout: 8000 })
      await capture('agents')

      // Filters: status / mode / tag / sort in the popover (drawer on phones).
      await openFilters(page)
      await capture('agents-filter')
      await page.locator('[data-field-key="status"] button[data-value="offline"]').filter({ visible: true }).first().click()
      await closeFilters(page)
      await page.locator('[data-testid="filter-chip-status"]').waitFor({ timeout: 4000 })
      await capture('agents-offline')

      // Filtered empty state.
      await page.locator('[data-testid="filter-toolbar-search"]').fill('no-such-node-zzz')
      await page.locator('[data-testid="agents-filter-empty"]').waitFor({ timeout: 4000 })
      await capture('agents-filter-empty')

      await open('/agents?view=list', L('节点管理', 'Nodes'))
      await page.locator('[data-testid="agent-table"]').waitFor({ timeout: 8000 })

      // Optional card view.
      await page.getByTitle(L('卡片视图', 'Card View')).click()
      await page.locator('[data-testid="agent-monitor-grid"]').waitFor({ timeout: 4000 })
      await capture('agents-cards')
      await page.getByTitle(L('列表视图', 'List View')).click()
      await page.locator('[data-testid="agent-table"]').waitFor({ timeout: 4000 })

      // Bulk selection with the floating action bar.
      await captureBulk('agents-bulk', 'agents-bulk-toggle', '[data-testid="agent-table"] [data-testid="resource-row-select"]:enabled')

      // Upgrade guide from the needs-upgrade notice.
      const guideBtn = page.locator('[data-testid="agents-upgrade-guide-btn"]')
      if (await guideBtn.isVisible().catch(() => false)) {
        await guideBtn.click()
        await page.getByRole('dialog').waitFor()
        await capture('agents-upgrade-guide')
        await closeDialog()
      }

      // Join node: command, one-time token and the Windows tab.
      await page.locator('[data-testid="agents-join-btn"]').click()
      await page.locator('[data-testid="agents-join-body"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="agents-join-status"]').filter({ hasNotText: L('正在创建', 'Creating') }).waitFor({ timeout: 4000 }).catch(() => {})
      await capture('agents-join')
      if (desktop) {
        await page.locator('[data-testid="agents-join-platform-windows"]').click()
        await capture('agents-join-windows')
      }
      await closeDialog()

      // Shared edit modal from a remote node row.
      await page.locator('[data-testid="agent-row-actions"] button').first().click()
      await page.locator('[data-testid="base-action-menu-item-edit"]').click()
      await page.locator('[data-testid="agents-edit-modal-body"]').waitFor({ timeout: 4000 })
      await capture('agents-edit')
      await closeDialog()
    }
  },
  {
    name: 'agent-detail',
    order: 210,
    async run({ page, desktop, L, capture, open, closeDialog }) {
      await open('/agents/local', L('本机 Agent', 'Local Agent'))
      await page.locator('[data-testid="detail-tab-overview"]').waitFor({ timeout: 8000 })
      await capture('agent-detail')

      await page.locator('[data-testid="detail-action-more"] button').first().click()
      await page.locator('[data-testid="detail-action-more"] [role="menu"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-more')
      await page.keyboard.press('Escape')
      await page.waitForTimeout(150)

      await openTab(page, L('关联资源', 'Related'))
      await page.locator('[data-testid="detail-tab-related"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-related')

      await openTab(page, L('流量', 'Traffic'))
      await page.locator('[data-testid="detail-tab-traffic"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-traffic')
      if (desktop) {
        await page.locator('[data-testid="traffic-summary-open-management"]').click()
        await page.locator('[data-testid="traffic-policy-card-quota"]').waitFor({ timeout: 4000 })
        await capture('agent-detail-policy')
        await page.getByRole('button', { name: L('校准为指定值', 'Calibrate usage') }).click()
        await page.getByRole('dialog').waitFor({ timeout: 4000 })
        await capture('agent-detail-calibrate')
        await closeDialog()
      }

      await openTab(page, L('系统', 'System'))
      await page.locator('[data-testid="detail-tab-system"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-system')

      // DDNS configuration from the More menu.
      await page.locator('[data-testid="detail-action-more"] button').first().click()
      await page.locator('[data-menu-item="ddns"]').click()
      await page.locator('[data-testid="detail-ddns-modal-body"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-ddns')
      await closeDialog()

      // Remote node: shared edit modal and the sync-failure callout.
      const targets = detailTargets(L)
      await open(targets.remote.path, targets.remote.ready)
      await page.locator('[data-testid="detail-action-edit"]').click()
      await page.locator('[data-testid="detail-edit-modal-body"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-edit')
      await closeDialog()

      // Node gated by needs_upgrade: badge and callout banner across themes/widths.
      await open(targets.upgrade.path, targets.upgrade.ready)
      await page.locator('[data-testid="detail-needs-upgrade-banner"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-upgrade')
    }
  }
]
