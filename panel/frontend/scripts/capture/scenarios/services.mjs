// Capture scenario: service list and service detail.
export const steps = [
  {
    name: 'services',
    order: 300,
    async run({ page, L, capture, open }) {
      await open('/services', L('还没有服务', 'No services yet'))
      await capture('services')
      await page.locator('[data-testid="services-kind"] [data-value="port"]').click()
      await page.waitForURL(/kind=port/)
      await capture('services-port')
      await open('/rules', L('还没有服务', 'No services yet'))
      await page.waitForURL(/kind=web/)
      await open('/services/12', L('服务 #12', 'Service #12'))
      await capture('services-detail')
    }
  }
]
