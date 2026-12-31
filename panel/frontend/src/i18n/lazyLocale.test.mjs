// The app bundles locales and the zh→en phrase dictionary as lazy chunks.
// The vitest setup (./testSetup.js) preloads them, so these tests re-import
// the modules fresh to observe the lazy behaviour.
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

async function freshI18n() {
  vi.resetModules()
  return import('./index.js')
}

afterEach(() => {
  localStorage.clear()
})

describe('lazy locale bundles', () => {
  it('shares one in-flight load and lets the last switch win', async () => {
    const i18n = await freshI18n()
    await i18n.loadLocaleMessages('zh-CN')
    i18n.setLocale('zh-CN', { persist: false })
    const first = i18n.loadLocaleMessages('en-US')
    const second = i18n.loadLocaleMessages('en-US')
    expect(first).toBe(second)

    i18n.setLocale('en-US', { persist: false })
    i18n.setLocale('zh-CN', { persist: false })
    await first
    await nextTick()
    expect(i18n.locale.value).toBe('zh-CN')
  })
})
