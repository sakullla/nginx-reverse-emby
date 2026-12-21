// Overview dashboard, onboarding checklist, global search, help drawer,
// troubleshooting guidance, and service-centric traffic modules.
export default {
  overview: {
    title: '概览',
    subtitle: '服务、节点和证书是否正常，以及需要你处理的事。',
    publishService: '发布服务',
    loadingLabel: '概览加载中',
    agentsErrorTitle: '节点列表加载失败',
    agentsErrorFallback: '请检查控制面连接后重试',
    emptyNodesTitle: '还没有节点',
    emptyNodesDesc: '加入一台节点后，就可以在它上面发布服务。',
    emptyNodesAction: '加入节点',
    emptyServicesTitle: '还没有发布服务',
    emptyServicesDesc: '已有节点可用，选择一种访问方式开始。',
    emptyServicesWeb: '发布网站',
    emptyServicesPort: '转发端口',
    nodesTitle: '节点',
    viewAllNodes: '查看全部节点',
    health: {
      ariaLabel: '整体运行状况',
      loading: '正在检查运行状况…',
      loadingSub: '马上就好。',
      error: '暂时无法获取运行状况',
      errorSub: '其余信息不受影响，可以稍后重试。',
      attention: '有 {count} 件事需要处理',
      attentionSub: '优先显示影响服务访问的问题。',
      clear: '一切正常',
      clearSub: '服务、节点和证书都运行正常。',
      empty: '还没有发布服务',
      emptySub: '发布第一个网站或端口后，这里会显示它的运行状况。',
      statsAria: '关键数字',
      services: '服务',
      servicesDetail: '网站 {web} · 端口 {port}',
      nodes: '节点在线',
      nodesAllOnline: '全部在线',
      nodesOffline: '{count} 个离线',
      nodesFailed: '{count} 个同步失败',
      certs: '证书',
      certsExpiring: '{count} 个即将过期',
      certsHealthy: '均在有效期内',
      unknown: '—'
    },
    attentionList: {
      ariaLabel: '需要处理的事项',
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
          hint: '这些节点上的服务暂时无法访问',
          action: '查看节点'
        },
        blocked: {
          title: '{count} 个节点的流量被阻断',
          hint: '流量额度或策略已暂停这些节点的转发',
          action: '查看节点'
        },
        sync: {
          title: '{count} 个节点同步失败',
          hint: '最新配置没有在这些节点上生效',
          action: '查看节点'
        },
        services: {
          title: '{count} 个服务运行异常',
          hint: '失败、部分生效或等待节点升级',
          action: '查看服务'
        },
        upgrade: {
          title: '{count} 个节点需要升级',
          hint: '升级前会继续运行上次生效的配置',
          action: '升级指引'
        },
        certs: {
          title: '{count} 个证书即将过期',
          hint: '30 天内到期，请确认自动续期正常',
          action: '查看证书'
        }
      }
    },
    nodes: {
      ariaLabel: '需要关注的节点',
      healthy: '{count} 个节点全部在线并已同步',
      moreAttention: '还有 {count} 个需要关注的节点'
    },
    tiles: {
      synced: '已同步',
      pending: '待同步',
      failed: '同步失败',
      offline: '离线',
      needsUpgrade: '需升级',
      unknown: '未知',
      webCount: '网站 {count}',
      portCount: '端口 {count}'
    },
    onboarding: {
      checkAction: '查看节点状态',
      checkHint: '暂时无法确认有可用节点。请在节点页查看同步进度和需要处理的问题。',
      checkTitle: '检查节点是否就绪',
      upgradeAction: '查看节点升级指引',
      upgradeHint: '在线机器的版本还不能接收服务配置。按照节点页的升级指引更新一台即可。',
      upgradeTitle: '先升级节点，再发布',
      offlineAction: '查看离线节点',
      offlineHint: '已接入的机器都离线了。打开节点页检查连接，恢复后回到这里继续。',
      offlineTitle: '先让节点恢复在线',
      joinAction: '加入节点',
      joinHint: '节点是帮你转发访问请求的机器。在节点页加入一台机器，等它上线后再回来发布。',
      joinTitle: '先连接一台机器',
      notices: '{count} 项提醒',
      details: '运行概况',
      resume: '恢复新手引导',
      ariaLabel: '新手上手清单',
      title: '三步发布你的第一个服务',
      desc: '进度会根据真实数据自动更新，随时可以从“帮助”重新打开。',
      progress: '{done} / {total}',
      skip: '跳过引导',
      close: '收起清单',
      completedBanner: '全部步骤已完成，随时可以从右上角“帮助”重新打开此清单。',
      done: '已完成',
      stepNodeTitle: '确认在线节点',
      stepNodeHint: '至少有 1 台节点在线即可接收服务配置',
      stepNodeReady: '{count} 个节点在线',
      stepNodeAction: '管理节点',
      stepServiceTitle: '发布第一个服务',
      stepServiceHint: '想用域名访问 Emby、NAS 或网站？准备好应用地址和域名。游戏或 SSH 可以直接转发端口。',
      stepServiceWeb: '发布网站',
      stepServicePort: '转发端口',
      stepServiceReady: '已发布 {count} 个服务',
      stepVerifyTitle: '试着从外部访问',
      stepVerifyHint: '从另一张网络打开网站或连接端口。如果还不能访问，打开服务详情检查进度。',
      stepVerifyWaiting: '请先完成第二步发布服务',
      stepVerifyOpen: '打开访问地址',
      stepVerifyInspect: '查看服务详情',
      stepVerifyConfirm: '我已确认可访问',
      stepVerifyConfirmed: '已确认客户端访问',
      stepLabels: {
        node: '节点就绪',
        service: '发布服务',
        verify: '外部验证'
      },
      quickStartTitle: '常用起步场景',
      quickStartDesc: '选一个常见场景直接进入配置，或先接入更多机器。',
      quickWebTitle: '用域名访问 Emby / NAS / 网站',
      quickWebDesc: '自动准备 HTTPS 证书，支持媒体流加速与内网穿透。',
      quickPortTitle: '转发游戏 / SSH / 数据库端口',
      quickPortDesc: '支持单端口、端口段与 TCP+UDP 同步转发。',
      quickNodeTitle: '接入远程服务器或家庭电脑',
      quickNodeDesc: '支持 Linux、macOS 与 Windows 一键加入节点。',
      quickNodeAction: '管理或加入节点'
    },
    traffic: {
      loading: '流量统计加载中',
      errorTitle: '流量数据加载失败',
      errorFallback: '无法获取流量统计数据，请稍后重试。',
      trendTitle: '流量趋势',
      viewAria: '趋势视角',
      granularityAria: '趋势粒度',
      byNode: '按节点',
      byService: '按服务',
      granularityHour: '小时',
      granularityDay: '日',
      granularityMonth: '月',
      allNodes: '全部节点',
      healthBadge: '概览',
      nodesCount: '{count} 个节点',
      used: '已用',
      remaining: '剩余',
      usage: '占比',
      unlimited: '无限制',
      noQuota: '未设置额度',
      availableQuota: '可用额度',
      ofQuota: '占额度 {pct}%',
      usedOverQuota: '已用 / 额度',
      emptyTrendTitle: '暂无流量数据',
      emptyTrendDesc: '节点上报流量后将在此显示趋势',
      topTitle: '流量 TOP',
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
        analyze: '分析',
        remaining: '剩余',
        manage: '管理',
        upDown: '上行 / 下行',
        currentRate: '当前速率',
        unlimited: '无限制',
        noMonthlyQuota: '未设置月额度',
        quotaSub: '占额度 {pct}% · 额度 {quota}'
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
    clearAria: '清除搜索',
    partialWarning: '部分资源请求失败，结果可能不完整',
    retry: '重试',
    searching: '搜索中…',
    quickNavAria: '快捷导航',
    quickNavTitle: '快捷导航',
    navBadge: '导航',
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
      plugin: '插件',
      relay: 'Relay'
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
    hintSelect: '选择',
    hintOpen: '打开',
    hintClose: '关闭',
    groups: {
      services: '服务',
      agents: '节点',
      plugins: '已安装插件',
      certs: '证书',
      relays: 'Relay 监听器'
    },
    types: {
      webService: '网站',
      portService: '端口',
      service: '服务',
      agent: '节点',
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
      web: '用域名访问网站',
      webDesc: '先填访问域名，再填应用地址',
      media: '发布 Emby 或 Jellyfin',
      mediaDesc: '用域名访问影音库',
      port: '转发端口',
      portDesc: '让客户端连接另一台机器',
      game: '连接游戏服务器',
      gameDesc: '转发游戏端口',
      proxy: '创建代理入口',
      proxyDesc: '为 SOCKS 或 HTTP 设置登录凭据',
      attention: '排查打不开的服务',
      attentionDesc: '查看需要处理的服务',
      overview: '概览',
      overviewDesc: '服务统计、节点健康与流量趋势',
      services: '服务中心',
      servicesDesc: '统一管理网站与端口转发服务',
      serviceCreate: '发布新服务',
      serviceCreateDesc: '创建网站或端口转发服务',
      agents: '节点管理',
      agentsDesc: '查看、接入与升级 Agent 节点',
      certs: '公网证书',
      certsDesc: '管理与自动签发 HTTPS 证书',
      logs: '日志中心',
      logsDesc: '查看代理访问、节点运行与操作审计日志',
      notifications: '通知中心',
      notificationsDesc: '管理主动告警渠道与投递历史',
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
    drawerSubtitle: '快速上手、常见故障排查与文档入口',
    onboardingTitle: '新手上手清单',
    onboardingDesc: '按在线节点、发布第一个服务和确认访问三步完成初次接入。',
    onboardingProgress: '已完成 {done}/{total}',
    reopenOnboarding: '重新打开上手引导',
    publishService: '发布服务',
    troubleshootingTitle: '常见故障排查',
    troubleshootingDesc: '遇到端口不通、域名未解析、证书失败或节点版本受限时按步骤排查。',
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
