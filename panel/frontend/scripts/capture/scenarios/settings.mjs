// Capture scenario: sign-in and settings tabs.
import { baseURL, captureLocale } from '../config.mjs'

export const steps = [
  {
    name: 'login',
    order: 10,
    async run({ page, theme, L, capture }) {
      await page.goto(`${baseURL}/login`, { waitUntil: 'domcontentloaded' })
      await page.evaluate(() => localStorage.removeItem('panel_token'))
      await page.reload({ waitUntil: 'domcontentloaded' })
      await page.getByRole('heading', { name: /NRE/ }).waitFor()
      await capture('login')
      await page.getByRole('button', { name: L('连接', 'Connect') }).click()
      await page.getByRole('alert').waitFor()
      await capture('login-error')
      await page.evaluate(({ mode, accent, activeLocale }) => {
        localStorage.setItem('panel_token', 'admin')
        localStorage.setItem('theme', mode)
        localStorage.setItem('theme_accent', accent)
        localStorage.setItem('nre_locale', activeLocale)
      }, { mode: theme.mode, accent: theme.accent, activeLocale: captureLocale })
    }
  },
  {
    name: 'settings',
    order: 900,
    async run({ page, L, capture, open }) {
      await open('/settings', L('系统设置', 'System Settings'))
      await capture('settings')
      for (const tab of [
        { slug: '备份恢复', label: L('备份恢复', 'Backup & Restore') },
        { slug: '网络出口', label: L('网络出口', 'Network Egress') },
        { slug: '告警通知', label: L('告警通知', 'Alert Notifications') },
        { slug: '系统关于', label: L('系统关于', 'About') }
      ]) {
        await page.getByRole('button', { name: tab.label }).click()
        await capture(`settings-${tab.slug}`)
      }
    }
  }
]
