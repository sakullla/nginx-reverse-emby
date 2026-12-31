// Capture scenario (NRE_CAPTURE_SCALE=large only): the 5000-node / 5000
// listener fleet of ../scale.mjs on the server-paged lists, NodePicker (open,
// search, scroll to the end, multi-select, select all matching) and
// RelayListenerPicker inside a 3-hop custom relay path. The overview comes
// first, with the size and duration of its one services request in the log; its
// request list and long tasks are in the step record. Without the scale flag
// every step is a no-op, so default captures are unchanged.
import { captureScale } from '../fixtures.mjs'

const large = captureScale === 'large'
const PICKER_PANEL = '.resource-picker__panel'
const PICKER_OPTION = `${PICKER_PANEL} [role="option"]`
// Options a click can choose: a hop picker pins listeners used on earlier
// hops as disabled rows ("已在第 1 跳使用"), which is correct product behaviour.
const ENABLED_OPTION = `${PICKER_OPTION}:not([aria-disabled="true"])`
// Search terms that match the scale fleet of ../scale.mjs: agent names are
// "<region>-<nnn>" (香港-001, node-0001 is 新加坡-001), listener names
// "relay-<region tag>-<id>" (relay-sg-0042).
const NODE_SEARCH = '香港'
const LISTENER_SEARCH = 'relay-sg'

async function waitOptions(page) {
  await page.locator(PICKER_OPTION).first().waitFor({ timeout: 8000 })
}

// Scrolls the open picker's virtual list to its end so the next page loads.
async function scrollPickerToEnd(page, rounds = 4) {
  for (let round = 0; round < rounds; round += 1) {
    await page.locator(`${PICKER_PANEL} .resource-picker__list`).first().evaluate((el) => {
      const scroller = el.querySelector('[data-virtual-scroller]') || el
      scroller.scrollTop = scroller.scrollHeight
    }).catch(() => {})
    await page.waitForTimeout(300)
  }
}

// Footer "已加载 N / 共 M 项" (or "Loaded N of M") as numbers.
async function pickerLoaded(page) {
  const footer = (await page.locator(`${PICKER_PANEL} .resource-picker__footer`).first().textContent().catch(() => '')) || ''
  const numbers = footer.match(/\d+/g) || []
  return numbers.length >= 2 ? { loaded: Number(numbers[0]), total: Number(numbers[1]) } : null
}

// Scrolls until every matching option is loaded (bounded), so the shot shows
// the true end of the list.
async function scrollPickerToLast(page, maxRounds = 20) {
  for (let round = 0; round < maxRounds; round += 1) {
    const state = await pickerLoaded(page)
    if (state && state.loaded >= state.total) break
    await scrollPickerToEnd(page, 1)
  }
  await scrollPickerToEnd(page, 1)
}

// Closes the plugin deploy modal; with targets chosen it asks to discard them.
async function discardDeployModal(page, closeDialog) {
  const discard = page.locator('[data-test="plugin-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').first()
  if (!(await discard.isVisible().catch(() => false))) {
    await page.keyboard.press('Escape')
    await discard.waitFor({ timeout: 2000 }).catch(() => {})
  }
  if (await discard.isVisible().catch(() => false)) {
    await discard.click()
    await discard.waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
  }
  await closeDialog()
}

async function closePicker(page) {
  await page.keyboard.press('Escape')
  await page.locator(PICKER_PANEL).first().waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
}

