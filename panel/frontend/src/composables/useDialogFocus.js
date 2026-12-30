import { computed, watch } from 'vue'
import { useModalStack } from './useModalStack'
import { useOverlayViewport } from './useOverlayViewport'

const CONTROLS = 'a[href], button, input:not([type=hidden]), select, textarea, summary, [contenteditable=true], [tabindex]'

function canTabTo(element) {
  if (element.tabIndex < 0 && !element.isContentEditable) return false
  if (element.matches(':disabled') || element.closest('[inert], [hidden], [aria-hidden=true]')) return false
  if (element.checkVisibility) return element.checkVisibility({ checkVisibilityCSS: true })
  for (let node = element; node; node = node.parentElement) {
    const style = getComputedStyle(node)
    if (style.display === 'none' || style.visibility === 'hidden') return false
  }
  return true
}

export function getTabStops(root) {
  return root ? Array.from(root.querySelectorAll(CONTROLS)).filter(canTabTo) : []
}

// Preserve native tab order within the panel. Only intervene at its edges,
// including the first Tab after the panel itself received focus.
export function trapTab(event, root) {
  if (!root || event.defaultPrevented) return
  const stops = getTabStops(root)
  const first = stops[0]
  const last = stops.at(-1)
  const active = document.activeElement
  const entering = active === root || !root.contains(active)
  if (entering || !first || active === (event.shiftKey ? first : last)) {
    event.preventDefault()
    const target = (event.shiftKey ? last : first) || root
    target.focus()
  }
}

export function restoreDialogOpener(opener) {
  if (!(opener instanceof HTMLElement)) return
  // A responsive shell may have relocated the trigger to a different toolbar.
  const target = !opener.isConnected && opener.id && opener.getAttribute('aria-haspopup') === 'dialog'
    ? document.getElementById(opener.id)
    : opener
  if (target?.isConnected) target.focus({ preventScroll: true })
}

export function useDialogFocus({ name, open, panel, initialFocus, onEscape }) {
  const { depth, register, unregister, isTopModal } = useModalStack(name)
  const viewport = useOverlayViewport(open)
  const backdropStyle = computed(() => ({
    ...viewport.value,
    zIndex: depth.value > 0 ? `calc(var(--z-modal) + ${depth.value * 10})` : undefined
  }))

  function onKeydown(event) {
    if (!isTopModal() || event.defaultPrevented || event.isComposing || event.keyCode === 229) return
    if (event.key === 'Escape') {
      event.preventDefault()
      if (!event.repeat) onEscape()
    } else if (event.key === 'Tab') {
      trapTab(event, panel.value)
    }
  }

  watch(open, (visible, _, onCleanup) => {
    if (!visible) return
    const opener = document.activeElement
    register()
    document.addEventListener('keydown', onKeydown)
    // Give a field with its own autofocus priority.
    const timer = setTimeout(() => {
      if (isTopModal() && panel.value && !panel.value.contains(document.activeElement)) {
        const target = initialFocus?.value || panel.value
        target.focus({ preventScroll: true })
      }
    }, 0)

    onCleanup(() => {
      clearTimeout(timer)
      document.removeEventListener('keydown', onKeydown)
      const restore = isTopModal()
      unregister()
      if (restore) restoreDialogOpener(opener)
    })
  }, { immediate: true })

  return backdropStyle
}
