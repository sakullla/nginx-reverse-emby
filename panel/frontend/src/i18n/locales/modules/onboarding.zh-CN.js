// Login & Setup Wizard onboarding copy (value chips, token help, token roles,
// and first-run save checklist). Merged into base `login` and `setup` keys.
export default {
  login: {
    valueChipsAria: '核心能力',
    valueChips: {
      media: 'Emby / Jellyfin 就绪',
      https: '自动 HTTPS',
      relay: '多节点中继'
    },
    helpSubtitle: 'Docker 日志或 Linux .env',
    helpDockerLabel: '查看容器启动日志获取令牌',
    helpMoreLabel: '展开完整找回步骤',
    helpHideLabel: '收起找回步骤'
  },
  setup: {
    dockerCmdLabel: 'Docker 宿主机查看安装码',
    rolesTitle: '两枚令牌分别有什么用？',
    rolePanelTitle: '控制台登录令牌',
    rolePanelBadge: '平时登录用',
    rolePanelDesc: '用于打开和登录此 Web 管理后台，建议存入密码管理器。',
    roleRegisterTitle: '节点加入令牌',
    roleRegisterBadge: '接入节点用',
    roleRegisterDesc: '仅在添加远程服务器节点时使用，普通日常访问不需要。',
    copyBoth: '一键复制两枚令牌',
    copiedBoth: '已复制全部令牌',
    checklistTitle: '进入控制台前确认',
    checklistPanel: '我已保存控制台登录令牌',
    checklistRegister: '我已保存节点加入令牌',
    checklistAllSaved: '两枚令牌均已确认保存，随时可以进入控制台。',
    checklistReminder: '可随时直接进入；建议先复制并妥善保存两枚令牌。',
    panelTokenHint: '用于下次登录此 Web 控制台',
    registerTokenHint: '用于将远程服务器接入为节点'
  }
}
