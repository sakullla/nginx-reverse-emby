import { useViewToggle } from '../../composables/useViewToggle'

// Plugin lists default to compact rows; an explicitly stored card/list choice
// is kept so existing preferences survive the redesign.
export function usePluginListView(pageKey) {
  let stored = null
  try {
    stored = window.localStorage.getItem(`view:${pageKey}`)
  } catch {
    stored = null
  }
  const { view } = useViewToggle(pageKey)
  if (stored == null) view.value = 'list'
  return { view }
}
