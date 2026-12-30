import { locale } from '../i18n/index.js'

export function pluginOperationKindLabel(kind) {
  if (locale.value === 'en-US') {
    return ({ install: 'Install', upgrade: 'Upgrade', configure: 'Configure', enable: 'Enable', disable: 'Disable', rollback: 'Rollback', uninstall: 'Uninstall', publish: 'Publish', unpublish: 'Unpublish' })[kind] || kind || 'Plugin Operation'
  }
  return ({ install: '安装', upgrade: '升级', configure: '配置更新', enable: '启用', disable: '停用', rollback: '回滚', uninstall: '卸载', publish: '发布', unpublish: '取消发布' })[kind] || kind || '插件操作'
}

export function pluginOperationStatusLabel(status) {
  if (locale.value === 'en-US') {
    return ({ pending: 'Pending', running: 'Running', applying: 'Applying', preparing: 'Preparing', queued: 'Queued', in_progress: 'In progress', succeeded: 'Succeeded', failed: 'Failed', cancelled: 'Cancelled', superseded: 'Superseded' })[status] || status || 'Unknown'
  }
  return ({ pending: '等待执行', running: '执行中', applying: '应用中', preparing: '准备中', queued: '排队中', in_progress: '执行中', succeeded: '已完成', failed: '失败', cancelled: '已取消', superseded: '已被新操作替代' })[status] || status || '未知状态'
}
