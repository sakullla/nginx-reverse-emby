// Reproduce the examples in the quickstart with the panel's own DEV fixtures.
// Use an empty fleet of services so example domains and ports cannot collide
// with the populated list used for density and conflict regression checks.
import { isLargeScale } from '../fixtures.mjs'

export const steps = [
  {
    name: 'quickstart',
    order: 315,
    async run({ page, desktop, open, capture, chooseListMore, withMockFlags }) {
      if (isLargeScale) return
      await open('/services', 'Emby')
      const field = (name) => page.getByTestId(name).locator('input')
      const submit = page.getByTestId('wizard-submit-btn')
      const start = { emptyServices: true, singleNode: true, allHealthy: true }
      const resetScroll = () => page.locator('main').first()
        .evaluate((main) => main.scrollTo({ top: 0, behavior: 'instant' }))
      const checkHelp = async (topic, input, value) => {
        await page.getByTestId('help-entry-btn').click()
        const guide = await page.getByTestId('help-context-guide').getAttribute('href')
        if (!guide?.endsWith(`/guides/services-${topic}`)) throw new Error(`Missing ${topic} guide`)
        await page.getByTestId('help-return').click()
        await page.getByTestId('help-drawer').waitFor({ state: 'hidden' })
        if (await field(input).inputValue() !== value) throw new Error(`Opening help cleared the ${topic} draft`)
      }

      await withMockFlags({ allHealthy: true }, async () => {
        await page.getByTestId('services-data-table').getByText(/emby/i).first().waitFor({ timeout: 12000 })
        await capture('guide-services')
        if (desktop) {
          await chooseListMore('view-cards')
          await page.getByTestId('services-cards-grid').waitFor()
          await capture('guide-cards')
          await chooseListMore('view-list')
        }
      }, { urlPath: '/services?q=local.' })

      await withMockFlags(start, async () => {
        await page.getByTestId('onboarding-add-web').waitFor({ timeout: 12000 })
        await capture('guide-welcome')
        await page.getByTestId('onboarding-add-web').click()
        await field('web-backend-url-0').fill('http://127.0.0.1:3000')
        await field('frontend-host-input').fill('app.example.com')
        await page.locator('[data-testid="wizard-submit-btn"]:not([disabled])').waitFor({ timeout: 8000 })
        await resetScroll()
        await capture('guide-website')
        await checkHelp('web', 'frontend-host-input', 'app.example.com')
        await submit.click()
        await page.waitForURL(/\/services(?:\?|$)/, { timeout: 10000 })
        await page.getByTestId('recent-publish-open').waitFor({ timeout: 8000 })
        const copy = page.getByTestId('recent-publish-copy')
        await copy.waitFor({ timeout: 8000 })
        if (!/^https?:\/\/app\.example\.com\/?$/.test(await copy.getAttribute('title'))) {
          throw new Error('Published website has no usable client URL')
        }
        await capture('guide-website-result')
      }, { urlPath: '/' })

      await withMockFlags(start, async () => {
        await page.getByTestId('onboarding-add-port').click({ timeout: 12000 })
        await field('port-listen-port-input').fill('25566')
        await field('port-backend-host-0').fill('127.0.0.1')
        await field('port-backend-port-0').fill('25565')
        await page.locator('[data-testid="wizard-submit-btn"]:not([disabled])').waitFor({ timeout: 8000 })
        await checkHelp('port', 'port-listen-port-input', '25566')
        await resetScroll()
        await capture('guide-game')
        await submit.click()
        await page.waitForURL(/\/services(?:\?|$)/, { timeout: 10000 })
        const recent = page.getByTestId('recent-service-publish')
        await recent.getByTestId('recent-publish-open').waitFor({ timeout: 8000 })
        // A wildcard bind without a known public host does not give players an address.
        const copy = recent.getByTestId('recent-publish-copy')
        if (await copy.count()) {
          const address = await copy.getAttribute('title')
          if (!address?.endsWith(':25566') || /^(0\.0\.0\.0|\[::\]|127\.0\.0\.1|localhost):/.test(address)) {
            throw new Error('An unusable game address was offered for copying')
          }
        } else {
          const message = await page.evaluate(async () => (await import('/src/i18n/index.js')).t('serviceWizard.workbench.publishedWithoutAddress'))
          await recent.getByText(message, { exact: true }).waitFor({ timeout: 5000 })
          if (await page.getByTestId('toast-copy-service-address').count()) throw new Error('Toast offered an unavailable address')
        }
        await capture('guide-game-result')
      }, { urlPath: '/' })
    }
  }
]
