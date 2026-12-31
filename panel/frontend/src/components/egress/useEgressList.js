import { computed, ref, watch } from 'vue'
import { useListFilterUrl } from '../../composables/useListFilterUrl'
import { useOptionalRouter } from '../../composables/useOptionalRouter'
import { parseIdQuery } from '../../hooks/useIdSearch'
import { useI18n } from '../../i18n'
import { resolveEgressServiceLinks } from '../relay/serviceReferences'
import { serviceImpactCount } from '../../utils/agentHelpers'
import { parseProxyAddress, safeProxyText } from './proxyAddress'

export function egressType(type) {
  const key = String(type || '').toLowerCase()
  if (key === 'direct') return 'direct'
  if (key.startsWith('socks')) return 'socks'
  if (key === 'http' || key === 'https') return 'http'
  return 'unknown'
}

export function useEgressList(profiles, loading) {
  const { t, locale } = useI18n()
  const router = useOptionalRouter()
  const route = { get query() { return router?.currentRoute?.value?.query || {} } }
  const hasOrigin = computed(() => Boolean(route.query.service_id))
  const { values, setValue } = useListFilterUrl({
    route,
    router: router || { replace() {} },
    schema: {
      search: { key: 'search', type: 'string', baseline: '', validate: raw => raw === safeSearch(raw) },
      status: { key: 'status', type: 'enum', values: ['enabled', 'disabled'], baseline: 'all' },
      type: { key: 'type', type: 'enum', values: ['socks', 'http', 'direct'], baseline: '' },
      sort: { key: 'sort', type: 'enum', values: ['name', '-revision', '-id'], baseline: '' },
      page: { key: 'page', type: 'string', validate: raw => /^[1-9]\d{0,6}$/.test(raw), baseline: '1' }
    }
  })

  const start = ref(null)
  const pageSize = 20
  const page = computed(() => Number(values.page))
  const search = computed(() => safeSearch(values.search))
  const sortOptions = computed(() => [
    { value: '', label: t('infra.common.sortDefault') },
    { value: 'name', label: t('infra.common.sortName') },
    { value: '-revision', label: t('infra.egress.sortRevision') },
    { value: '-id', label: t('infra.relay.sortNewest') }
  ])
  const shortcuts = computed(() => [
    { key: 'type', id: 'direct', value: 'direct', label: t('infra.egress.types.direct'), icon: 'i-ph-arrow-up-right' },
    { key: 'type', id: 'socks', value: 'socks', label: 'SOCKS', icon: 'i-ph-plugs-connected' },
    { key: 'type', id: 'http', value: 'http', label: 'HTTP', icon: 'i-ph-globe' }
  ])

  const rows = computed(() => profiles.value.map(profile => {
    const type = egressType(profile.type)
    const proxy = type === 'direct' ? null : parseProxyAddress(profile.proxy_url)
    return {
      profile,
      type,
      name: safeProxyText(profile.name) || t('infra.egress.fallbackName', { id: profile.id }),
      description: safeProxyText(profile.description),
      label: t('infra.egress.types.' + (profile.type === 'socks5' ? 'socks5' : type)),
      address: proxy?.address || '',
      authenticated: Boolean(proxy?.authenticated),
      disabled: profile.enabled === false,
      count: serviceImpactCount(profile),
      services: resolveEgressServiceLinks(profile)
    }
  }))
  const searched = computed(() => {
    const needle = search.value.trim().toLowerCase()
    const exact = parseIdQuery(needle)?.id
    return rows.value.filter(row => {
      if (values.type && row.type !== values.type) return false
      if (exact) return String(row.profile.id) === exact
      if (!needle) return true
      return [row.name, row.label, row.type, row.address, row.description, '#' + row.profile.id, ...row.services.map(s => s.name)]
        .some(value => String(value || '').toLowerCase().includes(needle))
    })
  })
  const segments = computed(() => {
    const all = searched.value.length
    const enabled = searched.value.filter(row => !row.disabled).length
    return [
      { value: 'all', label: t('infra.common.all'), count: all },
      { value: 'enabled', label: t('infra.common.enabled'), count: enabled },
      { value: 'disabled', label: t('infra.common.disabled'), count: all - enabled }
    ]
  })
  const filtered = computed(() => {
    const items = searched.value.filter(row => values.status === 'all' || row.disabled === (values.status === 'disabled'))
    if (values.sort === 'name') {
      const collator = new Intl.Collator(locale.value, { numeric: true, sensitivity: 'base' })
      items.sort((a, b) => collator.compare(a.name, b.name))
    } else if (values.sort === '-id') items.sort((a, b) => b.profile.id - a.profile.id)
    else if (values.sort === '-revision') items.sort((a, b) => (b.profile.revision || 0) - (a.profile.revision || 0))
    return items
  })
  const total = computed(() => filtered.value.length)
  const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
  watch([total, loading], ([count, pending]) => {
    const last = Math.max(1, Math.ceil(count / pageSize))
    if (!pending && page.value > last) setValue('page', last, { immediate: true })
  }, { immediate: true })

  function filter(key, value) {
    if (page.value > 1) setValue('page', 1)
    setValue(key, key === 'search' ? safeSearch(value) : value, { immediate: key !== 'search' })
  }

  function clearFilters() {
    setValue('search', '')
    setValue('type', '')
    filter('status', 'all')
  }

  function changePage(next) {
    if (next === page.value) return
    setValue('page', next, { immediate: true })
    const target = start.value
    target?.focus({ preventScroll: true })
    if (target?.getBoundingClientRect().top < 0) target.scrollIntoView({ block: 'start' })
  }

  return { hasOrigin, start, values, search, sortOptions, shortcuts, visible, segments, total, pageSize, page, changePage, filter, clearFilters }
}

// Turn a pasted proxy URL into the same address shown in the list before
// it can become part of the browser history.
function safeSearch(value) {
  const raw = String(value || '')
  if (raw.includes('://') || raw.includes('@')) {
    const address = parseProxyAddress(raw)?.address
    if (address) return address
    if (raw.includes('@')) return raw.split('@').at(-1).split(/[/?#]/, 1)[0].trim()
    return raw.split('://', 1)[0].trim()
  }
  return raw
}
