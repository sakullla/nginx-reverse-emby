import { watch } from 'vue'

const gap = 8

function visibleBottom(body, field, rect, bottom) {
  // Forms may have their own sticky actions inside the scrolling body.
  const x = rect.left + rect.width / 2
  let layer = document.elementFromPoint?.(x, bottom - gap)
  while (layer && body.contains(layer) && !layer.contains(field)) {
    const style = getComputedStyle(layer)
    if ((style.position === 'sticky' || style.position === 'fixed') && style.bottom !== 'auto') {
      return Math.min(bottom, layer.getBoundingClientRect().top)
    }
    layer = layer.parentElement
  }
  return bottom
}

function reveal(body, field) {
  if (!body.contains(field) || !field.matches('input, textarea, select, [contenteditable=true]')) return
  const bounds = body.getBoundingClientRect()
  const rect = field.getBoundingClientRect()
  const bottom = visibleBottom(body, field, rect, bounds.bottom) - gap
  const top = bounds.top + gap
  if (bottom <= top) return

  const group = field.closest('.base-field, label')
  const ids = [field.getAttribute('aria-errormessage'), field.getAttribute('aria-describedby')]
  const related = ids.filter(Boolean).join(' ').split(/\s+/).filter(Boolean).map(id => document.getElementById(id))
  related.push(group?.querySelector('[role="alert"]'))
  if (field.getAttribute('aria-invalid') === 'true' && group?.matches('label')) related.push(group)

  let end = rect.bottom
  for (const element of related) {
    if (element && body.contains(element)) end = Math.max(end, element.getBoundingClientRect().bottom)
  }
  // If a long explanation cannot fit, keep the control itself in view.
  const delta = Math.min(end - bottom, rect.top - top)
  if (rect.top < top) body.scrollTop += Math.floor(rect.top - top)
  else if (delta > 0) body.scrollTop += Math.ceil(delta)
}

// A soft keyboard can resize just the visual viewport, after the focus event.
// Adjust only the overlay body, never the page or a parent modal underneath it.
export function useVisibleField(body, backdropStyle) {
  watch(() => backdropStyle.value?.['--overlay-height'], (height, previous) => {
    if (!height || !previous || parseFloat(height) >= parseFloat(previous)) return
    if (body.value && window.visualViewport?.scale === 1) reveal(body.value, document.activeElement)
  }, { flush: 'post' })

  watch(body, (container, _, onCleanup) => {
    if (!container || !window.visualViewport) return
    let observer
    function stop() {
      observer?.disconnect()
    }
    function focus({ target }) {
      stop()
      const refresh = () => {
        const viewport = window.visualViewport
        if (viewport?.scale === 1 && viewport.height < window.innerHeight && document.activeElement === target) {
          reveal(container, target)
        }
      }
      refresh()
      // Validation can appear while the keyboard is already open.
      const group = target.closest('.base-field, label')
      if (group && typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(refresh)
        observer.observe(group)
      }
    }
    container.addEventListener('focusin', focus)
    container.addEventListener('focusout', stop)
    onCleanup(() => {
      stop()
      container.removeEventListener('focusin', focus)
      container.removeEventListener('focusout', stop)
    })
  }, { flush: 'post' })
}
