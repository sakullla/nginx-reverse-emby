import { describe, expect, it } from 'vitest'
import zhCNMessages from '../i18n/locales/zh-CN'
import enUSMessages from '../i18n/locales/en-US'

// Every translatable key must exist in both locales: a key present only in
// one locale renders as a raw key (or falls back to the other language) for
// users of the other locale. Paths are arrays because some keys contain dots.
function leafPaths(messages, prefix = []) {
  return Object.entries(messages || {}).flatMap(([key, value]) => {
    const path = [...prefix, key]
    if (value && typeof value === 'object' && !Array.isArray(value)) return leafPaths(value, path)
    return [JSON.stringify(path)]
  })
}

function readable(paths) {
  return paths.map((path) => JSON.parse(path).join('.')).sort()
}

describe('zh-CN and en-US locale parity', () => {
  const zhKeys = new Set(leafPaths(zhCNMessages))
  const enKeys = new Set(leafPaths(enUSMessages))

  it('defines every zh-CN key in en-US', () => {
    expect(readable([...zhKeys].filter((key) => !enKeys.has(key)))).toEqual([])
  })

  it('defines every en-US key in zh-CN', () => {
    expect(readable([...enKeys].filter((key) => !zhKeys.has(key)))).toEqual([])
  })

  it('uses the same value type for every shared key', () => {
    const mismatched = [...zhKeys]
      .filter((key) => enKeys.has(key))
      .filter((key) => {
        const path = JSON.parse(key)
        const zh = path.reduce((node, part) => node?.[part], zhCNMessages)
        const en = path.reduce((node, part) => node?.[part], enUSMessages)
        return typeof zh !== typeof en || Array.isArray(zh) !== Array.isArray(en)
      })
    expect(readable(mismatched)).toEqual([])
  })

  it('has a non-trivial key set', () => {
    expect(zhKeys.size).toBeGreaterThan(500)
    expect(zhKeys.size).toBe(enKeys.size)
  })
})
