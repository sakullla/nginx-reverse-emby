import { beforeEach, describe, expect, it } from 'vitest'
import { readFileSync, readdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { mergeRecentKeys, readRecentKeys, recentStorageKey, resetRecentPicksCache, useRecentPicks } from './recentPicks.js'
import { PICKER_MESSAGES } from './pickerMessages.js'

const here = dirname(fileURLToPath(import.meta.url))

describe('recent picks', () => {
  beforeEach(() => {
    localStorage.clear()
    resetRecentPicksCache()
  })

  it('stores newest first under nre_picker_recent_<kind>, deduplicated and capped at 8', () => {
    const { keys, remember } = useRecentPicks('node')
    for (let index = 0; index < 10; index += 1) remember(`n-${index}`)
    remember('n-5')
    expect(recentStorageKey('node')).toBe('nre_picker_recent_node')
    expect(keys.value).toEqual(['n-5', 'n-9', 'n-8', 'n-7', 'n-6', 'n-4', 'n-3', 'n-2'])
    expect(readRecentKeys('node')).toEqual(keys.value)
    // Another picker of the same kind shares the list.
    expect(useRecentPicks('node').keys.value).toEqual(keys.value)
  })

  it('ignores corrupt storage and invalid keys', () => {
    localStorage.setItem(recentStorageKey('relay_listener'), '{not json')
    expect(readRecentKeys('relay_listener')).toEqual([])
    localStorage.setItem(recentStorageKey('relay_listener'), JSON.stringify([3, '', null, { id: 1 }, 'x']))
    expect(readRecentKeys('relay_listener')).toEqual([3, 'x'])
    expect(mergeRecentKeys([1, 2], [2, 3])).toEqual([3, 2, 1])
  })
})

describe('picker styling and copy', () => {
  it('uses theme tokens only: no hard-coded colors in picker components', () => {
    const files = readdirSync(here).filter((name) => name.endsWith('.vue'))
    expect(files).toEqual(expect.arrayContaining(['ResourcePicker.vue', 'VirtualList.vue', 'NodePicker.vue', 'RelayListenerPicker.vue']))
    for (const name of files) {
      const source = readFileSync(join(here, name), 'utf8')
      const style = source.slice(source.indexOf('<style'))
      expect(style, name).not.toMatch(/#[0-9a-fA-F]{3,8}\b/)
      expect(style, name).not.toMatch(/\b(?:rgb|rgba|hsl|hsla)\(/)
    }
  })

  it('has every message in both locales', () => {
    expect(Object.keys(PICKER_MESSAGES['en-US']).sort()).toEqual(Object.keys(PICKER_MESSAGES['zh-CN']).sort())
  })
})