export const steps = [
  {
    name: 'scale-overview',
    order: 949,
    async run({ page, L, capture, open }) {
      if (!large) return
      await open('/', L('概览', 'Overview'))
      const toggle = page.getByTestId('dashboard-toggle-flow')
      await toggle.waitFor({ timeout: 15000 })
      if (await toggle.getAttribute('aria-expanded') !== 'false') throw new Error('Large-fleet topology must start closed')
      await capture('scale-overview')
    }
  },
  {
    name: 'scale-flow',
    order: 949.5,
    async run({ page, L, capture, open }) {
      if (!large) return
      await open('/', L('概览', 'Overview'))
      await page.getByTestId('dashboard-toggle-flow').click()
      await page.getByTestId('traffic-flow-chart').waitFor({ timeout: 20000 })
      const nodes = await page.getByTestId('traffic-flow-node').count()
      const services = await page.getByTestId('traffic-flow-service').count()
      if (nodes > 5 || services > 8) throw new Error(`the traffic flow must fold the fleet, got ${nodes} nodes and ${services} services`)
      await capture('scale-flow')
      if (await page.locator('script[src$="/@vite/client"]').count()) {
        // The DEV mocks answer in the page, so measure the same request here,
        // away from the overview to keep its request list clean.
        await open('/settings', L('系统设置', 'Settings'))
        const flow = await page.evaluate(async () => {
          const { trafficFlowQueryOptions } = await import('/src/components/dashboard/fleetQueries.js')
          const start = performance.now()
          const result = await trafficFlowQueryOptions().queryFn()
          const ms = Math.round(performance.now() - start)
          const body = new Blob([JSON.stringify(result)])
          const gzip = await new Response(body.stream().pipeThrough(new CompressionStream('gzip'))).blob()
          return { items: result.items.length, total: result.total, bytes: body.size, gzipBytes: gzip.size, mockMs: ms }
        })
        console.log(`traffic flow request: ${JSON.stringify(flow)}`)
        if (flow.items > 100) throw new Error(`the traffic flow asked for ${flow.items} services`)
      }
    }
  },
  {
    name: 'scale-lists',
    order: 950,
    async run({ page, L, capture, open }) {
      if (!large) return
      await open('/services', L('服务', 'Services'))
      await capture('scale-services')
      await open('/agents', L('节点管理', 'Nodes'))
      await page.locator('[data-testid="agent-table"]').waitFor({ timeout: 8000 })
      await capture('scale-agents')
      await open('/relay-listeners', L('Relay 监听器', 'Relay Listeners'))
      // The node scope starts on the local node, which hosts no scale listener: clear it.
      const scopeClear = page.locator('[data-testid="filter-chip-agentId"] button').first()
      await scopeClear.waitFor({ timeout: 8000 }).catch(() => {})
      if (await scopeClear.isVisible().catch(() => false)) await scopeClear.click()
      await page.locator('[data-testid="relay-row"]').first().waitFor({ timeout: 15000 })
      await capture('scale-relays')
    }
  },
  {
    name: 'scale-node-picker',
    order: 951,
    async run({ page, L, capture, open, closeDialog }) {
      if (!large) return
      // Single NodePicker: the Certs node scope in the Filters panel (open, search, scroll to the end).
      await open('/certs', L('证书', 'Certificates'))
      await page.locator('[data-testid="filter-toolbar-trigger"]').first().click()
      const scope = page.locator('[data-testid="infra-toolbar-node"] .resource-picker__trigger').first()
      await scope.click()
      await waitOptions(page)
      await capture('scale-node-picker-open')
      await page.locator(`${PICKER_PANEL} .resource-picker__search-input`).first().fill(NODE_SEARCH)
      await page.waitForTimeout(500)
      await page.locator(PICKER_OPTION).filter({ hasText: NODE_SEARCH }).first().waitFor({ timeout: 8000 })
      await capture('scale-node-picker-search')
      // The search narrows 5000 nodes to one region; scroll through its pages to the last option.
      await scrollPickerToLast(page)
      await capture('scale-node-picker-end')
      await closePicker(page)
      await page.locator('[data-testid="filter-toolbar-done"]').filter({ visible: true }).first().click()

      // Multi NodePicker: plugin deployment targets (multi-select, select all matching).
      await open('/plugins/official.waf', L('网站防火墙', 'Web Application Firewall'))
      const primary = page.locator('[data-test="plugin-task-primary"]').first()
      await primary.waitFor({ timeout: 8000 })
      await primary.click()
      const targets = page.locator('[data-test="deployment-targets"] .resource-picker__trigger').first()
      await targets.waitFor({ timeout: 5000 })
      await targets.click()
      await waitOptions(page)
      await page.locator(ENABLED_OPTION).nth(0).click()
      await page.locator(ENABLED_OPTION).nth(1).click()
      await capture('scale-node-picker-multi')
      // Select all matching a search: the ids come from one ids_only request, not by paging.
      await page.locator(`${PICKER_PANEL} .resource-picker__search-input`).first().fill(NODE_SEARCH)
      await page.waitForTimeout(500)
      await page.locator(PICKER_OPTION).filter({ hasText: NODE_SEARCH }).first().waitFor({ timeout: 8000 })
      const selectAll = page.locator(`${PICKER_PANEL} [data-action="select-all-matching"]`).first()
      await selectAll.waitFor({ timeout: 5000 })
      await selectAll.click()
      await page.locator(`${PICKER_PANEL} [data-action="select-all-matching"]:not([disabled])`).first().waitFor({ timeout: 8000 }).catch(() => {})
      await page.waitForTimeout(300)
      await capture('scale-node-picker-select-all')
      await closePicker(page)
      await discardDeployModal(page, closeDialog)
    }
  },
  {
    name: 'scale-relay-hops',
    order: 952,
    async run({ page, L, capture, open }) {
      if (!large) return
      await open('/services/new', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="workbench-core-section"]').waitFor({ timeout: 8000 })
      await page.locator('[data-testid="routing-path-mode"]').waitFor({ timeout: 5000 })
      await page.locator('[data-testid="routing-path-mode"] [data-value="custom"]').click()
      for (let hop = 0; hop < 3; hop += 1) {
        if (hop > 0) await page.locator('[data-testid="add-relay-layer"]').click()
        const picker = page.locator(`[data-testid="relay-layer-picker-${hop}"] .resource-picker__trigger`).first()
        await picker.waitFor({ timeout: 5000 })
        await picker.click()
        await waitOptions(page)
        if (hop === 1) {
          // The listener chosen on hop 1 is pinned here as a disabled row.
          await page.locator(`${PICKER_OPTION}[aria-disabled="true"]`).first().waitFor({ timeout: 8000 })
          await capture('scale-relay-hops-used')
        }
        if (hop === 2) {
          await page.locator(`${PICKER_PANEL} .resource-picker__search-input`).first().fill(LISTENER_SEARCH)
          await page.waitForTimeout(500)
          await page.locator(ENABLED_OPTION).filter({ hasText: LISTENER_SEARCH }).first().waitFor({ timeout: 8000 })
          await capture('scale-relay-hops-picker')
        }
        // capture() scrolls the page to its end and back, which can leave the
        // anchored panel outside the viewport; a dispatched click still chooses.
        await page.locator(ENABLED_OPTION).first().dispatchEvent('click')
        await closePicker(page)
        // Hop pickers hold their listeners as chips.
        await page.locator(`[data-testid="relay-layer-picker-${hop}"] .resource-picker__chip`).first().waitFor({ timeout: 5000 })
      }
      await capture('scale-relay-hops')
    }
  }
]
