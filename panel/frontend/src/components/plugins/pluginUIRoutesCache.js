// Plugin UI routes through the shared ['plugin-ui-routes'] query (the one the
// Sidebar and BottomNav read), so plugin pages reuse the cached list instead
// of sending a second GET /plugin-ui-routes. Without a query client (pages
// mounted alone in tests) it falls back to one direct request.
import { inject } from 'vue'
import { fetchPluginUIRoutes } from '../../api'

export const PLUGIN_UI_ROUTES_QUERY_KEY = ['plugin-ui-routes']

/** Call during setup; returns an async loader resolving to a route array. */
export function usePluginUIRoutesLoader() {
  const queryClient = inject('VUE_QUERY_CLIENT', null)
  return async function loadPluginUIRoutes({ fresh = false } = {}) {
    if (typeof fetchPluginUIRoutes !== 'function') return []
    try {
      const routes = queryClient
        ? await queryClient.fetchQuery({
          queryKey: PLUGIN_UI_ROUTES_QUERY_KEY,
          queryFn: fetchPluginUIRoutes,
          staleTime: fresh ? 0 : 30_000,
          retry: false
        })
        : await fetchPluginUIRoutes()
      return Array.isArray(routes) ? routes : []
    } catch {
      return []
    }
  }
}
