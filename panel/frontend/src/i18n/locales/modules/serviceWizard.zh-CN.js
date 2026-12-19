// Service publisher strings (zh-CN).
export default {
  serviceWizard: {
    pageTitle: '发布服务',
    pageDescription: '填好访问地址和后端目标即可发布，顶部实时预览流量路径。',
    backToServices: '返回服务列表',
    exitConfirmTitle: '放弃当前填写的内容？',
    exitConfirmBody: '离开后不会创建任何服务，已填写的内容不会保存。',
    exitStay: '继续填写',
    exitLeave: '确认离开',
    actions: {
      confirmPublish: '确认发布',
      cancel: '取消',
      refreshPreview: '重新计算',
      createService: '发布',
      creating: '正在发布…',
      viewService: '查看服务',
      createAnother: '再发布一个',
      backToList: '返回服务列表'
    },
    typeStep: {
      kindAria: '服务类型',
      webTitle: '网站',
      webDescription: '用域名访问，自动 HTTPS',
      portTitle: '端口转发',
      portDescription: 'TCP / UDP 端口直接转发',
      templatesHeading: '常用模板',
      templates: {
        webEmby: {
          title: 'Emby / Jellyfin 媒体库',
          desc: '默认指向 8096 端口，开启 HTTPS 自动跳转与播放加速。'
        },
        webNas: {
          title: 'NAS / 内网 Web 后台',
          desc: '反向代理内网 HTTP 管理界面，自动准备 HTTPS 证书。'
        },
        webSite: {
          title: '网站 / 博客 / API',
          desc: '标准 HTTPS 网站发布，支持自动跳转与 HTTP/3。'
        },
        webCustom: {
          title: '自定义网站服务',
          desc: '空白起点，按实际后端地址与域名填写。'
        },
        portSsh: {
          title: 'SSH 远程管理（TCP）',
          desc: '将外网端口映射到内网 22 端口，直连或经 Relay 转发。'
        },
        portGameTcp: {
          title: '游戏服务器（TCP 单端口）',
          desc: '例如 Minecraft 25565 端口转发。'
        },
        portRange: {
          title: '连续端口段转发',
          desc: '一次转发一段连续端口（最多 1000 个），支持偏移或固定后端端口。'
        },
        portDatabase: {
          title: '数据库服务（MySQL / PostgreSQL）',
          desc: '转发 3306 等数据库端口，可按需开启自动 Relay。'
        },
        portTlsSni: {
          title: 'TLS 按域名分流（共享 443）',
          desc: '无需卸载证书，根据 TLS SNI 域名将同一端口流量透传到不同后端。'
        },
        portProxy: {
          title: '代理入口（SOCKS / HTTP）',
          desc: '在入口节点提供带账号密码认证的代理入口。'
        }
      }
    },
    backendStep: {
      entryNodeLabel: '入口节点',
      entryNodeDesc: '外部客户端连接的节点（通常有公网 IP 或已解析域名）。',
      entryNodePlaceholder: '选择入口节点',
      serviceNodeLabel: '服务侧节点',
      serviceNodeDesc: '实际访问后端的节点；留空表示由入口节点直接访问后端。',
      serviceNodeSameAsEntry: '与入口节点相同（直连）',
      localhostNoticeTitle: '本机与内网地址说明',
      localhostNoticeBody: '填写 127.0.0.1、localhost 或内网 IP（如 192.168.x.x）时，按「服务侧节点」所在网络解释，不会误接到入口节点自身。',
      nodeOfflineWarning: '所选节点当前离线，无法立即下发配置。',
      nodeNeedsUpgradeWarning: '所选节点需要升级到支持服务协议 v2 的版本，保存后会在升级完成后生效。',
      proxyNoBackendTitle: '代理入口不需要固定后端',
      proxyNoBackendBody: '代理入口按客户端请求动态连接目标地址，只需设置监听端口和账号认证。',
      nodeOnline: '在线',
      nodeOffline: '离线',
      nodeNeedsUpgrade: '需升级'
    },
    entryStep: {
      nameLabel: '服务名称',
      nameDesc: '留空时使用访问域名或协议端口作为名称。',
      namePlaceholderWeb: '例如：Emby 家庭影院',
      namePlaceholderPort: '例如：Minecraft 服务器',
      portModeLabel: '接入方式',
      portModes: {
        single: '单端口',
        singleDesc: '一个公网端口转发到后端',
        range: '端口段',
        rangeDesc: '连续端口，最多 1000 个',
        tlsSni: 'TLS 按域名分流',
        tlsSniDesc: '多个服务共享 443 等端口',
        proxy: '代理入口',
        proxyDesc: 'SOCKS / HTTP 代理，可加认证'
      }
    },
    composer: {
      typeTitle: '发布什么',
      targetTitleWeb: '后端与访问地址',
      targetTitlePort: '端口与后端',
      nodesTitle: '节点与路径',
      nodesChange: '更改',
      nodesDone: '收起',
      routeOptions: '路径选项',
      nodesNone: '尚未选择入口节点',
      nodesVia: '经 {entry} 直接访问后端',
      nodesViaRelay: '从 {entry} 进入，由 {service} 访问后端（Relay）',
      nodesViaCustom: '从 {entry} 进入，按自定义 Relay 路径访问后端',
      moreTitle: '更多选项',
      moreDesc: '名称、标签、HTTPS 跳转与高级设置，发布后也可以修改。',
      moreHasError: '更多选项中有需要修正的内容',
      httpsTitle: 'HTTPS',
      httpsTipLabel: 'HTTPS 证书说明',
      httpsAutoPrepare: '发布时会优先复用匹配域名的有效证书，否则用已配置的 HTTP-01 / DNS-01 自动签发；签发失败不会悄悄降级为 HTTP。',
      httpOnlyHint: '当前访问地址是 http://，不需要证书。如需 HTTPS 跳转和 HTTP/3，请把访问地址改为 https://。',
      advancedTitle: '高级设置',
      summaryTitle: '发布摘要',
      incompleteTitle: '还需要填写',
      fixTitle: '请先修正',
      compactIncomplete: '还需填写 {count} 项',
      compactErrors: '{count} 个问题需要修正',
      compactLoading: '正在试算…',
      compactReady: '可以发布：{address}',
      missing: {
        entryNode: '选择入口节点',
        backendUrl: '后端地址',
        pluginProvider: '插件实例与提供方',
        frontendUrl: '访问域名',
        listenPort: '对外端口',
        portBackend: '后端主机和端口',
        sniHosts: 'SNI 域名（或开启兜底）',
        listenPortEnd: '结束端口'
      },
      summary: {
        address: '访问地址',
        backend: '后端',
        route: '请求路径',
        direct: '直连',
        relay: 'Relay',
        routeDirect: '{entry} → 后端',
        routeRelay: '{entry} → {service} → 后端',
        certPending: '试算后显示证书处理方式'
      }
    },
    confirmStep: {
      loadingTitle: '正在试算路径与证书…',
      errorTitle: '发现配置问题，修正后才能发布',
      networkErrorTitle: '试算请求失败',
      readyBannerTitle: '试算通过，可以发布',
      backendsProxy: '动态代理（无固定后端）',
      dialNodeLabel: '访问后端的节点',
      udpUndeterminedTitle: 'UDP 连通性无法自动探测',
      udpUndeterminedBody: '默认使用直连路径；如果入口节点无法直达后端，请在「节点与路径」中选择 Relay。',
      planListenerTitle: 'Relay 监听器',
      listenerSharedYes: '共享监听器（保持原样）',
      listenerSharedNo: '服务专用监听器',
      listenerActions: {
        create: '自动创建新监听器',
        reuse_dedicated: '复用该服务专用监听器',
        reuse_shared: '复用现有共享监听器',
        explicit: '使用指定监听器'
      },
      planCertTitle: 'HTTPS 证书',
      certActions: {
        reuse: '复用已有证书',
        issue: '自动签发新证书'
      },
      warningsTitle: '注意事项',
      noListenerNeeded: '入口节点可直接到达后端，无需 Relay 监听器。'
    },
    progressStep: {
      submittingTitle: '正在保存并下发服务配置…',
      submittingBody: '正在提交服务定义并生成节点配置版本，请稍候。',
      acceptedTitle: '服务已保存，正在等待节点生效',
      activeTitle: '服务已生效',
      blockedTitle: '服务已保存，等待节点升级后生效',
      degradedTitle: '服务已保存，部分环节需要关注',
      failedTitle: '服务发布失败',
      pollingHint: '页面会自动刷新生效状态。',
      serviceIdLabel: '服务 ID',
      accessUrlLabel: '访问地址',
      operationLabel: '下发任务',
      nodesTitle: '节点生效状态',
      nodeApplied: '已生效',
      nodePending: '待生效',
      nodeBlocked: '需升级',
      nodeOffline: '节点离线',
      nodeFailed: '生效失败',
      nextStepsTitle: '下一步',
      verifyCommandLabel: '验证命令（在外部客户端运行）',
      portVerifyBody: '请在入口节点的防火墙或云安全组放行对应端口，再从外部客户端验证连通性（例如用 nc / ssh / 游戏客户端连接 {target}）。',
      firewallWebBody: '请把域名解析到入口节点，并在防火墙或云安全组放行 80 / 443 端口。',
      certHintBody: '新签发证书需要域名已解析到入口节点且验证端口可用，可在服务详情查看签发进度或重试。',
      backToConfirm: '返回修改'
    },
    validation: {
      frontendUrlRequired: '请输入有效的 http:// 或 https:// 访问地址',
      backendUrlRequired: '请填写有效的 http:// 或 https:// 后端地址',
      portRequired: '请输入 1-65535 之间的端口',
      portRangeInvalid: '结束端口必须大于等于起始端口，且范围不超过 1000 个端口',
      udpSniUnsupported: 'UDP 不支持 TLS 按域名分流，请改用 TCP',
      portBackendRequired: '请至少填写一个有效的后端主机和端口（1-65535）',
      proxyAuthUsernameRequired: '启用代理认证时必须填写用户名'
    },
    workbench: {
      requiredAria: '必填信息',
      confirmCreateTitle: '确认发布',
      confirmCreateSubtitle: '核对以下信息后发布，发布后会显示各节点的生效进度。',
      confirmHighRiskBadge: '影响流量',
      confirmMetaOnlyBadge: '不中断连接',
      confirmPreviewCert: 'HTTPS 证书',
      confirmPreviewRelay: '自动中继',
      collapseAll: '全部收起',
      createTitle: '发布新服务',
      cloneTitle: '复制服务',
      editTitle: '编辑服务',
      cloneNotice: '已复制原服务的非冲突配置，请填写新的访问域名或端口后再发布。',
      cloneNameSuffix: '（副本）',
      discardTitle: '放弃未保存的更改？',
      discardBody: '关闭后当前修改不会保存。',
      presetLabel: '常用场景预设',
      presetApplied: '已应用「{name}」预设：{summary}',
      presetReset: '取消预设',
      presetHighlights: {
        webEmby: 'HTTPS 自动跳转 + Rillight 媒体流式加速',
        webNas: 'HTTPS 自动跳转 + 自动准备证书',
        webSite: 'HTTPS 自动跳转 + 标准网站反代'
      },
      quickPortsLabel: '常用端口快捷填充',
      quickPorts: {
        ssh: 'SSH (22)',
        game: '游戏 (25565)',
        database: '数据库 (3306)'
      },
      crossNodeToggle: '后端在另一台节点上（跨节点转发）',
      crossNodeHint: '开启后可指定后端所在节点，系统会自动选择或建立中转路径。',
      httpsAutoNotice: '将优先复用匹配证书，否则自动签发 HTTPS 证书；签发失败不会悄悄降级为 HTTP。',
      previewBar: {
        aria: '实时流量路径预览',
        entryPlaceholderWeb: '填写访问域名',
        entryPlaceholderPort: '填写对外端口',
        backendPlaceholder: '填写后端地址',
        singleNode: '直连本机',
        autoRelay: '经 {entry} → {service}',
        customRelay: '自定义 {hops} 跳中转',
        checkingHint: '正在检测冲突与证书…',
        certReuseHint: '将复用已有证书（{domain}）',
        certIssueHint: '发布后自动签发证书（{domain}）',
        conflictHint: '检测到冲突：{message}',
        httpsRedirectBadge: 'HTTP 自动跳转',
        authBadge: '需认证',
        proxyEntryTarget: '按客户端请求动态转发'
      },
      result: {
        detailsToggle: '查看下发详情',
        detailsHide: '收起下发详情',
        done: '完成'
      }
    }
  }
}
