import { shallowRef, watch } from 'vue'

export function getViewportBounds() {
  const viewport = window.visualViewport
  // Let the browser handle panning while zoomed in.
  if (viewport?.scale === 1 && viewport.height > 0) {
    const { height, offsetTop: top = 0 } = viewport
    return { top, height, bottom: top + height }
  }
  return { top: 0, height: window.innerHeight, bottom: window.innerHeight }
}

// Fixed panels follow the layout viewport. A phone keyboard may resize just
// the visual viewport, leaving both the focused field and the footer covered.
export function useOverlayViewport(isOpen) {
  const bounds = shallowRef()
  watch(isOpen, (open, _, onCleanup) => {
    const viewport = globalThis.window?.visualViewport
    if (!open || !viewport) return

    function measure() {
      const { top, height } = getViewportBounds()
      bounds.value = { '--overlay-height': `${height}px`, '--overlay-top': `${top}px` }
    }

    measure()
    viewport.addEventListener('resize', measure)
    viewport.addEventListener('scroll', measure)
    onCleanup(() => {
      viewport.removeEventListener('resize', measure)
      viewport.removeEventListener('scroll', measure)
      bounds.value = undefined
    })
  }, { immediate: true })
  return bounds
}
