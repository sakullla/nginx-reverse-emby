import { QueryClient } from '@tanstack/vue-query'

/**
 * Query defaults for the panel (ADR-7):
 * - staleTime 30s: data mounted again within 30s is served from cache;
 * - refetchOnWindowFocus off: switching tabs does not refetch every query;
 * - retry 1: one retry instead of three on a failing endpoint.
 * Large-list hooks additionally opt into shallow: true.
 */
export const PANEL_QUERY_DEFAULTS = Object.freeze({
  staleTime: 30_000,
  refetchOnWindowFocus: false,
  retry: 1
})

export function createPanelQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { ...PANEL_QUERY_DEFAULTS }
    }
  })
}
