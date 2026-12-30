import { nextTick, ref, watch } from 'vue'
import { getViewportBounds } from './useOverlayViewport'

const ITEM_SELECTOR = ['menuitem', 'menuitemradio', 'menuitemcheckbox']
  .map((role) => `[role="${role}"]:not(:disabled)`)
  .join(', ')

// The compact row menu stays in its row, while table menus escape clipping
// through Teleport. Both use the same keyboard and viewport behavior.
// Single choices (menuitemradio) and toggles (menuitemcheckbox) take part in
// arrow-key navigation like plain items.
export function useActionMenu({ root, trigger, panel, props, emit, teleported = false }) {
  const open = ref(false)
  const panelStyle = ref()
  let anchorRect = null

  function triggerButton() {
    return trigger.value?.$el || trigger.value
  }

  function place() {
    const anchor = triggerButton()
    const menu = panel.value
    if (!open.value || !anchor || !menu) return
    const rect = anchor.getBoundingClientRect()
    anchorRect = rect
    const bounds = getViewportBounds()
    const content = anchor.closest('.content, .modal__body, .drawer__body')
    const area = content?.getBoundingClientRect()
    const margin = 8
    const gap = 4
    let top = bounds.top + margin
    let bottom = bounds.bottom - margin
    if (!teleported && area?.height) {
      top = Math.max(top, area.top + margin)
      bottom = Math.min(bottom, area.bottom - margin)
      const bar = content.querySelector('.bulk-action-bar')
      const toolbar = bar?.getBoundingClientRect()
      if (toolbar?.height && !bar.contains(anchor) && toolbar.top >= rect.bottom) {
        bottom = Math.min(bottom, toolbar.top - margin)
      }
    }
    const above = rect.top - gap - top
    const below = bottom - rect.bottom - gap
    const flip = below < menu.scrollHeight && above > below
    const width = menu.offsetWidth
    const left = props.align === 'start' ? rect.left : rect.right - width
    const boundedLeft = Math.max(margin, Math.min(left, window.innerWidth - width - margin))
    const origin = teleported ? { left: 0, top: 0, bottom: window.innerHeight } : root.value.getBoundingClientRect()
    panelStyle.value = {
      left: `${Math.round(boundedLeft - origin.left)}px`,
      right: 'auto',
      top: flip ? 'auto' : `${Math.round(rect.bottom - origin.top + gap)}px`,
      bottom: flip ? `${Math.round(origin.bottom - rect.top + gap)}px` : 'auto',
      maxHeight: `${Math.max(48, Math.floor(flip ? above : below))}px`
    }
  }

  function enabledItems() {
    return Array.from(panel.value?.querySelectorAll(ITEM_SELECTOR) || [])
  }

  function focusAt(index) {
    const items = enabledItems()
    const menu = panel.value
    if (!items.length || !menu) return
    const item = items[((index % items.length) + items.length) % items.length]
    item.focus({ preventScroll: true })
    if (item.offsetTop < menu.scrollTop) menu.scrollTop = item.offsetTop
    const bottom = item.offsetTop + item.offsetHeight
    if (bottom > menu.scrollTop + menu.clientHeight) menu.scrollTop = bottom - menu.clientHeight
  }

  async function openMenu(focus = 'first') {
    if (props.disabled || !props.items.length || open.value) return
    open.value = true
    emit('open')
    await nextTick()
    place()
    await nextTick()
    if (open.value) focusAt(focus === 'last' ? -1 : 0)
  }

  function closeMenu({ restoreFocus = false } = {}) {
    if (!open.value) return
    open.value = false
    anchorRect = null
    emit('close')
    if (restoreFocus) triggerButton()?.focus({ preventScroll: true })
  }

  function toggle() {
    if (open.value) closeMenu()
    else openMenu()
  }

  function choose(item) {
    if (!open.value || item.disabled) return
    closeMenu({ restoreFocus: true })
    emit('select', item)
  }

  function onKeydown(event) {
    if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return
    if (event.key === 'Escape' && open.value) {
      event.preventDefault()
      event.stopPropagation()
      closeMenu({ restoreFocus: true })
      return
    }
    if (event.key === 'Tab' && open.value) {
      // Continue native focus traversal from the trigger, even for Teleport.
      closeMenu({ restoreFocus: true })
      return
    }
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
    event.preventDefault()
    event.stopPropagation()
    if (!open.value) {
      openMenu(event.key === 'ArrowUp' || event.key === 'End' ? 'last' : 'first')
      return
    }
    const current = enabledItems().indexOf(document.activeElement)
    if (event.key === 'Home') focusAt(0)
    else if (event.key === 'End') focusAt(-1)
    else if (current === -1) focusAt(event.key === 'ArrowUp' ? -1 : 0)
    else focusAt(current + (event.key === 'ArrowDown' ? 1 : -1))
  }

  function contains(target) {
    return root.value?.contains(target) || panel.value?.contains(target)
  }

  function onFocusOut(event) {
    if (event.relatedTarget && !contains(event.relatedTarget)) closeMenu()
  }
  function onOutside(event) {
    if (!contains(event.target)) closeMenu()
  }
  function onScroll(event) {
    // Only scrolling an ancestor can move the trigger. Other lists, the
    // sidebar and the menu's own scroll area can move independently.
    if (!(event.target instanceof Node) || !event.target.contains(root.value)) return
    // The browser may scroll the trigger into view before a click, but
    // deliver that scroll event only after the new menu has been placed.
    if (anchorRect?.height) {
      const rect = triggerButton()?.getBoundingClientRect()
      if (rect?.top === anchorRect.top && rect.left === anchorRect.left) return
    }
    closeMenu()
  }

  // Long lists can mount hundreds of menus. Only the open one needs listeners.
  watch(open, (visible, _, onCleanup) => {
    if (!visible) return
    document.addEventListener('pointerdown', onOutside, true)
    document.addEventListener('mousedown', onOutside, true)
    document.addEventListener('scroll', onScroll, true)
    window.addEventListener('resize', place)
    window.visualViewport?.addEventListener('resize', place)
    onCleanup(() => {
      document.removeEventListener('pointerdown', onOutside, true)
      document.removeEventListener('mousedown', onOutside, true)
      document.removeEventListener('scroll', onScroll, true)
      window.removeEventListener('resize', place)
      window.visualViewport?.removeEventListener('resize', place)
    })
  })
  watch(() => [props.items, props.disabled], () => {
    if (!props.items.length || props.disabled) closeMenu()
    else if (open.value) nextTick(place)
  })

  return { open, panelStyle, openMenu, closeMenu, toggle, choose, onKeydown, onFocusOut }
}
