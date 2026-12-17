// Service Center list & detail localization (zh-CN).
export default {
  serviceCenter: {
    common: {
      unnamed: '未命名服务',
      pluginBackend: '插件后端',
      proxyEntryNoBackend: '代理入口（按客户端目标转发）',
      noBackend: '未配置后端',
      multipleBackends: '{first} 等 {count} 个后端'
    },
    kinds: {
      all: '全部',
      web: '网站',
      port: '端口'
    },
    portModes: {
      tlsSni: 'TLS SNI',
      proxy: '代理入口',
      range: '{proto} 端口段'
    },
    status: {
      all: '全部状态',
      active: '运行中',
      pending: '待生效',
      degraded: '部分生效',
      failed: '失败',
      disabled: '已停用',
      blocked: '需升级',
      deleting: '删除中',
      unknown: '未知',
      attentionFallback: '服务存在异常，请查看详情排查。'
    },
    path: {
      auto: '自动路径',
      direct: '直连',
      relay: 'Relay 中继',
      custom: '自定义 Relay'
    },
    certificate: {
      ready: '证书就绪',
      expiresAt: '到期 {date}',
      preparing: '证书准备中',
      failed: '证书失败',
      notReady: '证书未就绪'
    },
    fields: {
      id: '服务 ID',
      name: '服务名称',
      kind: '类型',
      entryAddress: '访问地址',
      entryNode: '入口节点',
      serviceNode: '服务侧节点',
      path: '路径',
      backends: '后端地址',
      certificate: '证书',
      traffic: '流量',
      status: '状态',
      tags: '标签',
      updatedAt: '更新时间'
    },
    actions: {
      create: '发布服务',
      open: '打开',
      openEntry: '打开访问地址',
      editSettings: '编辑设置',
      diagnose: '运行诊断',
      runDiagnostics: '运行诊断',
      retry: '重试',
      delete: '删除服务',
      more: '更多操作',
      enable: '启用',
      disable: '停用',
      bulkMode: '批量管理',
      exitBulk: '退出批量',
      clearFilters: '清除筛选',
      toggleEnabled: '切换服务 {name} 的启用状态',
      viewCards: '卡片视图',
      viewTable: '表格视图',
      viewModeAria: '切换列表视图'
    },
    filters: {
      searchPlaceholder: '搜索服务名、域名、端口、后端或 ID…',
      searchAria: '搜索服务',
      allNodes: '全部节点',
      nodeAria: '按节点筛选',
      allStatuses: '全部状态',
      statusAria: '按状态筛选',
      allTags: '全部标签',
      tagAria: '按标签筛选',
      filterByTag: '按标签 #{tag} 筛选',
      sortAria: '排序方式',
      sortUpdatedDesc: '最近更新',
      sortIdAsc: 'ID 升序',
      sortIdDesc: 'ID 降序',
      sortNameAsc: '名称 A-Z',
      sortStatusAsc: '按状态排序'
    },
    list: {
      tableAria: '服务列表',
      filteredEmptyTitle: '没有匹配的服务',
      filteredEmptyDesc: '调整筛选条件或关键字，或者直接发布一个新服务。',
      summaryCount: '共 {total} 个服务 · 第 {page}/{totalPages} 页',
      pageSizeAria: '每页条数',
      prevPage: '上一页',
      nextPage: '下一页',
      upgradeBannerTitle: '部分节点需要升级',
      upgradeBannerBody: '有 {count} 个节点尚未支持服务中心配置协议，涉及这些节点的服务会显示为“需升级”并暂缓下发新配置。',
      loadErrorTitle: '加载服务列表失败'
    },
    needsUpgrade: {
      cardNotice: '入口节点需升级，变更暂未下发。',
      bannerTitle: '节点需升级，变更未下发',
      bannerBody: '节点 {nodes} 仍为旧版本 Agent，会继续运行最后一次已生效的配置。升级后将自动同步当前服务配置。',
      viewGuide: '查看升级指引'
    },
    cutover: {
      badgeParallel: '平滑切换中',
      badgeReplacing: '切换入口中',
      cardParallelNotice: '新旧入口并行运行，确认无误后可完成或取消切换。',
      cardReplaceNotice: '新入口生效后将自动停用旧入口。',
      parallelTitle: '平滑切换进行中（新旧入口并行）',
      replaceTitle: '入口切换进行中',
      fromNode: '旧入口节点',
      toNode: '新入口节点',
      oldServing: '旧入口仍在服务',
      oldStopping: '旧入口停用中',
      newReady: '新入口已就绪',
      newPreparing: '新入口生效中',
      parallelHelp: '新旧入口当前同时接收流量。确认新入口可正常访问后，点击“完成切换”移除旧入口，或点击“取消切换”恢复原入口。',
      replaceHelp: '新入口在目标节点生效后将自动停用旧入口；若新入口失败，旧入口会保持运行。',
      completeBtn: '完成切换',
      cancelBtn: '取消切换'
    },
    deleting: {
      cardNotice: '删除待生效，等待节点应用移除。',
      bannerTitle: '正在删除服务',
      bannerBody: '已向相关节点下发移除指令。若节点离线，服务会保持“删除中”直到节点上线完成清理。以下共享资源会保留：'
    },
    delete: {
      title: '删除服务',
      batchTitle: '批量删除 {count} 个服务',
      subtitle: '请确认将停止的入口以及会保留的共享资源。',
      stoppedTitle: '将停止的入口',
      retainedTitle: '会保留的共享资源',
      cleanedTitle: '将自动清理的专用资源',
      cleanedDedicatedListener: '由该服务自动创建且不再被其他服务引用，将随服务清理',
      retainedSharedListener: '仍被其他服务引用或非本服务专用，将保留',
      retainedSharedCertificate: '共享或独立管理的证书会保留，不影响其他服务',
      retainedNodes: '入口与服务侧节点本身会保留',
      retainedGeneric: '共享资源将保留',
      offlineWarning: '如果相关节点当前离线或尚未应用，服务会保持“删除中”状态而不会直接消失，这不代表入口已经关闭。',
      confirm: '确认删除',
      submitting: '删除中…',
      startedToast: '已开始删除服务'
    },
    resourceKinds: {
      certificate: '证书',
      relay_listener: 'Relay 监听器',
      agent: '节点',
      resource: '资源'
    },
    nodeRoles: {
      entry: '入口',
      previous_entry: '旧入口',
      service: '服务侧',
      relay: 'Relay 中继',
      retiring: '待退役',
      deleting: '删除中'
    },
    nodeState: {
      applied: '已生效',
      pending: '待生效',
      blocked: '需升级',
      needsUpgrade: '需升级',
      offline: '离线',
      failed: '应用失败',
      missing: '节点不存在',
      unknown: '未知'
    },
    lb: {
      adaptive: '自适应',
      round_robin: '轮询',
      random: '随机'
    },
    topology: {
      title: '连通链路图',
      aria: '服务流量转发路径',
      client: '访问端',
      browser: '浏览器 / 客户端',
      tcpUdpClient: 'TCP / UDP 客户端',
      entryNode: '入口节点',
      retiringEntry: '旧入口（并行保留）',
      serviceNode: '服务侧节点（Relay）',
      customRelay: 'Relay 链路',
      relayHop: 'Relay 监听器',
      multiHopRelay: '{count} 跳 Relay 链路',
      managedListener: '自动管理监听器 #{id}',
      listenerIds: '监听器 {ids}',
      backend: '后端目标',
      moreBackends: '以及另外 {count} 个后端'
    },
    overview: {
      accessTitle: '访问地址与验证',
      verifyCommandLabel: '客户端连通性验证命令',
      externalVerifyHint: '节点侧探测成功不代表公网防火墙和 DNS 已放行，建议在真实客户端执行以上命令验证。',
      nodesTitle: '节点生效进度',
      revisionLabel: '配置版本 r{rev}',
      noNodes: '暂无关联节点状态。',
      summaryTitle: '基础信息',
      failedTitle: '服务配置应用失败',
      degradedTitle: '服务部分生效或依赖异常'
    },
    clientCheck: {
      title: '客户端访问确认',
      description: '用于记录你从外部真实客户端验证可访问的结果，与节点侧系统探测分开保存。',
      confirmed: '已确认可访问',
      unconfirmed: '未确认',
      stale: '配置已变更（需复核）',
      checkedAt: '确认时间',
      markConfirmed: '我已从客户端确认可访问',
      markUnconfirmed: '取消确认'
    },
    checks: {
      title: '系统检查项',
      location: '检查位置',
      stale: '已过期',
      empty: '暂无检查记录。',
      kinds: {
        apply: '节点配置下发',
        certificate: 'HTTPS 证书',
        probe: '后端可达性探测',
        path: '路径判定',
        cutover: '入口切换',
        client_check: '客户端访问确认'
      },
      states: {
        ok: '正常',
        connected: '已连通',
        ready: '就绪',
        pending: '进行中',
        failed: '失败',
        error: '错误',
        blocked: '已门控',
        untested: '未检测'
      }
    },
    links: {
      viewAccessLogs: '在日志中心查看访问日志',
      viewAlerts: '在通知中心查看关联告警'
    },
    detail: {
      loadErrorTitle: '加载服务详情失败',
      notFoundTitle: '服务不存在',
      notFoundDesc: '该服务可能已被删除，或你没有权限访问。',
      metaSaved: '服务基础信息已更新（未触发节点重新下发）',
      settingsSaved: '服务配置已保存，正在等待节点生效',
      clientCheckUpdated: '客户端访问确认已更新',
      logsOpenFull: '打开完整日志中心'
    },
    traffic: {
      title: '服务流量趋势',
      scopeNote: '口径：服务级统计 · 入口节点 {node} · 计费方向：{direction}（不含其他服务流量）',
      granularityAria: '流量统计粒度',
      granularity: {
        hour: '按小时',
        day: '按天',
        month: '按月'
      },
      directions: {
        both: '双向合计',
        rx: '仅入站',
        tx: '仅出站',
        max: '取收发较大值'
      },
      accounted: '当前周期计费流量',
      rx: '入站流量 (RX)',
      tx: '出站流量 (TX)',
      periodTotal: '趋势区间合计',
      ofNodeShare: '占入口节点总流量 {pct}%',
      noData: '无数据',
      disabledTitle: '流量统计未启用',
      disabledDesc: '当前面板未开启流量采集，因此不展示服务级流量用量。',
      emptyTitle: '暂无服务流量数据',
      emptyDesc: '该服务在选定时间粒度内尚无流量记录。'
    },
    diagnostics: {
      httpKind: '网站服务链路诊断',
      tcpKind: '端口服务 TCP 诊断',
      entryNode: '探测节点：{node}',
      run: '开始诊断',
      rerun: '重新诊断',
      copySummary: '复制摘要',
      copiedSummary: '已复制摘要',
      idleTitle: '按需执行链路实探',
      idleDesc: '点击“开始诊断”从入口节点实时探测 Relay 路径与后端连通性及延迟。',
      runningTitle: '正在从节点执行实探…',
      runningDesc: '会直接测试实际转发链路延迟和连通情况，通常需要几秒钟。',
      udpUnsupportedTitle: 'UDP 端口服务暂不支持主动连接探测',
      udpUnsupportedDesc: 'UDP 为无连接协议，控制面无法通过握手判定可达性；建议通过客户端工具直接验证连通性。',
      startFailed: '启动诊断任务失败',
      totalProbes: '总探测次数',
      succeeded: '成功',
      failed: '失败',
      avgLatency: '平均延迟',
      totalPaths: '总路径数',
      successPaths: '成功路径',
      failedPaths: '失败路径',
      relayPathsTitle: 'Relay 路径探测',
      pathIndex: '路径 {index}',
      selectedPath: '当前选中',
      ok: '正常',
      fail: '失败',
      hopEntry: '入口',
      backendsTitle: '后端延迟明细',
      preferred: '当前优选',
      latency: '延迟',
      historyLatency: '历史延迟',
      stability: '稳定性',
      recent24h: '近 24h 成/败',
      samplesTitle: '探测样本',
      quality: {
        excellent: '极佳',
        good: '良好',
        fair: '一般',
        poor: '较差',
        unavailable: '不可用',
        unknown: '未知'
      }
    },
    resources: {
      nodesTitle: '关联节点',
      openNodesPage: '管理节点',
      certificateTitle: 'HTTPS 证书',
      openCertsPage: '证书中心',
      relayTitle: 'Relay 监听器',
      openRelayPage: 'Relay 监听器（高级）',
      managedByService: '由本服务自动管理',
      sharedListener: '共享 / 自定义监听器',
      sharedWithServices: '共同引用服务',
      listenerFallback: '监听器 #{id}',
      noRelayListeners: '当前为直连路径，未使用 Relay 监听器。',
      egressTitle: '出口 Profile',
      openEgressPage: '管理出口 Profile',
      egressDirect: '默认节点直出（未绑定出口 Profile）',
      policyTitle: '插件 / WASM 策略',
      openPluginsPage: '管理插件',
      policyBound: '已绑定',
      noPolicy: '未绑定插件策略。',
      observabilityTitle: '关联观测入口'
    }
  }
}
