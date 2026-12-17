import { afterEach, beforeEach } from 'vitest'
import { setLocale } from '../i18n'

/**
 * Zero-leak helpers for en-US rendering tests.
 *
 *   import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'
 *   useEnglishLocale()
 *   it('renders without Chinese', () => {
 *     const wrapper = mount(MyView)
 *     expect(collectLeakedChinese(wrapper.element)).toEqual([])
 *     expect(collectLeakedChinese(document.body)).toEqual([]) // teleported dialogs
 *   })
 */
export const CJK_RE = /[\u4e00-\u9fff]/

const CHECKED_ATTRIBUTES = ['placeholder', 'title', 'aria-label', 'alt']

/**
 * Walk text nodes and user-facing attributes below `rootEl` and return every
 * string that still contains CJK characters. The language switcher's own
 * "中文" option (marked with data-locale="zh-CN") is allowed, as is anything
 * inside an element marked data-i18n-ignore (user data, raw logs).
 */
export function collectLeakedChinese(rootEl, { attributes = CHECKED_ATTRIBUTES } = {}) {
  const leaks = []
  if (!rootEl) return leaks

  const walk = (node) => {
    if (!node) return
    if (node.nodeType === 3) {
      const parent = node.parentElement
      if (parent && (parent.closest('[data-locale="zh-CN"]') || parent.closest('[data-i18n-ignore]'))) return
      const text = (node.nodeValue || '').trim()
      if (text && CJK_RE.test(text)) leaks.push(`text: ${text}`)
      return
    }
    if (node.nodeType !== 1) return
    if (node.tagName === 'SCRIPT' || node.tagName === 'STYLE') return
    if (node.hasAttribute('data-i18n-ignore')) return

    for (const attr of attributes) {
      if (node.getAttribute('data-locale') === 'zh-CN' && attr === 'title') continue
      const value = (node.getAttribute(attr) || '').trim()
      if (value && CJK_RE.test(value)) leaks.push(`${attr}: ${value}`)
    }
    for (const child of node.childNodes) walk(child)
  }

  walk(rootEl.element || rootEl)
  return leaks
}

/** Switch to en-US for each test in the current suite and restore zh-CN after. */
export function useEnglishLocale() {
  beforeEach(() => {
    setLocale('en-US', { persist: false })
  })
  afterEach(() => {
    setLocale('zh-CN', { persist: false })
  })
}
