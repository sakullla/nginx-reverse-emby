import { describe, expect, it } from 'vitest'
import { setLocale, t } from './index'
import zhCNMessages, { localeModuleNames as zhModuleNames } from './locales/zh-CN'
import enUSMessages, { localeModuleNames as enModuleNames } from './locales/en-US'
import { CJK_RE } from '../test/zeroLeak'

// Native autonyms intentionally written in Chinese inside the en-US bundle.
const ALLOWED_EN_CJK_KEYS = new Set([
  'language.zhCN',
  'language.zhCNFull'
])

function collectLeafEntries(obj, prefix = []) {
  const entries = new Map()
  for (const [key, value] of Object.entries(obj || {})) {
    const nextPath = [...prefix, key]
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      for (const [childKey, childValue] of collectLeafEntries(value, nextPath)) {
        entries.set(childKey, childValue)
      }
    } else {
      entries.set(nextPath.join('.'), value)
    }
  }
  return entries
}

describe('i18n zh-CN / en-US symmetry and zero Chinese leak', () => {
  it('has identical module lists and 100% symmetric leaf keys between zh-CN and en-US', () => {
    expect(zhModuleNames).toEqual(enModuleNames)

    const zhLeaves = collectLeafEntries(zhCNMessages)
    const enLeaves = collectLeafEntries(enUSMessages)

    const missingInEn = [...zhLeaves.keys()].filter((key) => !enLeaves.has(key))
    const missingInZh = [...enLeaves.keys()].filter((key) => !zhLeaves.has(key))

    expect(missingInEn).toEqual([])
    expect(missingInZh).toEqual([])
  })

  it('contains zero leaked Chinese characters in en-US strings (excluding language autonyms)', () => {
    const enLeaves = collectLeafEntries(enUSMessages)
    const leaks = []
    for (const [key, value] of enLeaves.entries()) {
      if (ALLOWED_EN_CJK_KEYS.has(key)) continue
      if (typeof value === 'string' && CJK_RE.test(value)) {
        leaks.push(`${key}: ${value}`)
      }
    }
    expect(leaks).toEqual([])
  })

  it('resolves pipe-delimited English plurals for both params.count and explicit pluralChoice argument', () => {
    setLocale('en-US', { persist: false })
    try {
      expect(t('overview.health.servicesSummary', { healthy: 473, issues: 1 }, 1)).toBe('473 healthy · 1 issue')
      expect(t('overview.health.servicesSummary', { healthy: 473, issues: 86 }, 86)).toBe('473 healthy · 86 issues')
      expect(t('overview.health.syncing', { count: 1 })).toBe('Syncing on 1 node')
      expect(t('overview.health.syncing', { count: 3 })).toBe('Syncing on 3 nodes')
    } finally {
      setLocale('zh-CN', { persist: false })
    }
  })
})
