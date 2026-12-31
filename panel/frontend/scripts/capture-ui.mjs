/** Visual capture of the panel against the Vite dev server. Synthetic fixtures; never acceptance evidence.
 *
 * Scenarios live in scripts/capture/scenarios/<area>.mjs and are discovered
 * automatically. Each module exports `steps` ([{ name, order, run(ctx) }]) and
 * may export `createFixtureState()` / `handleApi(ctx)` for its /panel-api
 * fixtures. Shared page helpers are in scripts/capture/helpers.mjs.
 *
 * After the scenarios of each theme/width, the first-screen service metric
 * (scripts/capture/metrics.mjs) is measured and written to report.json under
 * `metrics.serviceFirstScreen`. Run it alone with NRE_CAPTURE_STEPS=service-first-screen.
 *
 * Per step, report.json `stepRecords` holds the long tasks (PerformanceObserver
 * "longtask") and, with NRE_CAPTURE_RECORD_REQUESTS=1, every /panel-api
 * request (network and DEV-mock calls, see scripts/capture/requests.mjs) with
 * the derived perAgentFanout and duplicates flags.
 *
 * NRE_CAPTURE_SCALE=large switches the fixtures to the deterministic scale
 * data set of scripts/capture/scale.mjs (5000 agents, 5000 relay listeners,
 * 1000 services): the DEV mocks get the `scale` flag and the /panel-api
 * fixtures serve the same fleet.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { chromium } from 'playwright'
import { baseURL, captureLocale, DEV_MOCK_FLAGS_KEY, onlySteps, outDir, resolveTheme, themes, widths } from './capture/config.mjs'
import { captureScale, createFixtureState, fulfillPanelApi } from './capture/fixtures.mjs'
import { createHelpers } from './capture/helpers.mjs'
import { installLongTaskObserver, measureServiceFirstScreen, serviceFirstScreenProblems } from './capture/metrics.mjs'
import { createRequestCollector, summarizeLongTasks, summarizeStepRequests } from './capture/requests.mjs'

const recordRequests = ['1', 'true', 'yes'].includes(String(process.env.NRE_CAPTURE_RECORD_REQUESTS || '').trim().toLowerCase())

const scenarioDir = fileURLToPath(new URL('./capture/scenarios/', import.meta.url))

// Additional T5 visual/interactive verification scenarios & API fixtures
// (preflight, tcp_udp + no-footer-occlusion check, one-click diagnostics
// remediation, enrollment token fixture for AgentJoinModal, and setup wizard).
const t5UpgradeScenario = {
  name: 't5-upgrades',
  handleApi({ route, request, pathname, method, json, L }) {
    if (pathname === '/pki/enrollment-tokens' && method === 'POST') {
      return json(route, {
        ok: true,
        enrollment_token: {
          token: 'nre-enroll-capture-token-2026',
          control_ca_sha256: 'a'.repeat(64),
          control_master_url: 'https://panel.example.com',
          expires_at: '2030-01-01T00:00:00Z'
        }
      })
    }
    if (pathname === '/services/preflight' && method === 'POST') {
      let body = {}
      try { body = request.postDataJSON() || {} } catch { body = {} }
      const kind = String(body.kind || 'web').toLowerCase()
      const entryAgentId = String(body.entry_agent_id || 'local')
      const isWin = entryAgentId.includes('win')
      const port = Number(body.entry?.listen_port) || 443
      const proto = String(body.entry?.protocol || 'tcp').toLowerCase()
      const fwCmd = kind === 'port'
        ? (isWin
            ? `New-NetFirewallRule -DisplayName "NRE-Service-TCP-${port}" -Direction Inbound -Protocol TCP -LocalPort ${port} -Action Allow`
            : (proto === 'tcp_udp'
                ? `sudo ufw allow ${port}/tcp && sudo ufw allow ${port}/udp`
                : `sudo ufw allow ${port}/${proto}`))
        : 'sudo ufw allow 443/tcp && sudo ufw allow 80/tcp'
      return json(route, {
        ok: true,
        preflight: {
          entry_agent_id: entryAgentId,
          entry_agent_name: L('本机 Agent', 'Local Agent'),
          entry_agent_platform: isWin ? 'windows/amd64' : 'linux/amd64',
          service_agent_id: body.service_agent_id || entryAgentId,
          service_agent_name: L('本机 Agent', 'Local Agent'),
          firewall_command: fwCmd,
          backend: body.check_backend
            ? {
                checked: true,
                agent_id: entryAgentId,
                agent_name: L('本机 Agent', 'Local Agent'),
                mode: kind === 'port' ? 'tcp' : 'http',
                target: kind === 'port' ? '127.0.0.1:25565' : 'http://192.168.1.20:8096',
                reachable: true,
                status: 'reachable',
                http_status_code: kind === 'web' ? 200 : 0,
                latency_ms: 9,
                message: kind === 'web' ? 'Backend responded with HTTP 200 in 9ms.' : 'Backend accepted connection in 9ms.'
              }
            : null,
          dns: body.check_dns
            ? {
                checked: true,
                domain: 'cinema.example.com',
                status: 'mismatch',
                resolved_ips: ['203.0.113.55'],
                expected_ips: ['198.51.100.10'],
                suggested_type: 'A',
                suggested_value: '198.51.100.10',
                message: 'Domain cinema.example.com currently resolves to 203.0.113.55, which does not match 198.51.100.10.'
              }
            : null,
          blocking: false,
          checked_at: '2026-12-21T08:00:00Z'
        }
      })
    }
    return undefined
  },
  steps: [
    {
      name: 'services-t5-upgrades',
      order: 315,
      async run({ page, L, capture, open }) {
        // 1. Web preflight (on-demand collapsed by default, then backend probe + DNS check) + footer non-occlusion check.
        await open('/services/new', L('发布服务', 'Publish Service'))
        await page.locator('[data-testid="frontend-host-input"] input').fill('cinema.example.com')
        await page.locator('[data-testid="web-backend-url-0"] input').fill('http://192.168.1.20:8096')
        // Preflight panel stays unmounted until the user expands it on demand.
        if (await page.getByTestId('service-preflight-panel').count()) throw new Error('preflight panel should start collapsed and unmounted')
        await page.locator('[data-testid="workbench-preflight-toggle"]').click()
        await page.locator('[data-testid="service-preflight-panel"]').waitFor({ timeout: 5000 })
        // Inside the expanded panel, the first screen offers the combined check only.
        if (await page.getByTestId('preflight-test-backend-btn').count()) throw new Error('separate checks should start inside the check options')
        await page.locator('[data-testid="preflight-options-toggle"]').click()
        await page.locator('[data-testid="preflight-test-backend-btn"]').click()
        await page.locator('[data-testid="preflight-backend-result"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="preflight-check-dns-btn"]').click()
        await page.locator('[data-testid="preflight-dns-result"]').waitFor({ timeout: 5000 })
        await capture('services-composer-preflight')

        await page.locator('[data-testid="workbench-advanced-toggle"]').click()
        for (const [index, host] of [[1, 'unavailable'], [2, 'timeout']]) {
          await page.locator('[data-testid="add-web-backend"]').click()
          await page.locator(`[data-testid="web-backend-url-${index}"] input`).fill(`https://${host}.example.com`)
        }
        await page.locator('[data-testid="preflight-expected"]').waitFor({ timeout: 4000 })
        await page.locator('[data-testid="preflight-expected"]').fill('200')
        await page.locator('[data-testid="preflight-test-backend-btn"]').press('Enter')
        await page.locator('[data-testid="preflight-backend-result"]').nth(2).waitFor({ timeout: 8000 })
        await page.locator('[data-testid="preflight-coverage"]').evaluate(el => el.scrollIntoView({ block: 'start', behavior: 'instant' }))
        await capture('services-composer-multiple-targets')
        await page.locator('[data-testid="preflight-locate-1"]').press('Enter')
        await page.waitForFunction(() => document.activeElement?.closest('[data-testid="web-backend-url-1"]'), null, { timeout: 3000 })

        // 2. Port TCP+UDP + assert "更多设置" is never occluded by footer.
        await open('/services/new?kind=port', L('发布服务', 'Publish Service'))
        await page.locator('[data-testid="port-protocol-segmented"] [data-value="tcp_udp"]').click()
        await page.locator('[data-testid="port-listen-port-input"] input').fill('25565')
        await page.locator('[data-testid="port-backend-host-0"] input').fill('127.0.0.1')
        await page.locator('[data-testid="port-backend-port-0"] input').fill('25565')
        await page.locator('[data-testid="workbench-preflight-toggle"]').click()
        await page.locator('[data-testid="preflight-firewall-hint"]').waitFor({ timeout: 5000 })
        const overlap = await page.evaluate(() => {
          const more = document.querySelector('[data-testid="workbench-advanced-toggle"]')?.getBoundingClientRect()
          const footer = document.querySelector('[data-testid="editor-footer"]')?.getBoundingClientRect()
          if (!more || !footer) return false
          return more.bottom > footer.top + 1
        })
        if (overlap) {
          throw new Error('workbench footer overlaps workbench-advanced-toggle ("More settings")')
        }
        await capture('services-composer-port-tcp-udp')

        if (await page.locator('script[src$="/@vite/client"]').count()) {
          await page.locator('[data-testid="port-protocol-segmented"] [data-value="udp"]').click()
          await page.getByTestId('workbench-advanced-toggle').click()
          await page.getByTestId('add-port-backend').click()
          await page.locator('[data-testid="port-backend-host-1"] input').fill('127.0.0.2')
          await page.locator('[data-testid="port-backend-port-1"] input').fill('25565')
          await page.getByTestId('preflight-test-backend-btn').press('Enter')
          const summary = page.getByTestId('preflight-coverage')
          await summary.filter({ hasText: L('不支持 2', '2 unsupported') }).waitFor({ timeout: 8000 })
          if (!(await summary.innerText()).includes('0/2')) throw new Error('UDP targets counted as probed')
          await summary.evaluate(el => el.scrollIntoView({ block: 'start', behavior: 'instant' }))
          await capture('services-composer-udp-coverage')
        }
      }
    }
  ]
}

async function loadScenarios() {
  const files = fs.readdirSync(scenarioDir).filter((file) => file.endsWith('.mjs')).sort()
  const modules = []
  for (const file of files) {
    const module = await import(pathToFileURL(path.join(scenarioDir, file)).href)
    modules.push({ ...module, name: path.basename(file, '.mjs') })
  }
  modules.unshift(t5UpgradeScenario)
  return modules
}

async function launchBrowser() {
  const channels = process.env.NRE_CAPTURE_CHANNEL
    ? [process.env.NRE_CAPTURE_CHANNEL]
    : ['msedge', 'chrome']
  for (const channel of channels) {
    try {
      return await chromium.launch({ channel, headless: true })
    } catch (error) {
      console.warn(`channel ${channel} unavailable (${error.message}); trying next fallback`)
    }
  }
  return await chromium.launch({ headless: true })
}

const scenarioModules = await loadScenarios()
const steps = scenarioModules
  .flatMap((module) => (module.steps || []).map((step) => ({ ...step, scenario: module.name })))
  .sort((left, right) => (left.order ?? 500) - (right.order ?? 500) || left.name.localeCompare(right.name))

const METRIC_STEP = 'service-first-screen'
const failures = []
const consoleErrors = []
const overlayBoxes = []
const serviceFirstScreen = []
const stepRecords = []
const screenshots = []
const browser = await launchBrowser()

// Scale mode: keep the DEV mock `scale` flag set across reloads, merged with
// whatever scenario flags a step writes (helpers.setMockFlags).
function ensureScaleFlag({ key }) {
  try {
    const flags = JSON.parse(localStorage.getItem(key) || '{}') || {}
    if (flags.scale !== true) localStorage.setItem(key, JSON.stringify({ ...flags, scale: true }))
  } catch {
    localStorage.setItem(key, JSON.stringify({ scale: true }))
  }
}

try {
  for (const width of widths) {
    for (const rawTheme of themes) {
      const theme = resolveTheme(rawTheme)
      const context = await browser.newContext({ viewport: { width, height: 1000 }, deviceScaleFactor: 1, hasTouch: width < 1024, locale: captureLocale })
      const state = createFixtureState(scenarioModules)
      await context.route('**/panel-api/**', (route) => fulfillPanelApi(route, state, scenarioModules))
      await context.addInitScript(({ mode, accent, initialLocale }) => {
        localStorage.setItem('panel_token', 'admin')
        localStorage.setItem('theme', mode)
        localStorage.setItem('theme_accent', accent)
        localStorage.setItem('nre_locale', initialLocale)
        localStorage.setItem('sidebar_collapsed', 'false')
        localStorage.removeItem('sidebar_collapsed_groups')
      }, { mode: theme.mode, accent: theme.accent, initialLocale: captureLocale })
      if (captureScale === 'large') await context.addInitScript(ensureScaleFlag, { key: DEV_MOCK_FLAGS_KEY })
      const collector = createRequestCollector()
      const longTasks = []
      await context.exposeBinding('__nreRecordLongTask', (_source, entry) => { longTasks.push(entry) })
      await context.addInitScript(installLongTaskObserver)
      if (recordRequests) {
        await context.exposeBinding('__nreRecordDevRequest', (_source, record) => { collector.add(record) })
        context.on('request', (request) => {
          if (request.isNavigationRequest() && !request.frame().parentFrame()) collector.newLoad()
          collector.addUrl(request.method(), request.url())
        })
      }
      const page = await context.newPage()
      let activeStepName = ''
      page.on('pageerror', (error) => failures.push({ step: activeStepName, theme: theme.slug, width, message: error.message }))
      page.on('console', (msg) => {
        if (msg.type() === 'error') {
          consoleErrors.push({ step: activeStepName, theme: theme.slug, width, text: msg.text() })
        }
      })
      const ctx = { ...createHelpers({ page, theme, width, failures, overlayBoxes, screenshots }), state }

      const beginStep = (name = '') => {
        activeStepName = name
        collector.start()
        longTasks.length = 0
      }
      const endStep = async (name, scenario) => {
        // Bindings deliver asynchronously; let the last reports arrive.
        await page.waitForTimeout(recordRequests ? 150 : 50).catch(() => {})
        const entry = { step: name, scenario, theme: theme.slug, width, longTasks: summarizeLongTasks(longTasks) }
        if (recordRequests) Object.assign(entry, summarizeStepRequests(collector.take()))
        stepRecords.push(entry)
        if (recordRequests && (entry.perAgentFanout || entry.duplicatesWithinLoad.length)) {
          console.log(`requests ${name} ${theme.slug} ${width}: ${entry.total} total in ${entry.documentLoads} loads, perAgentFanout=${entry.perAgentFanout}, duplicates=${entry.duplicates.length}, duplicatesWithinLoad=${entry.duplicatesWithinLoad.length}`)
        }
      }

      for (const step of steps) {
        if (onlySteps.size) {
          if (!onlySteps.has(step.name)) continue
        } else if ((step.scenario === 'scale') !== (captureScale === 'large')) {
          continue
        }
        beginStep(step.name)
        try {
          await step.run(ctx)
        } catch (error) {
          failures.push({ name: step.name, scenario: step.scenario, theme: theme.slug, width, message: error.message })
          console.error(`FAIL ${step.name} ${theme.slug} ${width}: ${error.message}`)
        }
        await endStep(step.name, step.scenario)
      }

      if (!onlySteps.size || onlySteps.has(METRIC_STEP)) {
        beginStep(METRIC_STEP)
        try {
          const metric = await measureServiceFirstScreen(page)
          const problems = serviceFirstScreenProblems(metric, width)
          serviceFirstScreen.push({ theme: theme.slug, width, ...metric, ok: problems.length === 0 })
          console.log(`service first screen @${theme.slug} ${width}: ${metric.visibleRows} complete rows, first row top=${metric.firstRowTop} bottom=${metric.firstRowBottom}`)
          if (problems.length) failures.push({ name: METRIC_STEP, theme: theme.slug, width, message: problems.join('; ') })
        } catch (error) {
          failures.push({ name: METRIC_STEP, theme: theme.slug, width, message: error.message })
          console.error(`FAIL ${METRIC_STEP} ${theme.slug} ${width}: ${error.message}`)
        }
        await endStep(METRIC_STEP, 'metrics')
      }

      await context.close()
    }
  }
} finally {
  await browser.close()
}

fs.writeFileSync(path.join(outDir, 'report.json'), JSON.stringify({
  baseURL,
  locale: captureLocale,
  themes,
  widths,
  scale: captureScale || 'default',
  recordRequests,
  steps: steps.map((step) => `${step.scenario}:${step.name}`),
  metrics: { serviceFirstScreen },
  requestSummary: recordRequests
    ? {
        steps: stepRecords.length,
        requests: stepRecords.reduce((sum, entry) => sum + (entry.total || 0), 0),
        perAgentFanoutSteps: stepRecords.filter((entry) => entry.perAgentFanout).map((entry) => `${entry.step}@${entry.theme}-${entry.width}`),
        duplicateSteps: stepRecords.filter((entry) => entry.duplicates?.length).map((entry) => `${entry.step}@${entry.theme}-${entry.width}`),
        duplicateWithinLoadSteps: stepRecords.filter((entry) => entry.duplicatesWithinLoad?.length).map((entry) => `${entry.step}@${entry.theme}-${entry.width}`)
      }
    : null,
  longTaskSummary: {
    steps: stepRecords.length,
    longTasks: stepRecords.reduce((sum, entry) => sum + entry.longTasks.count, 0),
    longTaskMs: stepRecords.reduce((sum, entry) => sum + entry.longTasks.totalMs, 0)
  },
  screenshots,
  stepRecords,
  overlayBoxes,
  consoleErrors,
  failures
}, null, 2))
console.log(JSON.stringify({ failures, screenshotCount: screenshots.length, consoleErrorCount: consoleErrors.length }, null, 2))
if (failures.length) process.exitCode = 1
