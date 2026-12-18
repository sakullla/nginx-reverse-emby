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
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { chromium } from 'playwright'
import { baseURL, captureLocale, onlySteps, outDir, resolveTheme, themes, widths } from './capture/config.mjs'
import { createFixtureState, fulfillPanelApi } from './capture/fixtures.mjs'
import { createHelpers } from './capture/helpers.mjs'
import { measureServiceFirstScreen, serviceFirstScreenProblems } from './capture/metrics.mjs'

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
const browser = await launchBrowser()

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
      const page = await context.newPage()
      page.on('pageerror', (error) => failures.push({ theme: theme.slug, width, message: error.message }))
      const ctx = { ...createHelpers({ page, theme, width, failures }), state }

      for (const step of steps) {
        if (onlySteps.size && !onlySteps.has(step.name)) continue
        try {
          await step.run(ctx)
        } catch (error) {
          failures.push({ name: step.name, scenario: step.scenario, theme: theme.slug, width, message: error.message })
          console.error(`FAIL ${step.name} ${theme.slug} ${width}: ${error.message}`)
        }
      }

      if (!onlySteps.size || onlySteps.has(METRIC_STEP)) {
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
  steps: steps.map((step) => `${step.scenario}:${step.name}`),
  metrics: { serviceFirstScreen },
  failures
}, null, 2))
console.log(JSON.stringify({ failures }, null, 2))
if (failures.length) process.exitCode = 1
