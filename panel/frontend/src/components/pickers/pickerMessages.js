// Picker copy for both locales. Kept beside the pickers so the components
// stay self-contained; `locale` is reactive, so templates re-render on switch.
import { locale } from '../../i18n'

const MESSAGES = Object.freeze({
  'zh-CN': {
    placeholder: '请选择',
    searchPlaceholder: '搜索…',
    clear: '清除',
    clearSelection: '清除已选',
    close: '关闭',
    selectedCount: '已选 {count} 项',
    selectAllMatching: '全选当前筛选结果 ({count})',
    selectingAll: '正在选择…',
    selectAllTruncated: '结果过多，仅选择了前 {count} 项',
    selectAllFailed: '全选失败，请重试',
    recent: '最近使用',
    all: '全部结果',
    loading: '加载中…',
    loadingMore: '正在加载更多…',
    searching: '搜索中…',
    empty: '没有匹配的结果',
    emptyHint: '换个关键词或筛选条件试试',
    error: '加载失败',
    retry: '重试',
    loadedOf: '已加载 {loaded} / 共 {total} 项',
    more: '还有 {count} 项',
    filterAll: '全部',
    statusOnline: '在线',
    statusOffline: '离线',
    statusFailed: '异常',
    statusPending: '待接入',
    statusUpgrade: '升级中',
    statusEnabled: '已启用',
    statusDisabled: '已停用',
    nodeLabel: '节点',
    nodePlaceholder: '选择节点',
    nodeSearch: '搜索节点名称、地址或标签',
    nodeOfflineReason: '节点离线，此处需要在线节点',
    listenerLabel: 'Relay 监听',
    listenerPlaceholder: '选择 Relay 监听',
    listenerSearch: '搜索 #ID、名称、地址、端口、节点或标签',
    listenerUsedReason: '已在第 {hop} 跳使用',
    listenerUsedElsewhere: '已被使用',
    listenerDisabledReason: '监听已停用',
    statusFilter: '状态',
    tagFilter: '标签'
  },
  'en-US': {
    placeholder: 'Select',
    searchPlaceholder: 'Search…',
    clear: 'Clear',
    clearSelection: 'Clear selection',
    close: 'Close',
    selectedCount: '{count} selected',
    selectAllMatching: 'Select all matching ({count})',
    selectingAll: 'Selecting…',
    selectAllTruncated: 'Too many results; only the first {count} were selected',
    selectAllFailed: 'Could not select all, try again',
    recent: 'Recent',
    all: 'All results',
    loading: 'Loading…',
    loadingMore: 'Loading more…',
    searching: 'Searching…',
    empty: 'No matching results',
    emptyHint: 'Try another keyword or filter',
    error: 'Failed to load',
    retry: 'Retry',
    loadedOf: '{loaded} of {total} loaded',
    more: '{count} more',
    filterAll: 'All',
    statusOnline: 'Online',
    statusOffline: 'Offline',
    statusFailed: 'Failed',
    statusPending: 'Pending',
    statusUpgrade: 'Upgrading',
    statusEnabled: 'Enabled',
    statusDisabled: 'Disabled',
    nodeLabel: 'Node',
    nodePlaceholder: 'Select a node',
    nodeSearch: 'Search node name, host or tag',
    nodeOfflineReason: 'Node is offline; an online node is required here',
    listenerLabel: 'Relay listener',
    listenerPlaceholder: 'Select a relay listener',
    listenerSearch: 'Search #ID, name, host, port, node or tag',
    listenerUsedReason: 'Already used in hop {hop}',
    listenerUsedElsewhere: 'Already in use',
    listenerDisabledReason: 'Listener is disabled',
    statusFilter: 'Status',
    tagFilter: 'Tags'
  }
})

/** Translate a picker message key for the active locale. */
export function pickerText(key, params) {
  const table = MESSAGES[locale.value] || MESSAGES['zh-CN']
  const template = table[key] ?? MESSAGES['zh-CN'][key] ?? key
  if (!params) return template
  return template.replace(/\{(\w+)\}/g, (match, token) => (params[token] === undefined ? match : String(params[token])))
}

export const PICKER_MESSAGES = MESSAGES
