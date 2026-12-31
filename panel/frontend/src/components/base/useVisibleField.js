import { watch } from 'vue'

// Some mobile keyboards resize only the visual viewport, after the field has
// already received focus. The overlay follows it, but its scroll position stays.
export function useVisibleField(body, backdropStyle) {
  watch(() => backdropStyle.value?.['--overlay-height'], (height, previous) => {
    if (!height || !previous || parseFloat(height) >= parseFloat(previous)) return
    const field = document.activeElement
    if (!body.value?.contains(field) || !field.matches('input, textarea, select, [contenteditable=true]')) return
    const bounds = body.value.getBoundingClientRect()
    const rect = field.getBoundingClientRect()
    if (rect.top < bounds.top || rect.bottom > bounds.bottom) {
      field.scrollIntoView?.({ block: 'nearest', inline: 'nearest', behavior: 'instant' })
    }
  }, { flush: 'post' })
}
