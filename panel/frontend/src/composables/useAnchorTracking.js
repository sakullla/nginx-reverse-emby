import { onBeforeUnmount, watch } from 'vue'

// Keeps a fixed-position popup attached to its anchor while it is open. Scroll
// and resize events miss the other reasons an anchor moves: a hint or an error
// appearing in the form, or a centred dialog changing its height.
export function useAnchorTracking(open, getAnchor, reposition) {
  if (typeof requestAnimationFrame !== 'function') return
  let frame = 0

  function stop() {
    cancelAnimationFrame(frame)
    frame = 0
  }

  function start() {
    stop()
    let last = null
    const check = () => {
      const rect = getAnchor()?.getBoundingClientRect?.()
      if (rect) {
        // Compare with the last placement, so that slow movement adds up.
        const moved = last && ['top', 'left', 'width', 'height'].some((key) => Math.abs(rect[key] - last[key]) >= 0.5)
        if (!last || moved) last = rect
        if (moved) reposition()
      }
      frame = requestAnimationFrame(check)
    }
    check()
  }

  watch(open, (visible) => (visible ? start() : stop()))
  onBeforeUnmount(stop)
}
