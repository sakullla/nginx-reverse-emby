// Service creation wizard strings (zh-CN).
export default {
  serviceWizard: {
    pageTitle: '发布新服务',
    pageDescription: '按场景选择发布网站或转发端口，向导将自动规划连接路径与 HTTPS 证书。',
    backToServices: '返回服务列表',
    exitConfirmTitle: '放弃当前配置？',
    exitConfirmBody: '离开后将不会创建任何服务，当前已填写的内容不会保存。',
    exitStay: '继续填写',
    exitLeave: '确认离开',
    steps: {
      type: '类型与模板',
      backend: '后端与节点',
      entry: '访问入口',
      pathHttps: '路径与 HTTPS',
      confirm: '确认计划',
      progress: '提交进度'
    },
    actions: {
      previous: '上一步',
      next: '下一步',
      cancel: '取消',
      previewAndContinue: '预览计划并继续',
      refreshPreview: '重新计算计划',
      createService: '确认并发布服务',
      creating: '正在发布…',
      viewService: '查看服务详情',
      createAnother: '再发布一个服务',
      backToList: '返回服务列表',
      fixField: '前往修改',
      expandAdvanced: '展开高级设置（可选）',
      collapseAdvanced: '收起高级设置'
    },
    typeStep: {
      heading: '你想发布什么类型的服务？',
      subtitle: '先选择服务类型，也可以直接套用常见场景模板快速预填参数。',
      webTitle: '发布网站（HTTP / HTTPS）',
      webDescription: '通过域名和自动 HTTPS 暴露 Web 应用、媒体服务或管理后台。',
      webExamples: '典型场景：Emby / Jellyfin、NAS 面板、博客、API 网关',
      portTitle: '转发端口（TCP / UDP）',
      portDescription: '将公网端口或端口段直接转发到内网服务，支持 TLS 按域名分流和代理入口。',
      portExamples: '典型场景：SSH、游戏服、数据库、TLS SNI 共享 443、SOCKS/HTTP 代理',
      templatesHeading: '常用场景模板',
      templatesSubtitle: '点击模板可预填典型端口与推荐选项，后续步骤随时可修改。',
      templateSelected: '已选模板',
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
      heading: '填写后端地址与所在节点',
      subtitle: '明确后端服务运行在哪个节点、由哪个入口节点对外提供访问。',
      entryNodeLabel: '入口节点',
      entryNodeDesc: '外部客户端连接的目标节点（通常具有公网 IP 或已解析域名）。',
      entryNodePlaceholder: '选择入口节点',
      serviceNodeLabel: '服务侧节点',
      serviceNodeDesc: '实际访问后端的节点；留空或与入口节点相同时，将直接从入口节点访问后端。',
      serviceNodeSameAsEntry: '与入口节点相同（单机 / 直连）',
      localhostNoticeTitle: '私网与本机地址说明',
      localhostNoticeBody: '填写 127.0.0.1、localhost 或内网 IP（如 192.168.x.x）时，系统会按「服务侧节点」所在网络解释，绝不会误接到入口节点自身的本机地址。',
      nodeOfflineWarning: '所选节点当前离线，无法立即下发配置。',
      nodeNeedsUpgradeWarning: '所选节点需要升级到支持服务协议 v2 的版本，保存后变更将在升级完成后生效。',
      proxyNoBackendTitle: '代理入口模式无需配置固定后端',
      proxyNoBackendBody: '代理入口会根据客户端请求动态连接目标地址，下一步可配置监听端口与账号认证。',
      nodeOnline: '在线',
      nodeOffline: '离线',
      nodeNeedsUpgrade: '需升级'
    },
    entryStep: {
      headingWeb: '配置网站访问入口',
      subtitleWeb: '填写用户通过浏览器访问的域名与协议。',
      headingPort: '配置端口转发入口',
      subtitlePort: '选择传输协议、接入模式与对外监听端口。',
      nameLabel: '服务名称',
      nameDesc: '留空时自动使用访问域名或协议端口作为名称，方便在列表中识别。',
      namePlaceholderWeb: '例如：Emby 家庭影院（可选）',
      namePlaceholderPort: '例如：Minecraft 服务器（可选）',
      portModeLabel: '接入模式',
      portModeDesc: '按实际使用场景选择最合适的端口接入方式。',
      missingBackendAction: '返回填写后端',
      portModes: {
        single: '单端口转发',
        singleDesc: '将一个公网端口转发到后端地址。',
        range: '连续端口段',
        rangeDesc: '转发一段连续端口（最多 1000 个）。',
        tlsSni: 'TLS 按域名分流',
        tlsSniDesc: '在 443 等端口上按域名透传 HTTPS/TLS 流量，支持多个服务共享同一端口。',
        proxy: '代理入口',
        proxyDesc: '提供 SOCKS / HTTP 代理入口并可配置账号密码鉴权。'
      }
    },
    pathHttpsStep: {
      heading: '路径规划与 HTTPS 设置',
      subtitle: '默认会自动选择最优路径并处理 HTTPS 证书，无需手动创建 Relay 监听器。',
      httpsSectionTitle: 'HTTPS 证书与协议选项',
      httpsAutoPrepareTitle: '自动准备 HTTPS 证书',
      httpsAutoPrepareBody: '提交时控制面会优先复用匹配域名的有效证书，或自动使用已配置的 HTTP-01 / DNS-01 方式签发；证书签发失败时不会静默降级为 HTTP。',
      httpOnlyNoticeTitle: '当前入口为 HTTP 协议',
      httpOnlyNoticeBody: 'HTTP 入口不需要申请 TLS 证书。如需启用自动 HTTPS、跳转与 HTTP/3，可返回上一步将入口协议切换为 https://。',
      advancedTitle: '高级设置（可选）',
      advancedDesc: '如需立即调整多后端、安全响应头、Basic Auth、PROXY Protocol 或自定义多跳 Relay，可在此展开；也可以先发布，之后在服务详情页随时修改。'
    },
    confirmStep: {
      heading: '确认发布计划',
      subtitle: '以下计划由控制面实时试算生成，不会立即写入配置。',
      loadingTitle: '正在计算路径与证书计划…',
      loadingBody: '正在检查节点状态、端口冲突、连接路径与证书可用性。',
      errorTitle: '发现配置问题，请修正后再发布',
      networkErrorTitle: '试算请求失败',
      summaryTitle: '服务概览',
      entryLabel: '访问入口',
      kindLabel: '服务类型',
      kindWeb: '网站服务（HTTP/HTTPS）',
      kindPort: '端口服务（TCP/UDP）',
      nameLabel: '服务名称',
      entryNodeLabel: '入口节点',
      serviceNodeLabel: '服务侧节点',
      backendsLabel: '后端目标',
      backendsProxy: '动态代理（无固定后端）',
      planPathTitle: '连接路径计划',
      pathModeLabel: '计划路径',
      pathSummaryLabel: '流量走向',
      dialNodeLabel: '实际访问后端的节点',
      pathModes: {
        auto: '自动判断',
        direct: '直连（不创建监听器）',
        relay: '经服务侧节点 Relay',
        custom: '自定义多跳 Relay'
      },
      udpUndeterminedTitle: 'UDP 连通性无法自动探测',
      udpUndeterminedBody: '系统默认采用直连路径；如果入口节点无法直达后端，可返回上一步手动选择 Relay 路径。',
      planListenerTitle: 'Relay 监听器计划',
      listenerActionLabel: '处理方式',
      listenerAgentLabel: '监听节点',
      listenerEndpointLabel: '监听地址',
      listenerSharedLabel: '资源归属',
      listenerSharedYes: '共享监听器（保持原样，不会修改）',
      listenerSharedNo: '服务专用监听器',
      listenerActions: {
        create: '自动创建新监听器',
        reuse_dedicated: '复用该服务专用监听器',
        reuse_shared: '复用现有共享监听器',
        explicit: '使用指定监听器'
      },
      planCertTitle: 'HTTPS 证书计划',
      certActionLabel: '证书处理',
      certDomainLabel: '证书域名',
      certStateLabel: '当前状态',
      certIssuerLabel: '签发方式',
      certActions: {
        reuse: '复用已有证书',
        issue: '自动签发新证书'
      },
      httpsRedirectLabel: 'HTTP → HTTPS 跳转',
      httpsRedirectDesc: '推荐默认开启，可在此直接修改并重新试算 80 端口冲突。',
      httpsRedirectOn: '开启（{status}）',
      httpsRedirectOff: '关闭',
      warningsTitle: '注意事项',
      noListenerNeeded: '入口节点可直接到达后端，无需创建 Relay 监听器。',
      readyBannerTitle: '试算通过，可以发布',
      readyBannerBody: '点击「确认并发布服务」后，配置将保存并下发到受影响节点。'
    },
    progressStep: {
      submittingTitle: '正在保存并下发服务配置…',
      submittingBody: '正在向控制面提交服务定义并生成节点 revision，请稍候。',
      acceptedTitle: '服务已保存，正在等待节点生效',
      activeTitle: '服务已生效并就绪',
      blockedTitle: '服务已保存，等待节点升级后生效',
      degradedTitle: '服务已保存，部分环节需要关注',
      failedTitle: '服务发布失败',
      serviceIdLabel: '服务 ID',
      statusLabel: '当前状态',
      accessUrlLabel: '访问地址',
      operationLabel: '下发任务',
      nodesTitle: '节点生效状态',
      nodeApplied: '已生效',
      nodePending: '待生效',
      nodeBlocked: '需升级',
      nodeOffline: '节点离线',
      nodeFailed: '生效失败',
      portVerifyTitle: '外部访问验证提示',
      portVerifyBody: '请确保入口节点防火墙或云安全组已放行对应端口，随后可从外部客户端验证连通性（例如使用 nc / ssh / 游戏客户端测试 {target}）。',
      certHintTitle: 'HTTPS 证书提示',
      certHintBody: '若为新签发证书，请确保域名 DNS 已指向入口节点且验证端口可用；可在服务详情页查看签发进度或点击重试。',
      backToConfirm: '返回修改配置'
    },
    validation: {
      entryAgentRequired: '请选择入口节点',
      frontendUrlRequired: '请输入有效的 http:// 或 https:// 访问地址',
      backendUrlRequired: '请至少填写一个有效的 http:// 或 https:// 后端地址',
      portRequired: '请输入 1-65535 之间的监听端口',
      portRangeInvalid: '结束端口必须大于等于起始端口，且范围不超过 1000 个端口',
      sniRequired: 'TLS SNI 模式需要至少填写一个域名，或开启兜底路由',
      udpSniUnsupported: 'UDP 协议不支持 TLS SNI 分流，请切换到 TCP',
      portBackendRequired: '请至少填写一个有效的后端主机和端口（1-65535）',
      proxyAuthUsernameRequired: '启用代理认证时必须填写用户名'
    }
  }
}
