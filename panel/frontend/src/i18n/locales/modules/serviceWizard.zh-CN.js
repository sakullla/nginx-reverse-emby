// Service publisher strings (zh-CN).
export default {
  serviceWizard: {
    pageTitle: '发布服务',
    pageDescription: '选择访问方式，核对地址后再发布。',
    backToServices: '返回服务列表',
    exitConfirmTitle: '放弃当前填写的内容？',
    exitConfirmBody: '离开后不会创建任何服务，已填写的内容不会保存。',
    exitStay: '继续填写',
    exitLeave: '确认离开',
    guide: {
      appAddress: '转发到哪个应用地址？',
      domain: '想用哪个域名访问？',
      domainQuestion: '还没有域名，或不知道怎么设置解析？',
      domainHelp: '先准备一个自己管理的域名。到域名服务商的 DNS 设置，为上面填写的域名添加 A 或 AAAA 记录，指向「{node}」的公网 IP。若使用主机名，添加 CNAME 记录。可在服务器控制台查询地址。设置好后回到这里继续，已填写的内容会保留。',
      dnsTarget: '入口主机地址，请先核对公网解析目标',
      httpWarning: 'HTTP 不加密，访问内容和登录信息可能被他人读取。建议使用 HTTPS。',
      appPort: '转发到哪个目标主机和端口？',
      host: '目标主机',
      port: '应用端口',
      entryMachine: '访客先连接哪台机器？',
      appMachine: '哪台机器能访问应用？',
      localTarget: '请确认「{node}」能打开这个地址。localhost 和 127.0.0.1 指这台机器自身。',
      unknownMachine: '无法确认原来选中的机器。请检查连接或重新选择。',
      options: '更多设置',
      webOptions: '名称、多地址、插件来源、HTTPS 与高级选项',
      portOptions: '名称、多个目标、监听地址与高级选项',
      otherModes: '转发多个端口、按域名分流或创建代理入口',
      confirmLabel: '发布后',
      confirmWeb: '访问 {access} 将转到 {target}。',
      confirmPort: '客户端连接 {access}，请求将转到 {target}。',
      autoHttps: '优先复用有效证书，否则自动申请。申请成功后才能使用 HTTPS。',
      listenScope: '监听范围',
      allInterfaces: '入口机器的全部 IPv4 地址，请核对防火墙的放行范围。',
      auth: '代理认证',
      password: '需要账号和密码',
      noAuth: '未启用认证。任何能连接此端口的人都能使用代理。',
      timeout: '暂时无法确认是否已发布。请先在服务列表中查找该地址，避免重复创建。',
      checkList: '在新标签页核对服务'
    },
    actions: {
      confirmPublish: '确认发布',
      cancel: '取消',
      refreshPreview: '重新计算',
      createService: '核对并发布',
      creating: '正在发布…',
      viewService: '查看服务',
      createAnother: '再发布一个',
      backToList: '返回服务列表'
    },
    typeStep: {
      kindAria: '服务类型',
      webTitle: '网站',
      webDescription: '用域名打开应用',
      portTitle: '端口转发',
      portDescription: '连接游戏或 SSH',
      templatesHeading: '常用模板',
      templates: {
        webEmby: {
          title: 'Emby / Jellyfin 媒体库',
          desc: '开启 HTTPS 自动跳转与播放加速。'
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
      targetTitleWeb: '访问地址与后端',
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
        backendUrl: '应用地址',
        pluginProvider: '插件实例与提供方',
        frontendUrl: '访问域名',
        listenPort: '对外端口',
        portBackend: '应用主机和端口',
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
      backToConfirm: '返回修改',
      timeline: {
        aria: '服务发布实时进度',
        saved: '配置已保存',
        savedDesc: '已写入控制面并分配下发任务',
        nodes: '节点同步生效',
        nodesDone: '全部关联节点已应用最新配置',
        nodesWaiting: '正在等待入口及中继节点应用配置…',
        nodesBlocked: '节点离线或需升级，等待恢复后自动下发',
        nodesFailed: '节点应用配置失败，请检查下方原因',
        cert: 'HTTPS 证书就绪',
        certDone: 'HTTPS 证书已就绪',
        certSkipped: '当前入口无需 HTTPS 证书',
        certWaiting: '正在自动签发或准备证书…',
        certFailed: '证书签发失败，请检查域名解析与验证端口后重试',
        ready: '外部访问就绪',
        readyDone: '入口与配置均已就绪，现在可以试着访问或连接',
        readyWaiting: '完成前面步骤后即可对外提供访问',
        readyBlocked: '存在受阻步骤，修复后即可正常访问',
        retrying: '正在重试…',
        retryAction: '原地重试',
        copyFirewall: '复制防火墙放行命令',
        editService: '前往修改配置'
      }
    },
    validation: {
      frontendUrlRequired: '请输入有效的 http:// 或 https:// 访问地址',
      backendUrlRequired: '请填写有效的 http:// 或 https:// 后端地址',
      portRequired: '请输入 1-65535 之间的端口',
      portRangeInvalid: '结束端口必须大于等于起始端口，且范围不超过 1000 个端口',
      udpSniUnsupported: 'UDP 不支持 TLS 按域名分流，请改用 TCP',
      proxyTcpUdpUnsupported: '代理入口暂不支持 TCP + UDP 同步发布，请改选 TCP 或 UDP',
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
      presetLabel: '常用设置（可选）',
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
      crossNodeToggle: '另一台机器才能访问应用',
      crossNodeHint: '选择能访问应用的机器，系统会自动安排中转。',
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
      },
      portModeSwitch: {
        confirmPrompt: '「{mode}」不支持 {protocol}，切换后将保留端口与配置并将协议调整为 TCP。确认切换吗？',
        confirmAction: '切换为 TCP 并继续',
        cancelAction: '保留当前模式',
        undoAction: '撤销切换',
        incompatibleNotice: '已切换到「{mode}」（不支持 {protocol}），已保留端口与配置并将协议调整为 TCP。',
        tcpUdpHint: '将同时监听并转发 TCP 与 UDP 流量（无需重复创建两条服务）。'
      },
      preflight: {
        title: '发布前即时预检（可选，不阻断保存）',
        testBackend: '测试后端连通性',
        testingBackend: '正在测试后端…',
        checkDns: '核对域名 DNS',
        checkingDns: '正在查询 DNS…',
        runAll: '一键预检',
        staleHint: '配置已变更，可重新点击测试以获取最新结果。',
        nonBlockingNote: '预检未通过仍可手动保存发布（例如后端稍后启动或 DNS 尚未生效）。',
        backendReachable: '后端可达（{node} · {latency}ms{http}）',
        backendReachableTcpUdp: '后端 TCP 侧可达（{node} · {latency}ms；UDP 为无连接协议无需握手）',
        backendUnreachable: '后端不可达（{node}）：{reason}',
        backendUnsupported: '后端说明（{node}）：{reason}',
        backendUntested: '后端未完成探测（{node}）：{reason}',
        tlsDetailToggle: '查看 TLS 详细错误',
        reasons: {
          connection_refused: '目标地址拒绝连接，请确认后端服务已启动并监听该端口。',
          timeout: '等待后端响应超时，请检查后端状态与内网防火墙策略。',
          dns_failed: '目标节点无法解析后端主机名，请检查内网 DNS 或改用 IP 地址。',
          tls_error: '连接后端时 TLS 握手或证书校验失败，请检查后端 HTTPS 配置。',
          probe_unavailable: '当前无法向目标节点下发探测任务，请稍后重试。',
          unreachable: '目标节点无法访问该后端地址，请检查网络路由与监听配置。',
          agent_offline: '目标节点当前离线，暂时无法执行后端连通性测试。',
          udp_connectionless: 'UDP 为无连接协议，无法通过握手验证应用存活；目标地址与端口格式有效。',
          proxy_mode: '代理入口按客户端请求动态转发，无固定后端可供探测。',
          plugin_backend: '插件后端运行在节点插件运行时内，无需网络连通性探测。',
          invalid_target: '请先填写有效的后端地址与端口后再测试连通性。'
        },
        dnsMatched: '域名 {domain} 已解析到入口节点',
        dnsMismatch: '域名 {domain} 当前解析为 {resolved}，与入口节点 {expected} 不符',
        dnsUnresolved: '域名 {domain} 尚未解析',
        dnsEntryIpUnknown: '域名 {domain} 解析为 {resolved}；入口节点未上报公网 IP，请自行核对是否一致',
        dnsIpLiteral: '当前使用 IP 地址直连，无需配置 DNS 记录',
        dnsTimeout: 'DNS 查询超时，可稍后重试或直接保存',
        dnsInvalidDomain: '请先填写有效的网站地址或域名后再核对 DNS',
        dnsSuggestedRecord: '建议添加 {type} 记录指向',
        dnsNoExpectedIp: '入口节点未上报公网 IP，请在服务器公网信息中确认 IP 后添加 A/AAAA 记录。',
        firewallTitleWindows: 'Windows 防火墙放行提醒（入口节点为 Windows）',
        firewallTitleLinux: 'Linux 防火墙放行提醒',
        firewallDesc: '若外部客户端无法访问，请在入口节点放行对应入站端口：',
        requestFailed: '预检请求失败，请稍后重试（不影响手动保存）。'
      }
    }
  }
}
