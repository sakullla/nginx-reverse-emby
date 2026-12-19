import { nextTick, onBeforeUnmount, onMounted, onUpdated, ref, watch } from 'vue'
import { locale, registerLocalePreparer } from './index'

// The zh→en phrase dictionary is only needed for en-US, so it is a separate
// chunk loaded on demand. dictionaryVersion lets computed callers of
// translateZhText re-run once it arrives.
let ZH_TO_EN_EXACT = null
let ZH_TO_EN_PATTERNS = []
let dictionaryLoad = null
const dictionaryVersion = ref(0)

export function isPhraseDictionaryLoaded() {
  return ZH_TO_EN_EXACT !== null
}

/** Register the phrase dictionary directly (tests and preloading). */
export function registerPhraseDictionary(dictionary) {
  if (!dictionary || typeof dictionary !== 'object') return
  ZH_TO_EN_EXACT = dictionary.ZH_TO_EN_EXACT || {}
  ZH_TO_EN_PATTERNS = Array.isArray(dictionary.ZH_TO_EN_PATTERNS) ? dictionary.ZH_TO_EN_PATTERNS : []
  dictionaryVersion.value += 1
}

/** Load the phrase dictionary once; resolves when translateZhText can use it. */
export function loadPhraseDictionary() {
  if (ZH_TO_EN_EXACT) return Promise.resolve()
  if (!dictionaryLoad) {
    dictionaryLoad = import('./phraseDictionary.js')
      .then((module) => registerPhraseDictionary(module))
      .catch((error) => {
        dictionaryLoad = null
        throw error
      })
  }
  return dictionaryLoad
}

// Switching to en-US (setLocale/prepareLocale) waits for the dictionary.
registerLocalePreparer({
  isReady: (code) => code !== 'en-US' || isPhraseDictionaryLoaded(),
  prepare: (code) => (code === 'en-US' ? loadPhraseDictionary() : undefined)
})

if (locale.value === 'en-US') loadPhraseDictionary().catch(() => {})
watch(locale, (next) => {
  if (next === 'en-US') loadPhraseDictionary().catch(() => {})
})

const CJK_RE = /[\u4e00-\u9fff]/
const TRANSLATABLE_ATTRS = ['placeholder', 'title', 'aria-label', 'alt']
const SKIP_ELEMENT_TAGS = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT'])
const SKIP_TEXT_TAGS = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'NOSCRIPT'])

export function translateZhText(raw) {
  // Track the dictionary so computed callers update once it loads.
  void dictionaryVersion.value
  if (typeof raw !== 'string' || !CJK_RE.test(raw)) return raw
  if (!ZH_TO_EN_EXACT) return raw
  const match = raw.match(/^(\s*)([\s\S]*?)(\s*)$/)
  if (!match) return raw
  const [, leading, core, trailing] = match
  if (!core) return raw
  const normalized = core.replace(/\s+/g, ' ')

  const exact = ZH_TO_EN_EXACT[normalized]
  if (exact !== undefined) {
    return `${leading}${exact}${trailing}`
  }

  for (const { re, fn } of ZH_TO_EN_PATTERNS) {
    const m = normalized.match(re)
    if (m) {
      return `${leading}${fn(...m)}${trailing}`
    }
  }

  return raw
}

function shouldSkipElement(el) {
  if (!el || el.nodeType !== 1) return false
  if (el.hasAttribute && el.hasAttribute('data-i18n-ignore')) return true
  return SKIP_ELEMENT_TAGS.has(el.tagName)
}

function shouldSkipTextParent(el) {
  if (!el || el.nodeType !== 1) return false
  if (el.hasAttribute && el.hasAttribute('data-i18n-ignore')) return true
  return SKIP_TEXT_TAGS.has(el.tagName)
}

