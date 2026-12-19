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
  it('loads only the requested locale and keeps t() on loaded messages', async () => {
    const i18n = await freshI18n()
    expect(i18n.isLocaleLoaded('zh-CN')).toBe(false)
    expect(i18n.isLocaleLoaded('en-US')).toBe(false)
    expect(i18n.t('common.confirm')).toBe('common.confirm')

    await i18n.loadLocaleMessages('zh-CN')
    expect(i18n.isLocaleLoaded('zh-CN')).toBe(true)
    expect(i18n.isLocaleLoaded('en-US')).toBe(false)
    expect(i18n.t('common.confirm')).toBe('确认')
  })

  it('switches to an unloaded locale after its bundle arrives, persisting at once', async () => {
    const i18n = await freshI18n()
    await i18n.loadLocaleMessages('zh-CN')
    i18n.setLocale('zh-CN', { persist: false })

    expect(i18n.setLocale('en-US')).toBe('en-US')
    expect(localStorage.getItem(i18n.LOCALE_STORAGE_KEY)).toBe('en-US')
    // Still on the loaded locale until the en-US chunk resolves.
    expect(i18n.locale.value).toBe('zh-CN')
    await vi.waitFor(() => expect(i18n.locale.value).toBe('en-US'))
    expect(i18n.isLocaleLoaded('en-US')).toBe(true)
    expect(i18n.t('common.confirm')).toBe('Confirm')
    expect(document.documentElement.lang).toBe('en-US')
  })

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

describe('lazy phrase dictionary', () => {
  it('leaves Chinese untouched until the dictionary loads for en-US', async () => {
    vi.resetModules()
    const dom = await import('./domTranslator.js')
    expect(dom.isPhraseDictionaryLoaded()).toBe(false)
    expect(dom.translateZhText('基础配置')).toBe('基础配置')
    await dom.loadPhraseDictionary()
    expect(dom.isPhraseDictionaryLoaded()).toBe(true)
    expect(dom.translateZhText('基础配置')).toBe('Basic')
  })

  it('switches to en-US only once the phrase dictionary is loaded too', async () => {
    vi.resetModules()
    const dom = await import('./domTranslator.js')
    const i18n = await import('./index.js')
    await i18n.loadLocaleMessages('zh-CN')
    await i18n.loadLocaleMessages('en-US')
    i18n.setLocale('zh-CN', { persist: false })
    expect(dom.isPhraseDictionaryLoaded()).toBe(false)

    i18n.setLocale('en-US', { persist: false })
    expect(i18n.locale.value).toBe('zh-CN')
    await vi.waitFor(() => expect(i18n.locale.value).toBe('en-US'))
    expect(dom.isPhraseDictionaryLoaded()).toBe(true)
    expect(dom.translateZhText('基础配置')).toBe('Basic')
  })
})
