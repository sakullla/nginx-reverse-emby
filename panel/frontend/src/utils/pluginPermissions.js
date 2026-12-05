export const DEFAULT_PLUGIN_PERMISSION_LABEL = '插件声明的宿主能力'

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

  if (Object.prototype.hasOwnProperty.call(PLUGIN_PERMISSION_LABELS, normalized)) {
    return PLUGIN_PERMISSION_LABELS[normalized]
  }

  const colonIndex = normalized.indexOf(':')
  if (colonIndex > 0) {
    const base = normalized.slice(0, colonIndex).trim()
    const scope = normalized.slice(colonIndex + 1).trim()
    if (Object.prototype.hasOwnProperty.call(PLUGIN_PERMISSION_LABELS, base)) {
      const baseLabel = PLUGIN_PERMISSION_LABELS[base]
      return scope ? `${baseLabel}（${scope}）` : baseLabel
    }
  }

  return DEFAULT_PLUGIN_PERMISSION_LABEL
}
