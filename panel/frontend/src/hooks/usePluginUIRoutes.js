import { useQuery } from '@tanstack/vue-query'
import { fetchPluginUIRoutes } from '../api'

export function usePluginUIRoutes(enabled = true) {
  const { data: routes } = useQuery({
    queryKey: ['plugin-ui-routes'],
    queryFn: fetchPluginUIRoutes,
    enabled,
    retry: false
  })

  return { routes }
}

export function pluginChildrenForGroup(routes, group) {
  return (routes || [])
    .filter((route) => route.group === group)
    .map((route) => ({
      label: route.label,
      href: route.href,
      id: route.id
    }))
}
