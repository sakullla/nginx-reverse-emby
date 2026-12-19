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

async function loadScenarios() {
  const files = fs.readdirSync(scenarioDir).filter((file) => file.endsWith('.mjs')).sort()
  const modules = []
  for (const file of files) {
    const module = await import(pathToFileURL(path.join(scenarioDir, file)).href)
    modules.push({ ...module, name: path.basename(file, '.mjs') })
  }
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
const serviceFirstScreen = []
const stepRecords = []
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
      page.on('pageerror', (error) => failures.push({ theme: theme.slug, width, message: error.message }))
      const ctx = { ...createHelpers({ page, theme, width, failures }), state }

      const beginStep = () => {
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
        if (onlySteps.size && !onlySteps.has(step.name)) continue
        beginStep()
        try {
          await step.run(ctx)
        } catch (error) {
          failures.push({ name: step.name, scenario: step.scenario, theme: theme.slug, width, message: error.message })
          console.error(`FAIL ${step.name} ${theme.slug} ${width}: ${error.message}`)
        }
        await endStep(step.name, step.scenario)
      }

      if (!onlySteps.size || onlySteps.has(METRIC_STEP)) {
        beginStep()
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
  stepRecords,
  failures
}, null, 2))
console.log(JSON.stringify({ failures }, null, 2))
if (failures.length) process.exitCode = 1
