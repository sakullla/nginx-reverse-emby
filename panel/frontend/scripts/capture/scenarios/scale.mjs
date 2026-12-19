// Capture scenario (NRE_CAPTURE_SCALE=large only): the 5000-node / 5000
// listener fleet of ../scale.mjs on the server-paged lists, NodePicker (open,
// search, scroll to the end, multi-select, select all matching) and
// RelayListenerPicker inside a 3-hop custom relay path. Without the scale flag
// every step is a no-op, so default captures are unchanged.
import { captureScale } from '../fixtures.mjs'

const large = captureScale === 'large'
const PICKER_PANEL = '.resource-picker__panel'
const PICKER_OPTION = `${PICKER_PANEL} [role="option"]`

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

async function closePicker(page) {
  await page.keyboard.press('Escape')
  await page.locator(PICKER_PANEL).first().waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
}

export const steps = [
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
      await open('/relay-listeners', L('中继监听', 'Relay Listeners'))
      await capture('scale-relays')
    }
  },
  {
    name: 'scale-node-picker',
    order: 951,
    async run({ page, L, capture, open, closeDialog }) {
      if (!large) return
      // Single NodePicker: the Certs node scope (open, search, scroll to the end).
      await open('/certs', L('证书', 'Certificates'))
      const scope = page.locator('[data-testid="infra-toolbar-node"] .resource-picker__trigger').first()
      await scope.click()
      await waitOptions(page)
      await capture('scale-node-picker-open')
      await page.locator(`${PICKER_PANEL} .resource-picker__search-input`).first().fill('edge-04')
      await page.waitForTimeout(500)
      await waitOptions(page)
      await capture('scale-node-picker-search')
      await page.locator(`${PICKER_PANEL} .resource-picker__search-input`).first().fill('')
      await page.waitForTimeout(500)
      await waitOptions(page)
      await scrollPickerToEnd(page)
      await capture('scale-node-picker-end')
      await closePicker(page)

      // Multi NodePicker: plugin deployment targets (multi-select, select all matching).
      await open('/plugins/official.waf', L('网站防火墙', 'Web Application Firewall'))
      const primary = page.locator('[data-test="plugin-task-primary"]').first()
      if (!(await primary.isVisible().catch(() => false))) return
      await primary.click()
      const targets = page.locator('[data-test="deployment-targets"] .resource-picker__trigger').first()
      await targets.waitFor({ timeout: 5000 })
      await targets.click()
      await waitOptions(page)
      await page.locator(PICKER_OPTION).nth(0).click()
      await page.locator(PICKER_OPTION).nth(1).click()
      await capture('scale-node-picker-multi')
      const selectAll = page.locator(`${PICKER_PANEL} [data-action="select-all-matching"]`).first()
      if (await selectAll.isVisible().catch(() => false)) {
        await selectAll.click()
        await page.waitForTimeout(800)
        await capture('scale-node-picker-select-all')
      }
      await closePicker(page)
      await closeDialog()
    }
  },
  {
    name: 'scale-relay-hops',
    order: 952,
    async run({ page, L, capture, open }) {
      if (!large) return
      await open('/services/new', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="workbench-core-section"]').waitFor({ timeout: 8000 })
      await page.locator('[data-test="workbench-section-routing-relay"] .workbench-section__trigger').click()
      await page.locator('[data-testid="routing-path-mode"]').waitFor({ timeout: 5000 })
      await page.locator('[data-testid="routing-path-mode"] [data-value="custom"]').click()
      for (let hop = 0; hop < 3; hop += 1) {
        await page.locator('[data-testid="add-relay-layer"]').click()
        const picker = page.locator(`[data-testid="relay-layer-picker-${hop}"] .resource-picker__trigger`).first()
        await picker.waitFor({ timeout: 5000 })
        await picker.click()
        await waitOptions(page)
        if (hop === 2) {
          await page.locator(`${PICKER_PANEL} .resource-picker__search-input`).first().fill('relay-49')
          await page.waitForTimeout(500)
          await waitOptions(page)
          await capture('scale-relay-hops-picker')
        }
        await page.locator(PICKER_OPTION).first().click()
        await closePicker(page)
      }
      await capture('scale-relay-hops')
    }
  }
]
