// Application shell, navigation, theme menu and the v2 base component strings.
export default {
  routes: {
    dashboard: '概览',
    serviceCreate: '发布服务',
    serviceDetail: '服务详情',
    egressProfiles: '出口 Profile',
    pki: '内部 PKI',
    designSystem: '设计系统样张'
  },
  topbar: {
    searchPlaceholder: '搜索与命令'
  },
  shell: {
    nav: {
      overview: '概览',
      services: '服务',
      infrastructure: '基础设施',
      network: '接入管理',
      networkRelay: '网络与中继',
      nodes: '节点',
      security: '高级网络',
      certificates: '证书',
      certCenter: '证书中心',
      publicCertificates: '公网证书',
      observe: '观测与告警',
      logs: '日志',
      logCenter: '日志中心',
      notifications: '通知',
      alertCenter: '告警中心',
      extend: '扩展',
      plugins: '扩展生态',
      pluginCenter: '插件中心',
      pluginsInstalled: '已安装',
      marketplace: '插件市场',
      advanced: '高级',
      pluginApps: '插件应用',
      showMoreApps: '展开其余 {count} 项',
      showLessApps: '收起部分应用',
      relayListeners: 'Relay 监听器',
      egressProfiles: '出口 Profile',
      pki: '内部 PKI',
      settings: '系统设置',
      withHint: '{label}，{hint}'
    },
    more: {
      title: '全部入口',
      groups: {
        primary: '核心',
        observe: '观测与告警',
        secondary: '工具',
        system: '系统'
      }
    }
  },
  globalSearch: {
    quickActions: {
      publish: '发布服务',
      publishDesc: '创建网站反代或端口转发',
      alertRule: '新建报警规则',
      alertRuleDesc: '配置资源阈值或事件告警',
      enrollNode: '接入节点',
      enrollNodeDesc: '接入 VPS 或内网服务器',
      toggleTheme: '切换深浅色',
      toggleThemeToDark: '当前浅色，切换为深色',
      toggleThemeToLight: '当前深色，切换为浅色',
      toggleLocale: '切换语言',
      toggleLocaleToEn: '切换界面为 English',
      toggleLocaleToZh: '切换界面为简体中文',
      themePreset: '切换主题：{name}',
      themePresetDesc: '立即切换至{name}主题预设'
    },
    quickNav: {
      alertRule: '新建报警规则',
      alertRuleDesc: '前往告警中心创建资源或事件报警规则',
      toggleTheme: '切换深浅色主题',
      toggleThemeDesc: '在浅色与深色外观模式之间立即切换',
      toggleLocale: '切换界面语言',
      toggleLocaleDesc: '在简体中文与 English 之间立即切换',
      certCenter: '证书中心',
      certCenterDesc: '统一管理公网 HTTPS 证书与内部 PKI',
      networkRelay: '网络与中继',
      networkRelayDesc: '统一管理 Relay 中继监听器与出口 Profile',
      alertCenter: '告警中心',
      alertCenterDesc: '配置报警规则、查看告警记录与管理通知渠道',
      pluginCenter: '插件中心',
      pluginCenterDesc: '管理已安装插件、浏览市场与来源仓库',
      systemSettings: '系统设置',
      systemSettingsDesc: '外观偏好、备份恢复、Telegram 机器人与 AI / MCP'
    }
  },
  // WorkbenchSection badge: how many settings in a group differ from defaults.
  workbench: {
    changed: '已修改',
    changedCount: '已改 {count} 项'
  },
  themes: {
    light: '浅色',
    dark: '深色',
    modeGroup: '外观模式',
    accentGroup: '主题配色',
    presetGroup: '视觉主题',
    switchToDark: '切换为深色',
    switchToLight: '切换为浅色',
    accents: {
      blue: '靛蓝',
      green: '翠青',
      violet: '极简紫',
      orange: '暖琥珀',
      graphite: '石墨'
    },
    accentDescriptions: {
      blue: '纯净中性画布，靛蓝交互点缀',
      green: '纯净中性画布，翠青交互点缀',
      violet: '纯净中性画布，极简紫交互点缀',
      orange: '纯净中性画布，暖琥珀交互点缀',
      graphite: '纯净中性画布，黑白单色交互'
    }
  },
  ui: {
    revealInput: '显示{field}',
    maskInput: '隐藏{field}',
    detailPrev: '上一条',
    detailNext: '下一条',
    detailPrevShortcut: '上一条 (↑ / K)',
    detailNextShortcut: '下一条 (↓ / J)',
    detailPosition: '第 {current} 条，共 {total} 条',
    dismiss: '关闭提示',
    loading: '加载中…',
    field: {
      optional: '可选',
      learnMore: '了解更多'
    },
    // ListMoreMenu: the last control of a list toolbar.
    listMore: {
      label: '更多',
      bulk: '批量操作',
      exitBulk: '退出批量',
      view: '显示方式',
      sort: '排序',
      order: '顺序',
      ascending: '升序',
      descending: '降序'
    },
    pagination: {
      label: '分页',
      count: '共 {count} 条',
      summary: '{count} · 第 {page} / {pages} 页',
      page: '第 {page} 页',
      previous: '上一页',
      next: '下一页',
      go: '跳转',
      jump: '请输入 1 到 {pages} 之间的页码。'
    },
    copy: {
      copyCommand: '复制命令',
      showCommand: '显示命令',
      hideCommand: '隐藏命令',
      revealToCopy: '复制失败。展开命令后可手动复制。',
      commandPrivacy: '命令包含令牌，请勿分享。',
      copy: '复制',
      copyNamed: '复制{name}',
      errorTitle: '复制失败',
      manual: '请手动复制下方已选中的内容。',
      copied: '已复制',
      failed: '复制失败，请手动复制'
    },
    beginnerTip: {
      badge: '新手提示'
    },
    combobox: {
      clear: '清除',
      empty: '没有匹配项'
    },
    table: {
      selectAll: '全选',
      selectRow: '选择 {name}',
      actions: '操作',
      empty: '暂无数据'
    },
    stepper: {
      label: '步骤',
      complete: '已完成',
      current: '当前步骤',
      upcoming: '未开始'
    },
    empty: {
      title: '暂无数据',
      description: '暂无内容，可点击上方按钮添加。'
    },
    status: {
      active: '运行中',
      online: '在线',
      success: '成功',
      pending: '待生效',
      syncing: '同步中',
      issuing: '签发中',
      running: '执行中',
      switching: '切换中',
      deleting: '删除中',
      info: '提示',
      degraded: '部分生效',
      blocked: '变更未下发',
      sync_failed: '同步失败',
      needs_upgrade: '需升级',
      expiring: '即将过期',
      warning: '注意',
      failed: '失败',
      offline: '离线',
      expired: '已过期',
      traffic_blocked: '流量已阻断',
      danger: '异常',
      disabled: '已停用',
      unknown: '未知',
      neutral: '一般'
    }
  },
  serviceShell: {
    backToList: '返回服务列表',
    kinds: {
      all: '全部',
      web: '网站',
      port: '端口'
    },
    list: {
      title: '服务',
      description: '统一发布内网 Web 应用与 TCP/UDP 端口服务，自动管理 HTTPS 证书与跨节点 Relay 中继。',
      create: '发布服务',
      kindAria: '服务类型',
      emptyTitle: '还没有服务',
      emptyDescription: '选择服务类型开始：网站服务通过域名访问，端口服务直接转发 TCP/UDP 端口。',
      exampleWebTitle: '网站服务',
      exampleWebDesc: '例如将 http://127.0.0.1:8096 发布为 https://emby.example.com',
      examplePortTitle: '端口转发',
      examplePortDesc: '例如将游戏服务器的 25565 端口开放至公网',
      exampleProxyTitle: '代理入口',
      exampleProxyDesc: '例如在 1080 端口提供带账号认证的 SOCKS / HTTP 代理'
    },
    create: {
      title: '发布服务',
      description: '按步骤填写后端、入口和 HTTPS，确认后一次发布。',
      pendingTitle: '向导即将开放',
      pendingBody: '服务创建向导正在接入新的服务接口，完成后会在这里提供。',
      steps: {
        type: '选择类型',
        backend: '后端与节点',
        entry: '入口',
        https: '路径与 HTTPS',
        confirm: '确认发布'
      }
    },
    detail: {
      title: '服务 #{id}',
      tabsAria: '服务详情',
      pendingTitle: '详情即将开放',
      pendingBody: '服务详情页正在接入新的服务接口。',
      tabs: {
        overview: '概览',
        settings: '设置',
        traffic: '流量',
        logs: '日志',
        diagnostics: '诊断',
        resources: '关联资源'
      }
    }
  },
  designSystem: {
    intro: '五套主题的令牌与组件。每套主题都有完整的浅色与深色色板；状态同时用颜色、形状和文字表示，协议与普通元数据为中性色。',
    nestedBody: '嵌套的分区不画边框、阴影和底色，只用一条细分隔线与上方内容隔开。',
    toneBorder: '描边',
    toneMark: '形状',
    swatchGroups: {
      backgrounds: '底色与表面',
      borders: '分隔线',
      text: '文字',
      sidebar: '侧栏',
      accent: '主色与按钮',
      charts: '图表色板',
      protocols: '协议微标签'
    },
    badges: {
      info: '同步中'
    },
    metrics: {
      cpu: 'CPU',
      memory: '内存',
      disk: '磁盘',
      quota: '周期流量配额'
    },
    title: '设计系统样张',
    description: '切换外观模式与五套主题，核对层次、状态和对比度。',
    themeNow: '当前外观：{theme}',
    sections: {
      tokens: '色彩与字体',
      actions: '操作',
      forms: '表单',
      navigation: '导航与步骤',
      data: '数据展示',
      feedback: '状态与反馈'
    },
    swatches: {
      sidebar: '侧栏',
      sidebarHover: '侧栏悬停',
      sidebarActive: '侧栏当前项',
      sidebarText: '侧栏文字',
      borderControl: '控件边界',
      raised: '浮层表面',
      sunken: '凹陷',
      hover: '悬停',
      active: '选中',
      borderSubtle: '弱分隔线',
      borderStrong: '强分隔线',
      textSecondary: '次级文字',
      textTertiary: '三级文字',
      primaryHover: '主色悬停',
      primarySoft: '主色浅底',
      buttonBg: '主按钮实底',
      brand: '品牌主色',
      chart1: '图表 1',
      chart2: '图表 2',
      chart3: '图表 3',
      chart4: '图表 4',
      chart5: '图表 5',
      chart6: '图表 6',
      chart7: '图表 7',
      canvas: '画布',
      surface: '表面',
      subtle: '次级表面',
      border: '边框',
      text: '正文',
      muted: '次要文字',
      primary: '主色',
      accent: '辅助色',
      success: '成功',
      warning: '警告',
      danger: '危险',
      info: '信息'
    },
    typeDisplay: '把内网服务安全地发布到公网',
    typeBody: '正文使用系统界面字体，地址、端口与 ID 使用等宽字体，便于核对。',
    publish: '发布服务',
    ghost: '次要操作',
    small: '小按钮',
    tooltip: '提示用于补充说明，不承载必要信息',
    hoverMe: '悬停查看提示',
    menuPicked: '已选择：{label}',
    menuOpen: '打开',
    menuDiagnose: '诊断',
    fieldBackend: '后端地址',
    fieldBackendHelp: '入口收到的请求会转发到这里，可以输入或从已知后端中选择。',
    fieldDomain: '访问域名',
    domainError: '请输入完整的公网域名，例如 emby.example.com',
    fieldNode: '入口节点',
    nodeLocal: '本机',
    fieldProtocol: '协议',
    switchHttps: '自动 HTTPS',
    switchHttpsHelp: '自动申请并续期证书，HTTP 访问跳转到 HTTPS。',
    switchHttp3: 'HTTP/3',
    switchHttp3Hint: '入口节点需要放行 UDP 443 端口。',
    switchDisabled: '已锁定的选项',
    calloutInfoTitle: '自动选择访问路径',
    calloutInfoBody: '入口节点能直接访问后端时直连，否则自动通过 Relay 中继。',
    calloutWarnTitle: '节点需要升级',
    calloutWarnBody: '该节点的版本不支持服务中心配置，升级前会保留最后一次生效的配置。',
    calloutDangerBody: '证书签发失败：DNS 记录尚未指向入口节点。',
    calloutSuccessBody: '配置已在所有节点生效。',
    upgradeGuide: '查看升级指引',
    stepHints: {
      type: '网站或端口',
      backend: '服务在哪里',
      entry: '从哪里访问',
      https: '自动处理',
      confirm: '检查后发布'
    },
    colName: '名称',
    colStatus: '状态',
    colEntry: '入口地址',
    colBackend: '后端',
    colRequests: '请求数',
    tableAria: '服务示例',
    kvPath: '访问路径',
    kvPathValue: '入口直连后端',
    kvCert: '证书',
    kvUpdated: '最近更新',
    emptyTitle: '没有匹配的服务',
    emptyBody: '调整筛选条件，或者发布一个新服务。',
    openDrawer: '打开抽屉',
    openModal: '打开对话框',
    drawerTitle: 'Emby',
    drawerSubtitle: '网站服务 · 本机',
    drawerRoutingTitle: '访问入口与后端',
    drawerRuntimeTitle: '运行与证书状态',
    modalTitle: '删除这个服务？',
    modalBody: '入口会立即停止接收请求，共享的监听器和证书会保留。'
  }
}
