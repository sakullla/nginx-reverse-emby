import { locale } from '../i18n/index.js'

export const DEFAULT_PLUGIN_PERMISSION_LABEL = '插件声明的宿主能力'
const DEFAULT_PLUGIN_PERMISSION_LABEL_EN = 'Plugin-declared host capability'

export const PLUGIN_PERMISSION_LABELS = Object.freeze({
  'http.inspect': '检查 HTTP 请求',
  'http.respond': '返回 HTTP 响应',
  'http.outbound': '访问外部 HTTP 服务',
  'http.rule': '访问已授权的 HTTP 规则',
  'network.full': '完整网络访问',
  'network.managed.listen': '监听受管网络端口',
  'network.managed.dial': '发起受管网络连接',
  'agent.read': '读取节点信息',
  'agent.configure': '修改节点配置',
  'event.emit': '发送事件',
  'secret.use': '使用已授权的密钥',
  'secret.scoped.read': '读取限定作用域密钥',
  'secret.scoped.write': '写入限定作用域密钥',
  'storage.read': '读取插件存储',
  'storage.write': '写入插件存储',
  'policy.read': '读取策略',
  'policy.write': '修改策略',
  'policy.atomic-state': '读写策略原子状态',
  'policy.monotonic-clock': '读取策略单调时钟',
  'policy.trusted-source': '读取策略可信来源',
  'policy.control': '控制运行时策略状态',
  'policy.entry-overlays': '管理策略条目覆盖',
  'l4.inspect': '检查网络连接',
  'l4.respond': '处理网络连接',
  'l4.rule': '访问已授权的 L4 规则',
  'dns.manage': '管理 DNS 记录',
  'channel.reverse': '使用反向隧道通道',
  'channel.node-transfer': '使用节点间传输通道',
  'ui.dynamic': '渲染动态管理界面',
  'ui.dynamic-actions': '执行界面动态操作',
  'service.revocable-resource-handle': '持有可撤销资源句柄',
  'runtime.identity': '读取插件运行时身份',
  'dataset.query': '查询已授权数据集',
  'dataset.resolve': '解析数据集匹配项',
  'dataset.manage': '管理数据集内容',
  'dataset.bind': '绑定数据集到实例',
  'dataset.source-register': '注册数据集来源',
  'certificate.public.read': '读取公网证书',
  'certificate.public.terminate': '使用公网证书终结 TLS',
})

const PLUGIN_PERMISSION_LABELS_EN = Object.freeze({
  'http.inspect': 'Inspect HTTP requests',
  'http.respond': 'Return HTTP responses',
  'http.outbound': 'Access external HTTP services',
  'http.rule': 'Access authorized HTTP rules',
  'network.full': 'Full network access',
  'network.managed.listen': 'Listen on managed network ports',
  'network.managed.dial': 'Dial managed network connections',
  'agent.read': 'Read node information',
  'agent.configure': 'Modify node configuration',
  'event.emit': 'Emit events',
  'secret.use': 'Use authorized secrets',
  'secret.scoped.read': 'Read scoped secrets',
  'secret.scoped.write': 'Write scoped secrets',
  'storage.read': 'Read plugin storage',
  'storage.write': 'Write plugin storage',
  'policy.read': 'Read policies',
  'policy.write': 'Modify policies',
  'policy.atomic-state': 'Read/write atomic policy state',
  'policy.monotonic-clock': 'Read monotonic policy clock',
  'policy.trusted-source': 'Read trusted policy sources',
  'policy.control': 'Control runtime policy state',
  'policy.entry-overlays': 'Manage policy entry overlays',
  'l4.inspect': 'Inspect network connections',
  'l4.respond': 'Handle network connections',
  'l4.rule': 'Access authorized L4 rules',
  'dns.manage': 'Manage DNS records',
  'channel.reverse': 'Use reverse tunnel channels',
  'channel.node-transfer': 'Use inter-node transfer channels',
  'ui.dynamic': 'Render dynamic management UI',
  'ui.dynamic-actions': 'Execute dynamic UI actions',
  'service.revocable-resource-handle': 'Hold revocable resource handles',
  'runtime.identity': 'Read plugin runtime identity',
  'dataset.query': 'Query authorized datasets',
  'dataset.resolve': 'Resolve dataset matches',
  'dataset.manage': 'Manage dataset content',
  'dataset.bind': 'Bind datasets to instances',
  'dataset.source-register': 'Register dataset sources',
  'certificate.public.read': 'Read public certificates',
  'certificate.public.terminate': 'Terminate TLS with public certificates',
})

function normalizePermissionCode(code) {
  if (code && typeof code === 'object') {
    const name = String(code.name || code.permission || '').trim()
    const resource = String(code.resource || code.resource_selector || '').trim()
    if (!name) return ''
    return resource ? `${name}:${resource}` : name
  }
  return String(code ?? '').trim()
}

export function describePluginPermission(code) {
  const normalized = normalizePermissionCode(code)
  if (!normalized) return ''
  const en = locale.value === 'en-US'
  const labels = en ? PLUGIN_PERMISSION_LABELS_EN : PLUGIN_PERMISSION_LABELS

  if (Object.prototype.hasOwnProperty.call(labels, normalized)) {
    return labels[normalized]
  }

  const colonIndex = normalized.indexOf(':')
  if (colonIndex > 0) {
    const base = normalized.slice(0, colonIndex).trim()
    const scope = normalized.slice(colonIndex + 1).trim()
    if (Object.prototype.hasOwnProperty.call(labels, base)) {
      const baseLabel = labels[base]
      return scope ? (en ? `${baseLabel} (${scope})` : `${baseLabel}（${scope}）`) : baseLabel
    }
  }

  return en ? DEFAULT_PLUGIN_PERMISSION_LABEL_EN : DEFAULT_PLUGIN_PERMISSION_LABEL
}

// An absent comparison is different from a comparison with no changes.
export function packagePermissionChanges(detail) {
  const diff = detail?.permission_diff
  if (!Array.isArray(diff?.added) || !Array.isArray(diff?.removed)) return null
  return { added: diff.added, removed: diff.removed }
}
