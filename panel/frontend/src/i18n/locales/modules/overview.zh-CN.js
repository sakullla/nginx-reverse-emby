// Overview dashboard, onboarding checklist, global search, help drawer,
// troubleshooting guidance, and service-centric traffic modules.
export default {
  overview: {
    title: '概览',
    subtitle: '查看服务运行状态、节点在线情况与待处理事项。',
    publishService: '发布服务',
    updated: '{time} 更新',
    refresh: '刷新概览',
    agentsErrorTitle: '节点列表加载失败',
    agentsErrorFallback: '请检查控制面连接后重试',
    emptyNodesTitle: '还没有节点',
    emptyNodesDesc: '接入一台节点后，即可发布和管理服务。',
    emptyNodesAction: '加入节点',
    emptyServicesTitle: '还没有发布服务',
    emptyServicesDesc: '已有可用节点，选择一种常见场景一键开始发布。',
    emptyServicesMedia: '发布 Emby / Jellyfin',
    emptyServicesWeb: '发布网站',
    emptyServicesPort: '转发端口',
    quickLaunch: {
      ariaLabel: '常用发布场景',
      mediaTitle: 'Emby / Jellyfin',
      mediaHint: 'HTTPS + 播放加速',
      webTitle: '发布网站应用',
      webHint: '域名 + 自动 HTTPS',
      portTitle: '转发 TCP / UDP 端口',
      portHint: 'SSH / 数据库 / 直连',
      gameTitle: '游戏服务器',
      gameHint: '低延迟端口转发'
    },
    health: {
      statsAria: '关键数字',
      services: '服务',
      servicesHealthy: '全部运行正常',
      servicesSummary: '{healthy} 正常 · {issues} 异常',
      servicesSplit: '{web} 网站 · {port} 端口',
      servicesEmpty: '尚未发布服务',
      nodes: '在线节点',
      nodesAllOnline: '全部节点在线',
      nodesOffline: '{count} 离线',
      nodesFailed: '{count} 同步异常',
      nodesUpgrade: '{count} 需升级',
      nodesEmpty: '尚未接入节点',
      syncing: '{count} 个节点正在同步',
      certs: '证书',
      certsAllValid: '全部有效',
      certsExpiring: '{count} 个即将过期',
      certsEmpty: '暂无托管证书',
      traffic: '本周期流量',
      trafficHint: '查看流量排行',
      trafficQuota: '占配额 {pct} · {quota}',
      trafficUnlimited: '点击查看流量排行',
      trafficOver: '{count} 个节点超额',
      unknown: '—'
    },
    attentionList: {
      title: '待处理事项',
      clear: '运行正常',
      clearDesc: '节点在线，服务与证书状态正常。',
      alertsLink: '告警中心',
      summary: '{count} 项待处理',
      summaryDanger: '{count} 项待处理，其中 {danger} 项严重',
      moreNodes: '还有 {count} 个',
      loading: '正在检查需要处理的事项',
      error: '无法获取集群状态',
      errorHint: '服务、节点和证书的异常暂时无法汇总。',
      retry: '重试',
      severity: {
        danger: '严重',
        warning: '注意',
        info: '提示'
      },
      severityPrefix: '{label}：',
      affects: '影响 {count} 个服务',
      items: {
        offline: {
          title: '{count} 个节点离线',
          action: '查看节点'
        },
        blocked: {
          title: '{count} 个节点的流量被阻断',
          action: '查看节点'
        },
        sync: {
          title: '{count} 个节点同步失败',
          action: '查看节点'
        },
        services: {
          title: '{count} 个服务运行异常',
          action: '查看服务'
        },
        upgrade: {
          title: '{count} 个节点需要升级',
          action: '升级指引'
        },
        certs: {
          title: '{count} 个证书即将过期',
          action: '查看证书'
        }
      }
    },
    onboarding: {
      checkAction: '查看节点状态',
      recheck: '重新检查',
      checkHint: '暂未确认有可用节点，请前往节点管理检查同步状态。',
      checkTitle: '检查节点状态',
      upgradeAction: '查看升级指引',
      upgradeHint: '当前在线节点版本过旧，尚不支持接收新服务配置，请按指引升级至少一台节点。',
      upgradeTitle: '先升级节点，再发布服务',
      offlineAction: '查看离线节点',
      offlineHint: '已接入节点均处于离线状态，请在节点管理排查连接后返回继续。',
      offlineTitle: '恢复在线节点',
      joinAction: '加入节点',
      joinHint: '节点负责接收与转发流量。先在节点管理接入一台节点，上线后即可发布服务。',
      joinTitle: '先接入一台节点',
      notices: '{count} 项提醒',
      details: '运行概况',
      resume: '恢复新手引导',
      ariaLabel: '上手清单',
      title: '三步完成首次发布',
      desc: '进度随实际状态自动更新，可随时从「帮助」重新打开。',
      skip: '跳过引导',
      close: '收起清单',
      completedBanner: '可随时从“帮助”重新打开引导。',
      done: '已完成',
      stepNodeTitle: '确认在线节点',
      stepNodeHint: '至少有 1 台在线节点即可接收并应用服务配置',
      stepNodeReady: '{count} 个节点在线',
      stepNodeAction: '管理节点',
      stepServiceTitle: '发布第一个服务',
      stepServiceHint: '选择应用类型，接下来填写地址并测试连接。',
      stepServiceReady: '已发布 {count} 个服务',
      stepVerifyTitle: '验证外部访问',
      stepVerifyHint: '用手机切换到移动网络，打开下方地址，再到服务详情记录结果。',
      selectService: '选择服务',
      stepVerifyOpen: '打开访问地址',
      stepVerifyInspect: '查看服务详情',
      stepVerifyConfirm: '完成引导',
      stepVerifyConfirmed: '已完成新手引导',
      stepLabels: {
        node: '节点就绪',
        service: '发布服务',
        verify: '外部验证'
      },
      webTitle: '网站应用',
      webDesc: '发布博客、相册等网页应用。准备好应用网址和域名。',
      webAction: '发布网站',
      mediaTitle: 'Emby / Jellyfin',
      mediaDesc: '从外网访问家庭影音库。准备好媒体服务器地址和域名。',
      mediaAction: '使用影音模板',
      portTitle: '游戏、SSH 与端口转发',
      portDesc: '通过 TCP 或 UDP 连接，无需域名。准备好目标地址和端口。',
      portAction: '转发端口',
      remoteHint: '连不到应用？可在应用所在网络加入节点。',
      verifyPort: '切换到外部网络，用游戏或 SSH 客户端测试对外地址和端口。',
      alertAction: '配置基础告警'
    },
    nodeHealth: {
      title: '节点健康速览',
      viewAll: '全部节点',
      onlineRatio: '{online}/{total} 在线',
      allOnlineTitle: '全部 {count} 台节点在线',
      allOnlineDesc: '当前无离线、阻断或同步异常节点。',
      emptyTitle: '暂无节点',
      emptyDesc: '接入节点后可在此查看健康与流量概况。',
      status: {
        online: '在线',
        offline: '离线',
        blocked: '已阻断',
        failed: '同步失败',
        upgrade: '需升级'
      },
      quotaOf: '{used} / {quota}',
      noQuota: '不限额'
    },
    hotServices: {
      title: '热点与关注服务',
      viewAll: '全部服务',
      diagnose: '诊断',
      statusAttention: '异常',
      loading: '正在加载服务速览',
      errorTitle: '服务速览加载失败',
      errorFallback: '请稍后重试',
      emptyTitle: '暂无运行中的服务',
      emptyDesc: '发布服务后将按流量与健康态在此速览。',
      publishAction: '发布服务',
      kindWeb: '网站',
      kindPort: '端口',
      noTraffic: '暂无流量'
    },
    traffic: {
      loading: '流量统计加载中',
      errorTitle: '流量数据加载失败',
      errorFallback: '无法获取流量统计数据，请稍后重试。',
      trendTitle: '流量趋势',
      table: '查看流量明细',
      chart: '查看趋势图',
      period: '时间',
      quotaDetails: '{count} 个限额节点 · 已用 {used} / {quota}',
      total: '总用量',
      pickNode: '选择节点',
      rxTx: '收发明细',
      dataTable: '数据表',
      nodeUsed: '本周期用量 {used}',
      quotaLeft: '剩余额度 {remaining} / {quota}',
      over: '{count} 个节点超额',
      viewAria: '趋势视角',
      granularityAria: '趋势粒度',
      byService: '按服务',
      granularityHour: '小时',
      granularityDay: '日',
      granularityMonth: '月',
      allNodes: '全部节点',
      emptyTrendTitle: '暂无流量数据',
      emptyTrendDesc: '节点上报流量后将在此显示趋势',
      topTitle: '流量排行',
      modeNode: '节点',
      modeService: '服务',
      categoryService: '服务',
      categoryRelay: 'Relay',
      categoryFallback: '系列',
      emptyServicesTitle: '暂无服务流量数据',
      emptyServicesDesc: '服务产生流量后将在此显示排行',
      emptyNodesTitle: '暂无节点数据',
      emptyNodesDesc: '节点上报流量后将在此显示排行',
      breakdown: {
        all: '全部',
        name: '名称',
        usage: '用量',
        share: '占比',
        io: '收发',
        empty: '暂无分项流量',
        perPageAria: '每页条数',
        perPage: '{count} 条/页',
        serviceLabel: '服务 #{id}',
        httpRuleLabel: '网站服务 #{id}',
        l4RuleLabel: '端口服务 #{id}',
        relayLabel: 'Relay 监听 #{id}',
        hostTotal: '主机总计',
        hostInterface: '接口 {id}'
      },
      modal: {
        title: '流量趋势 — {label}',
        comparePrev: '对比上期',
        empty: '暂无趋势数据',
        currentTotal: '当前合计',
        previousTotal: '上期合计',
        change: '环比',
        average: '均值'
      },
      summary: {
        loading: '加载中…',
        totalTraffic: '总流量',
        remaining: '剩余',
        currentRate: '当前速率',
        unlimited: '无限制',
        noMonthlyQuota: '未设置月额度',
        quotaSub: '占额度 {pct} · 额度 {quota}'
      },
      bar: {
        usage: '用量 {value}',
        rx: '入 {value}',
        tx: '出 {value}',
        ofNode: '占节点 {pct}%'
      }
    }
  },
  globalSearch: {
    dialogAria: '全局搜索',
    placeholder: '搜索服务名 / 域名 / 端口 / 节点名 / #id=…',
    placeholderShort: '搜索服务、域名、节点…',
    matchCount: '找到 {count} 项结果',
    clearAria: '清除搜索',
    partialWarning: '部分资源请求失败，结果可能不完整',
    retry: '重试',
    searching: '搜索中…',
    quickNavAria: '快捷导航',
    quickNavTitle: '快捷导航',
    commandsOnly: '只搜操作',
    commandEmpty: '尝试输入“发布”或“日志”，删除 > 可搜索全部资源',
    nextGroup: '下一组',
    navBadge: '导航',
    quickActionsAria: '常用快捷操作',
    quickActionsTitle: '快捷操作',
    quickActions: {
      media: '发布 Emby / Jellyfin',
      mediaDesc: 'HTTPS 影音流媒体模板',
      web: '发布网站应用',
      webDesc: '域名反代与自动证书',
      port: '转发端口',
      portDesc: 'TCP / UDP 游戏或 SSH',
      node: '添加远程节点',
      nodeDesc: '接入 VPS 或内网服务器',
      cert: '签发 SSL 证书',
      certDesc: '自动 HTTPS / DNS-01',
      guide: '打开新手指南',
      guideDesc: '术语词典与故障排查'
    },
    empty: '未找到匹配结果',
    emptyHint: '试试搜索域名、端口、节点名、#id=数字，或用空格组合多个关键词',
    resultsAria: '搜索结果',
    countSuffix: '{count} 条',
    filterInServices: '在服务页筛选',
    recentTitle: '最近搜索',
    recentClear: '清空',
    scopesAria: '按类型筛选结果',
    scopes: {
      all: '全部',
      service: '服务',
      agent: '节点',
      cert: '证书',
      alertRule: '报警规则',
      plugin: '插件',
      relay: 'Relay',
      command: '操作'
    },
    actions: {
      copyAddress: '复制访问地址',
      copied: '已复制',
      openUrl: '在新标签页打开'
    },
    serviceStatus: {
      active: '运行中',
      pending: '待同步',
      degraded: '部分异常',
      failed: '失败',
      disabled: '已停用',
      blocked: '已阻断',
      deleting: '删除中'
    },
    agentStatus: {
      online: '在线',
      offline: '离线'
    },
    alertRuleStatus: {
      active: '已启用',
      firing: '告警中',
      disabled: '已停用'
    },
    hintSelect: '选择',
    hintOpen: '打开',
    hintClose: '关闭',
    groups: {
      services: '服务',
      agents: '节点',
      alertRules: '报警规则',
      plugins: '已安装插件',
      certs: '证书',
      relays: 'Relay 监听器'
    },
    types: {
      webService: '网站',
      portService: '端口',
      service: '服务',
      agent: '节点',
      alertRule: '报警规则',
      cert: '证书',
      relay: 'Relay',
      plugin: '插件'
    },
    certStatus: {
      active: '生效中',
      pending: '待签发',
      inactive: '未激活'
    },
    quickNav: {
      web: '发布网站服务',
      webDesc: '通过域名反向代理 Web 应用',
      media: '发布 Emby / Jellyfin',
      mediaDesc: '通过域名访问影音库并开启播放加速',
      port: '转发端口服务',
      portDesc: '对外暴露 TCP / UDP 端口',
      game: '转发游戏服务器端口',
      gameDesc: '快速配置游戏服务器端口转发',
      proxy: '创建代理入口',
      proxyDesc: '提供带认证的 SOCKS / HTTP 代理',
      attention: '排查异常服务',
      attentionDesc: '查看运行异常或待处理的服务',
      guide: '打开新手指南与术语词典',
      guideDesc: '查看当前页指引、核心术语与故障排查',
      overview: '概览',
      overviewDesc: '服务统计、节点健康与流量趋势',
      services: '服务列表',
      servicesDesc: '统一管理网站与端口转发服务',
      serviceCreate: '发布新服务',
      serviceCreateDesc: '创建网站或端口转发服务',
      agents: '节点管理',
      agentsDesc: '查看、接入与升级 Agent 节点',
      certs: '公网证书',
      certsDesc: '管理与自动签发 HTTPS 证书',
      logs: '日志中心',
      logsDesc: '查看访问日志、节点运行日志与操作审计',
      notifications: '通知中心',
      notificationsDesc: '配置告警渠道与查看通知记录',
      plugins: '已安装插件',
      pluginsDesc: '管理已安装插件及运行状态',
      marketplace: '插件市场',
      marketplaceDesc: '浏览与安装扩展插件',
      pluginRepositories: '插件仓库',
      pluginRepositoriesDesc: '管理插件来源仓库与刷新索引',
      relayListeners: 'Relay 监听器',
      relayListenersDesc: '查看服务托管与自定义中继监听器',
      egressProfiles: '出口 Profile',
      egressProfilesDesc: '配置上游访问出网代理',
      pki: '内部 PKI',
      pkiDesc: '控制面与节点内部身份证书',
      settings: '系统设置',
      settingsDesc: '偏好、备份导入导出与关于'
    }
  },
  help: {
    buttonLabel: '帮助',
    drawerTitle: '帮助与新手引导',
    searchPlaceholder: '输入故障现象或粘贴报错信息',
    searchHint: '仅在本机匹配。粘贴前请移除密码、令牌等敏感信息。',
    searchCount: '找到 {count} 条排查指南',
    clearSearch: '清空排查搜索',
    noResults: '没有匹配的指南。试试“端口”“离线”或“DNS”。',
    drawerSubtitle: '查看当前步骤的提示，或打开对应的操作指南。',
    openGuide: '打开操作指南',
    continueHere: '返回当前页面',
    topics: {
      'dashboard': { title: '从一个服务开始', hint: '先选网站或端口。在能访问应用的节点上测通后，再发布到外部地址。' },
      'services': { title: '服务发布后，如何确认能用？', hint: '打开服务详情，确认入口节点已应用配置，再用外部网络访问。无法连接时查看诊断。' },
      'web': { title: '现在的网址和访问域名怎么填？', hint: '把应用原有的网址填入后端地址。把准备给访客使用的域名指向入口节点，并检查解析结果。' },
      'media': { title: '从外部访问媒体库', hint: '先让服务侧节点打开媒体库原址。发布后切换到移动网络，验证登录、播放和拖动进度。' },
      'port': { title: '游戏客户端连不上？', hint: '核对游戏要求的 TCP 或 UDP 协议。外部端口要在入口服务器放行，目标端口要与游戏实际监听端口一致。' },
      'agents': { title: '接入或恢复节点', hint: '在能访问应用的机器上运行接入命令。若节点离线，请先检查节点进程及它到控制台地址的连接。' },
      'certs': { title: '证书一直在等待？', hint: '检查域名解析。HTTP 验证需要外部能访问入口的 80 端口，DNS 验证需要凭据能修改对应区域的记录。' },
      'logs': { title: '定位一次失败的访问', hint: '选中接收请求的节点和对应服务，将时间范围缩小到出错前后。没有访问记录时检查域名和入口端口。' },
      'notifications': { title: '没有收到告警？', hint: '先发送测试通知，再查看投递记录。测试成功时，继续核对触发条件和接收渠道。' },
      'plugins': { title: '让插件在服务上生效', hint: '安装前核对来源和权限。安装后检查插件是否运行。策略类插件还需要选择要保护的服务。' },
      'relay-listeners': { title: '检查中继路径', hint: '先确认两端节点在线，再从上游节点检查能否访问下游中继的地址和监听端口。' },
      'egress-profiles': { title: '通过代理连接后端', hint: '先确认服务侧节点能连接代理，再检查服务所选的出口和代理认证信息。' },
      'pki': { title: '检查节点身份', hint: '内部证书用于节点认证。节点认证失败时先核对系统时间和证书有效期。' },
      'settings': { title: '变更设置前备份', hint: '在数据管理中导出当前配置并妥善保管。导入前核对预览中的覆盖范围。' }
    },
    onboardingTitle: '新手上手清单',
    onboardingDesc: '接入节点、发布服务，再从外网确认访问。',
    onboardingProgress: '已完成 {done}/{total}',
    reopenOnboarding: '重新打开上手引导',
    publishService: '发布服务',
    troubleshootingTitle: '常见故障排查',
    troubleshootingDesc: '按现象查找解决步骤，或直接搜索错误信息。',
    quickLinksTitle: '快速入口',
    linkWebTitle: '发布网站服务（HTTP/HTTPS）',
    linkWebDesc: '把内网 Web 应用通过域名安全发布到公网',
    linkPortTitle: '转发端口服务（TCP/UDP）',
    linkPortDesc: '开放 SSH、游戏服务器、数据库或 TLS SNI 分流端口',
    linkDocsTitle: '在线文档站',
    linkDocsDesc: '查看完整指南、服务配置参考与升级迁移说明'
  },
  troubleshooting: {
    actions: {
      openNodes: '前往节点管理',
      openCerts: '前往证书中心',
      openServices: '前往服务中心'
    },
    guides: {
      port: {
        title: '端口未放行或连接被拒绝',
        summary: '入口端口或后端端口无法建立连接，常见于防火墙拦截、端口被占用或后端未监听。',
        steps: {
          0: '检查入口节点宿主机防火墙与云厂商安全组是否已放行对应 TCP/UDP 端口。',
          1: '确认后端服务正在运行且监听在正确地址（例如 127.0.0.1 或内网 IP），排除端口占用冲突。',
          2: '在服务详情页运行“诊断”验证入口节点与服务侧节点的真实连通性。'
        }
      },
      dns: {
        title: 'DNS 尚未正确解析',
        summary: '访问域名无法解析到入口节点公网 IP，或 DNS-01 校验记录尚未生效。',
        steps: {
          0: '确认域名的 A / AAAA 或 CNAME 记录已指向入口节点的公网地址，且未开启冲突代理。',
          1: '使用 dig 或 nslookup 检查公网 DNS 是否已生效（修改记录后通常需等待数分钟传播）。',
          2: '若使用 DNS-01 自动签发证书，检查对应 DNS 提供商 API 凭证和权限是否有效。'
        }
      },
      certificate: {
        title: 'HTTPS 证书签发或续签失败',
        summary: 'ACME 校验未通过或证书即将过期，服务不会静默降级为 HTTP。',
        steps: {
          0: 'HTTP-01 方式需确保域名已解析到入口节点且公网 80 端口可访问；DNS-01 方式需检查 DNS 凭证。',
          1: '在证书中心查看具体 ACME 报错信息，修正网络或域名配置后点击重试签发。',
          2: '若证书已在服务详情报错，可在确认环境就绪后点击服务的“重试”重新收敛。'
        }
      },
      needs_upgrade: {
        title: '节点版本过旧，需要升级',
        summary: '该 Agent 尚未支持服务中心同步协议（service_snapshot_v2），控制面已暂停向其下发新配置。',
        steps: {
          0: '节点当前会继续运行最后一次已应用的配置，不会立即中断既有转发。',
          1: '前往“节点管理”查看升级指引，通过版本策略热升级或手动更新该节点二进制。',
          2: '节点升级并重新上报能力后，版本门控会自动解除并立即同步最新服务配置。'
        }
      },
      offline: {
        title: '节点离线或心跳超时',
        summary: '控制面暂时无法与节点通信，配置变更将在节点恢复在线后生效。',
        steps: {
          0: '检查目标节点的 go-agent 进程是否运行正常以及宿主机网络是否可达控制面。',
          1: '查看节点侧运行日志，确认控制面地址、认证 Token 或 TLS 证书未过期。',
          2: '节点重新上线后会自动拉取最新配置，也可在服务详情页手动重试。'
        }
      },
      conflict: {
        title: '入口地址或端口存在冲突',
        summary: '同一入口节点上已有其他服务占用了相同的域名或协议/端口区间。',
        steps: {
          0: '在服务中心按该入口节点筛选，定位占用同一域名或端口的现有服务。',
          1: '更换新的域名/端口，或调整原有服务配置后再重新提交。'
        }
      }
    }
  }
}
