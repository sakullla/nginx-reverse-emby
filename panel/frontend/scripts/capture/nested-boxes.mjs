// Finds boxes drawn inside an overlay (dialog, drawer, menu, popover).
//
// An overlay is already one raised surface, so its content must not sit in
// further filled or outlined boxes. Controls, code, selectable options and
// notices that need attention are the only exceptions; notices are listed
// separately so they can be reviewed.

const OVERLAYS = [
  '[role="dialog"]',
  '[role="alertdialog"]',
  '[data-testid="base-action-menu-panel"]',
  '[data-testid="list-more-panel"]',
  '[data-testid="services-saved-views-panel"]',
  '[data-testid="topbar-account-menu"]',
  '.base-menu__panel',
  '.base-select__list',
  '.sidebar-flyout'
].join(',')

// Controls and their parts, selectable options, and code.
const CONTROLS = [
  'button', 'input', 'select', 'textarea', 'a[href]', 'summary', 'progress', 'pre', 'code', 'svg', 'canvas',
  'label:has(input, select, textarea)',
  '[role="button"]', '[role="switch"]', '[role="option"]', '[role="radio"]', '[role="radiogroup"]',
  '[role="tab"]', '[role="tablist"]', '[role="listbox"]', '[role="combobox"]', '[role="menuitem"]',
  '[role="group"]:has(> button)', '.topbar__segment', '.traffic-trend-modal__granularity', '.agent-edit__tags',
  '.mcp-picker__row', '[role="progressbar"]', '[role="meter"]', '[role="searchbox"]',
  '.base-segmented', '.base-input', '.base-select', '.base-tags', '.resource-picker__control', '.resource-picker__search',
  '.filter-toolbar__search', '.copy-field', '.cmd-snippet', '.traffic-trend-chart'
].join(',')

const NOTICES = '.base-callout, [role="alert"], [role="status"]'

/** Boxes inside every visible overlay: [{ overlay, selector, notice, width, height, text }] */
export async function findNestedBoxes(page) {
  return page.evaluate(({ overlays, controls, notices }) => {
    const alpha = (color) => {
      const match = /rgba?\(([^)]+)\)|color\([^)]*?\/\s*([\d.]+)\)/.exec(color || '')
      if (!match) return color && color !== 'transparent' ? 1 : 0
      if (match[2] != null) return Number(match[2])
      const parts = match[1].split(/[\s,/]+/).filter(Boolean)
      return parts.length > 3 ? Number(parts[3]) : 1
    }
    const background = (el) => getComputedStyle(el).backgroundColor
    const name = (el) => {
      const id = el.dataset.testid || el.dataset.test
      const cls = typeof el.className === 'string' ? el.className.trim().split(/\s+/)[0] : ''
      return `${el.tagName.toLowerCase()}${cls ? `.${cls}` : ''}${id ? `[${id}]` : ''}`
    }
    const surfaceBehind = (el, root) => {
      for (let node = el.parentElement; node; node = node.parentElement) {
        if (alpha(background(node)) > 0.02) return background(node)
        if (node === root) break
      }
      return ''
    }
    const found = []
    for (const root of document.querySelectorAll(overlays)) {
      if (!root.getClientRects().length || root.parentElement?.closest(overlays)) continue
      for (const el of root.querySelectorAll('*')) {
        if (el.closest(controls) || el.matches(overlays)) continue
        const rect = el.getBoundingClientRect()
        if (rect.width < 96 || rect.height < 24 || !el.textContent.trim()) continue
        const style = getComputedStyle(el)
        if (style.visibility === 'hidden') continue
        const sides = ['Top', 'Right', 'Bottom', 'Left']
          .filter((side) => parseFloat(style[`border${side}Width`]) > 0 && style[`border${side}Style`] !== 'none' && alpha(style[`border${side}Color`]) > 0.02)
        const filled = alpha(style.backgroundColor) > 0.02 && style.backgroundColor !== surfaceBehind(el, root)
        const outlined = sides.length >= 3 || (style.boxShadow !== 'none' && !/^rgba\(0, 0, 0, 0\)[^,]*$/.test(style.boxShadow))
        // The overlay's own panel is the first surface, not a nested box.
        const isPanel = el.matches('.global-search-panel') || (!surfaceBehind(el, root) && !alpha(background(root)))
        if ((!filled && !outlined) || isPanel) continue
        found.push({
          overlay: name(root),
          selector: name(el),
          kind: [filled && 'filled', outlined && 'outlined'].filter(Boolean).join('+'),
          notice: Boolean(el.closest(notices)),
          width: Math.round(rect.width),
          height: Math.round(rect.height),
          text: el.textContent.replace(/\s+/g, ' ').trim().slice(0, 60)
        })
      }
    }
    return found
  }, { overlays: OVERLAYS, controls: CONTROLS, notices: NOTICES })
}