export function createDomTranslator(rootEl) {
  const textOriginals = new WeakMap()
  const textLastWritten = new WeakMap()
  const trackedTextNodes = new Set()

  const attrOriginals = new WeakMap()
  const attrLastWritten = new WeakMap()
  const trackedElements = new Set()

  let observer = null
  let isApplying = false
  let disposed = false

  function processTextNode(node) {
    if (!node || node.nodeType !== 3) return
    const parent = node.parentElement
    if (parent && shouldSkipTextParent(parent)) return

    const current = node.nodeValue || ''
    const lastWritten = textLastWritten.get(node)
    if (lastWritten !== undefined && current === lastWritten) {
      return
    }

    if (!CJK_RE.test(current)) {
      if (lastWritten !== undefined) {
        textOriginals.delete(node)
        textLastWritten.delete(node)
        trackedTextNodes.delete(node)
      }
      return
    }

    const translated = translateZhText(current)
    if (translated !== current) {
      textOriginals.set(node, current)
      textLastWritten.set(node, translated)
      trackedTextNodes.add(node)
      node.nodeValue = translated
    }
  }

  function processElementAttrs(el) {
    if (!el || el.nodeType !== 1 || shouldSkipElement(el)) return
    for (const attr of TRANSLATABLE_ATTRS) {
      if (!el.hasAttribute(attr)) continue
      const current = el.getAttribute(attr)
      if (current == null) continue

      let writtenMap = attrLastWritten.get(el)
      if (writtenMap && writtenMap.get(attr) === current) continue

      if (!CJK_RE.test(current)) {
        if (writtenMap && writtenMap.has(attr)) {
          writtenMap.delete(attr)
          attrOriginals.get(el)?.delete(attr)
        }
        continue
      }

      const translated = translateZhText(current)
      if (translated !== current) {
        let origMap = attrOriginals.get(el)
        if (!origMap) {
          origMap = new Map()
          attrOriginals.set(el, origMap)
        }
        if (!writtenMap) {
          writtenMap = new Map()
          attrLastWritten.set(el, writtenMap)
        }
        origMap.set(attr, current)
        writtenMap.set(attr, translated)
        trackedElements.add(el)
        el.setAttribute(attr, translated)
      }
    }
  }

  function translateSubtree(node) {
    if (!node) return
    if (node.nodeType === 3) {
      processTextNode(node)
      return
    }
    if (node.nodeType !== 1) return
    if (shouldSkipElement(node)) return

    processElementAttrs(node)
    const children = node.childNodes
    for (let i = 0; i < children.length; i += 1) {
      translateSubtree(children[i])
    }
  }

  function restoreAll() {
    isApplying = true
    try {
      for (const node of trackedTextNodes) {
        if (!node.isConnected) continue
        const orig = textOriginals.get(node)
        const last = textLastWritten.get(node)
        if (orig !== undefined && node.nodeValue === last) {
          node.nodeValue = orig
        }
      }
      trackedTextNodes.clear()

      for (const el of trackedElements) {
        if (!el.isConnected) continue
        const origMap = attrOriginals.get(el)
        const writtenMap = attrLastWritten.get(el)
        if (!origMap || !writtenMap) continue
        for (const [attr, origVal] of origMap.entries()) {
          if (el.getAttribute(attr) === writtenMap.get(attr)) {
            el.setAttribute(attr, origVal)
          }
        }
        origMap.clear()
        writtenMap.clear()
      }
      trackedElements.clear()
    } finally {
      isApplying = false
    }
  }

  function untrackNode(node) {
    if (!node) return
    if (node.nodeType === 3) {
      trackedTextNodes.delete(node)
      textOriginals.delete(node)
      textLastWritten.delete(node)
      return
    }
    if (node.nodeType !== 1) return
    trackedElements.delete(node)
    attrOriginals.delete(node)
    attrLastWritten.delete(node)
    const children = node.childNodes
    for (let i = 0; i < children.length; i += 1) {
      untrackNode(children[i])
    }
  }

  function pruneDisconnected() {
    for (const node of trackedTextNodes) {
      if (!node.isConnected) {
        trackedTextNodes.delete(node)
        textOriginals.delete(node)
        textLastWritten.delete(node)
      }
    }
    for (const el of trackedElements) {
      if (!el.isConnected) {
        trackedElements.delete(el)
        attrOriginals.delete(el)
        attrLastWritten.delete(el)
      }
    }
  }

  function ensureObserver() {
    if (observer || typeof MutationObserver === 'undefined' || !rootEl) return
    observer = new MutationObserver((mutations) => {
      if (isApplying || locale.value !== 'en-US') return
      isApplying = true
      try {
        for (const m of mutations) {
          if (m.type === 'characterData') {
            processTextNode(m.target)
          } else if (m.type === 'attributes') {
            processElementAttrs(m.target)
          } else if (m.type === 'childList') {
            for (const removed of m.removedNodes) {
              if (!removed.isConnected) {
                untrackNode(removed)
              }
            }
            for (const added of m.addedNodes) {
              translateSubtree(added)
            }
          }
        }
        if (trackedTextNodes.size > 500 || trackedElements.size > 500) {
          pruneDisconnected()
        }
      } finally {
        isApplying = false
      }
    })
    observer.observe(rootEl, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: TRANSLATABLE_ATTRS
    })
  }

  function stopObserver() {
    if (observer) {
      observer.disconnect()
      observer = null
    }
  }

  function apply(activeLocale = locale.value) {
    if (!rootEl) return
    if (activeLocale !== 'en-US') {
      stopObserver()
      restoreAll()
      return
    }
    if (!isPhraseDictionaryLoaded()) {
      loadPhraseDictionary().then(() => {
        if (!disposed && locale.value === 'en-US') apply('en-US')
      }, () => {})
      return
    }
    isApplying = true
    try {
      pruneDisconnected()
      translateSubtree(rootEl)
    } finally {
      isApplying = false
    }
    ensureObserver()
  }

  function disconnect() {
    disposed = true
    stopObserver()
    restoreAll()
  }

  function getTrackedCounts() {
    return {
      textNodes: trackedTextNodes.size,
      elements: trackedElements.size
    }
  }

  return { apply, disconnect, pruneDisconnected, getTrackedCounts }
}

export function useAutoI18n(targetRef) {
  let translator = null
  let boundEl = null

  function sync() {
    const el = targetRef?.value || null
    if (el !== boundEl) {
      translator?.disconnect()
      translator = el ? createDomTranslator(el) : null
      boundEl = el
    }
    translator?.apply(locale.value)
  }

  onMounted(() => {
    sync()
  })

  onUpdated(() => {
    if (locale.value === 'en-US') {
      sync()
    }
  })

  watch(
    [targetRef, locale],
    async () => {
      await nextTick()
      sync()
    }
  )

  onBeforeUnmount(() => {
    translator?.disconnect()
    translator = null
    boundEl = null
  })
}

export function installDocumentI18n(rootEl) {
  if (typeof document === 'undefined') return () => {}
  const target = rootEl || document.body
  if (!target) return () => {}
  const translator = createDomTranslator(target)
  translator.apply(locale.value)
  const stopWatch = watch(locale, async (next) => {
    await nextTick()
    translator.apply(next)
  })
  return () => {
    stopWatch()
    translator.disconnect()
  }
}
