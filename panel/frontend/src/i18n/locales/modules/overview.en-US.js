// Overview dashboard, onboarding checklist, global search, help drawer,
// troubleshooting guidance, and service-centric traffic modules.
export default {
  overview: {
    title: 'Overview',
    subtitle: 'Track service health, online nodes, and items needing attention.',
    publishService: 'Publish Service',
    updated: 'Updated {time}',
    refresh: 'Refresh overview',
    agentsErrorTitle: 'Failed to load nodes',
    agentsErrorFallback: 'Check your control-plane connection and retry',
    emptyNodesTitle: 'No nodes yet',
    emptyNodesDesc: 'Add a node to start publishing and managing services.',
    emptyNodesAction: 'Add Node',
    emptyServicesTitle: 'No services yet',
    emptyServicesDesc: 'Nodes are ready. Pick a scenario to publish in one click.',
    emptyServicesMedia: 'Publish Emby / Jellyfin',
    emptyServicesWeb: 'Publish Website',
    emptyServicesPort: 'Forward Port',
    quickLaunch: {
      ariaLabel: 'Quick-launch scenarios',
      mediaTitle: 'Emby / Jellyfin',
      mediaHint: 'HTTPS + Streaming accel',
      webTitle: 'Web App',
      webHint: 'Domain + Auto HTTPS',
      portTitle: 'TCP / UDP Port',
      portHint: 'SSH / DB / Direct IP',
      gameTitle: 'Game Server',
      gameHint: 'Low-latency port preset'
    },
    health: {
      statsAria: 'Key numbers',
      services: 'Services',
      servicesHealthy: 'All running normally',
      servicesSummary: '{healthy} healthy · {issues} issue | {healthy} healthy · {issues} issues',
      servicesSplit: '{web} web · {port} port',
      servicesEmpty: 'No services yet',
      nodes: 'Nodes online',
      nodesAllOnline: 'All nodes online',
      nodesOffline: '{count} offline',
      nodesFailed: '{count} sync failed',
      nodesUpgrade: '{count} upgrade',
      nodesEmpty: 'No nodes yet',
      syncing: 'Syncing on {count} node | Syncing on {count} nodes',
      certs: 'Certificates',
      certsAllValid: 'All valid',
      certsExpiring: '{count} expiring soon',
      certsEmpty: 'No certificates yet',
      traffic: 'Traffic this cycle',
      trafficHint: 'View top traffic',
      trafficQuota: '{pct} of {quota} quota',
      trafficUnlimited: 'View top traffic ranking',
      trafficOver: '{count} over quota',
      unknown: '—'
    },
    attentionList: {
      title: 'Needs attention',
      clear: 'All healthy',
      clearDesc: 'All nodes online; services and certificates look good.',
      alertsLink: 'Alert Center',
      summary: '{count} to review',
      summaryDanger: '{count} to review, {danger} critical',
      moreNodes: '{count} more',
      loading: 'Checking what needs attention',
      error: 'Failed to load cluster status',
      errorHint: 'Service, node and certificate problems cannot be summarized right now.',
      retry: 'Retry',
      severity: {
        danger: 'Critical',
        warning: 'Warning',
        info: 'Info'
      },
      severityPrefix: '{label}: ',
      affects: 'Affects {count} service | Affects {count} services',
      items: {
        offline: {
          title: '{count} node offline | {count} nodes offline',
          action: 'View nodes'
        },
        blocked: {
          title: 'Traffic blocked on {count} node | Traffic blocked on {count} nodes',
          action: 'View nodes'
        },
        sync: {
          title: '{count} node failed to sync | {count} nodes failed to sync',
          action: 'View nodes'
        },
        services: {
          title: '{count} service needs attention | {count} services need attention',
          action: 'View services'
        },
        upgrade: {
          title: '{count} node needs an upgrade | {count} nodes need an upgrade',
          action: 'Upgrade guide'
        },
        certs: {
          title: '{count} certificate expiring soon | {count} certificates expiring soon',
          action: 'View certificates'
        }
      }
    },
    onboarding: {
      checkAction: 'Check node status',
      recheck: 'Check again',
      checkHint: 'No ready node confirmed yet. Check sync status on the Nodes page.',
      checkTitle: 'Check node status',
      upgradeAction: 'View upgrade guide',
      upgradeHint: 'Online nodes run an older version that cannot accept new service configs. Upgrade at least one node first.',
      upgradeTitle: 'Upgrade a node before publishing',
      offlineAction: 'View offline nodes',
      offlineHint: 'All enrolled nodes are offline. Restore connectivity on the Nodes page, then return to publish.',
      offlineTitle: 'Restore an online node',
      joinAction: 'Add node',
      joinHint: 'Nodes accept and forward traffic. Enroll a node on the Nodes page, then return once it is online.',
      joinTitle: 'Enroll a node first',
      notices: '{count} alert | {count} alerts',
      details: 'System status',
      resume: 'Resume guide',
      ariaLabel: 'Getting started checklist',
      title: 'Publish your first service in 3 steps',
      desc: 'Progress updates automatically from live status. Reopen anytime from Help.',
      skip: 'Skip guide',
      close: 'Dismiss',
      completedBanner: 'Reopen this guide at any time from Help.',
      done: 'Done',
      stepNodeTitle: 'Confirm an online node',
      stepNodeHint: 'At least one online node is required to sync service configurations',
      stepNodeReady: '{count} node online | {count} nodes online',
      stepNodeAction: 'Manage Nodes',
      stepServiceTitle: 'Publish your first service',
      stepServiceHint: 'Choose the app type, then enter its address and test the connection.',
      stepServiceReady: '{count} service published | {count} services published',
      stepVerifyTitle: 'Verify external access',
      stepVerifyHint: 'Open the address over a mobile network, then record the result in service details.',
      selectService: 'Choose a service',
      stepVerifyOpen: 'Open access URL',
      stepVerifyInspect: 'View Service Details',
      stepVerifyConfirm: 'Finish guide',
      stepVerifyConfirmed: 'Guide completed',
      stepLabels: {
        node: 'Node ready',
        service: 'Publish service',
        verify: 'Verify access'
      },
      webTitle: 'Web application',
      webDesc: 'Publish a blog, gallery or web app. Have its URL and your domain ready.',
      webAction: 'Publish a website',
      mediaTitle: 'Emby / Jellyfin',
      mediaDesc: 'Stream your home media remotely. Have the server URL and a domain ready.',
      mediaAction: 'Use media preset',
      portTitle: 'Game server or SSH',
      portDesc: 'Connect over TCP or UDP without a domain. Have the target address and port ready.',
      portAction: 'Forward a port',
      remoteHint: 'App out of reach? Add a node on its network.',
      verifyPort: 'Use a game or SSH client on another network to test the public address and port.',
      alertAction: 'Configure alerts'
    },
    nodeHealth: {
      title: 'Node Health',
      viewAll: 'All nodes',
      onlineRatio: '{online}/{total} online',
      allOnlineTitle: 'All {count} nodes online',
      allOnlineDesc: 'No offline, blocked, or sync-failed nodes.',
      emptyTitle: 'No nodes yet',
      emptyDesc: 'Enroll a node to inspect health and traffic here.',
      status: {
        online: 'Online',
        offline: 'Offline',
        blocked: 'Blocked',
        failed: 'Sync failed',
        upgrade: 'Needs upgrade'
      },
      quotaOf: '{used} / {quota}',
      noQuota: 'Uncapped'
    },
    hotServices: {
      title: 'Active & Hot Services',
      viewAll: 'All services',
      diagnose: 'Diagnose',
      statusAttention: 'Needs attention',
      loading: 'Loading service overview',
      errorTitle: 'Failed to load services',
      errorFallback: 'Please try again later',
      emptyTitle: 'No services yet',
      emptyDesc: 'Published services appear here by health and traffic.',
      publishAction: 'Publish Service',
      kindWeb: 'Web',
      kindPort: 'Port',
      noTraffic: 'No traffic'
    },
    traffic: {
      loading: 'Loading traffic statistics',
      errorTitle: 'Failed to load traffic data',
      errorFallback: 'Unable to fetch traffic statistics. Please try again later.',
      trendTitle: 'Traffic Trend',
      table: 'View traffic data',
      chart: 'View trend chart',
      period: 'Time',
      quotaDetails: '{count} capped node · {used} / {quota} | {count} capped nodes · {used} / {quota}',
      total: 'Total usage',
      pickNode: 'Choose a node',
      rxTx: 'Received and sent',
      dataTable: 'Data table',
      nodeUsed: '{used} this cycle',
      quotaLeft: '{remaining} of {quota} quota left',
      over: '{count} node over quota | {count} nodes over quota',
      viewAria: 'Trend view',
      granularityAria: 'Trend granularity',
      byService: 'By Service',
      granularityHour: 'Hour',
      granularityDay: 'Day',
      granularityMonth: 'Month',
      allNodes: 'All Nodes',
      emptyTrendTitle: 'No traffic data yet',
      emptyTrendDesc: 'Trends appear here once nodes report traffic',
      topTitle: 'Top Traffic',
      modeNode: 'Nodes',
      modeService: 'Services',
      categoryService: 'Services',
      categoryRelay: 'Relay',
      categoryFallback: 'Series',
      emptyServicesTitle: 'No service traffic yet',
      emptyServicesDesc: 'Top services appear here once services generate traffic',
      emptyNodesTitle: 'No node data yet',
      emptyNodesDesc: 'Top nodes appear here once nodes report traffic',
      breakdown: {
        all: 'All',
        name: 'Name',
        usage: 'Usage',
        share: 'Share',
        io: 'RX / TX',
        empty: 'No traffic breakdown yet',
        perPageAria: 'Rows per page',
        perPage: '{count} / page',
        serviceLabel: 'Service #{id}',
        httpRuleLabel: 'Web Service #{id}',
        l4RuleLabel: 'Port Service #{id}',
        relayLabel: 'Relay Listener #{id}',
        hostTotal: 'Host Total',
        hostInterface: 'Interface {id}'
      },
      modal: {
        title: 'Traffic Trend — {label}',
        comparePrev: 'Compare previous',
        empty: 'No trend data yet',
        currentTotal: 'Current Total',
        previousTotal: 'Previous Total',
        change: 'Change',
        average: 'Average'
      },
      summary: {
        loading: 'Loading…',
        totalTraffic: 'Total Traffic',
        remaining: 'Remaining',
        currentRate: 'Current Rate',
        unlimited: 'Unlimited',
        noMonthlyQuota: 'No monthly quota set',
        quotaSub: '{pct} of quota · Quota {quota}'
      },
      bar: {
        usage: 'Usage {value}',
        rx: 'RX {value}',
        tx: 'TX {value}',
        ofNode: '{pct}% of node'
      }
    }
  },
  globalSearch: {
    dialogAria: 'Global Search',
    placeholder: 'Search services, domains, ports, node names, #id=…',
    placeholderShort: 'Search resources…',
    matchCount: 'Results found: {count}',
    clearAria: 'Clear search',
    partialWarning: 'Some resources failed to load; results may be incomplete',
    retry: 'Retry',
    searching: 'Searching…',
    quickNavAria: 'Quick Navigation',
    quickNavTitle: 'Quick Navigation',
    commandsOnly: 'Actions only',
    commandEmpty: 'Try “publish” or “logs”. Remove > to search all resources.',
    nextGroup: 'Next group',
    navBadge: 'Nav',
    quickActionsAria: 'Quick Actions',
    quickActionsTitle: 'Quick Actions',
    quickActions: {
      media: 'Publish Emby / Jellyfin',
      mediaDesc: 'HTTPS streaming preset',
      web: 'Publish Web App',
      webDesc: 'Domain proxy & auto TLS',
      port: 'Forward Port',
      portDesc: 'TCP / UDP for games or SSH',
      node: 'Add Remote Node',
      nodeDesc: 'Enroll a VPS or LAN server',
      cert: 'Issue SSL Cert',
      certDesc: 'Auto HTTPS / DNS-01',
      guide: 'Open Beginner Guide',
      guideDesc: 'Glossary & troubleshooting'
    },
    empty: 'No matching results',
    emptyHint: 'Try a domain, port, node name, #id=number, or space-separated keywords',
    resultsAria: 'Search Results',
    countSuffix: '{count}',
    filterInServices: 'Filter in Services',
    recentTitle: 'Recent',
    recentClear: 'Clear',
    scopesAria: 'Filter results by type',
    scopes: {
      all: 'All',
      service: 'Services',
      agent: 'Nodes',
      cert: 'Certificates',
      alertRule: 'Alert Rules',
      plugin: 'Plugins',
      relay: 'Relay',
      command: 'Actions'
    },
    actions: {
      copyAddress: 'Copy access address',
      copied: 'Copied',
      openUrl: 'Open in new tab'
    },
    serviceStatus: {
      active: 'Active',
      pending: 'Pending',
      degraded: 'Degraded',
      failed: 'Failed',
      disabled: 'Disabled',
      blocked: 'Blocked',
      deleting: 'Deleting'
    },
    agentStatus: {
      online: 'Online',
      offline: 'Offline'
    },
    alertRuleStatus: {
      active: 'Enabled',
      firing: 'Firing',
      disabled: 'Disabled'
    },
    hintSelect: 'Select',
    hintOpen: 'Open',
    hintClose: 'Close',
    groups: {
      services: 'Services',
      agents: 'Nodes',
      alertRules: 'Alert Rules',
      plugins: 'Installed Plugins',
      certs: 'Certificates',
      relays: 'Relay Listeners'
    },
    types: {
      webService: 'Web',
      portService: 'Port',
      service: 'Service',
      agent: 'Node',
      alertRule: 'Alert Rule',
      cert: 'Cert',
      relay: 'Relay',
      plugin: 'Plugin'
    },
    certStatus: {
      active: 'Active',
      pending: 'Pending',
      inactive: 'Inactive'
    },
    quickNav: {
      web: 'Publish Web Service',
      webDesc: 'Reverse-proxy a web app via a domain',
      media: 'Publish Emby / Jellyfin',
      mediaDesc: 'Expose your media server with streaming acceleration',
      port: 'Forward a Port',
      portDesc: 'Expose TCP / UDP ports publicly',
      game: 'Forward Game Server Port',
      gameDesc: 'Quick preset for game server ports',
      proxy: 'Create Proxy Entry',
      proxyDesc: 'Provide an authenticated SOCKS / HTTP proxy',
      attention: 'Review Unhealthy Services',
      attentionDesc: 'Inspect services needing attention',
      guide: 'Open Beginner Guide & Glossary',
      guideDesc: 'Current-page tips, glossary cards, and troubleshooting',
      overview: 'Overview',
      overviewDesc: 'Service stats, node health, and traffic trends',
      services: 'Services',
      servicesDesc: 'Manage web and port forwarding services',
      serviceCreate: 'Publish Service',
      serviceCreateDesc: 'Create a web or port forwarding service',
      agents: 'Nodes',
      agentsDesc: 'Inspect, enroll, and upgrade Agent nodes',
      certs: 'Certificates',
      certsDesc: 'Manage and auto-issue public HTTPS certificates',
      logs: 'Log Center',
      logsDesc: 'Inspect access, node runtime, and audit logs',
      notifications: 'Notifications',
      notificationsDesc: 'Configure alert channels and review delivery records',
      plugins: 'Installed Plugins',
      pluginsDesc: 'Manage installed plugins and runtime status',
      marketplace: 'Marketplace',
      marketplaceDesc: 'Browse and install extension plugins',
      pluginRepositories: 'Plugin Repositories',
      pluginRepositoriesDesc: 'Manage plugin source repositories and refresh their index',
      relayListeners: 'Relay Listeners',
      relayListenersDesc: 'Inspect managed and custom relay listeners',
      egressProfiles: 'Egress Profiles',
      egressProfilesDesc: 'Configure upstream outbound proxy profiles',
      pki: 'Internal PKI',
      pkiDesc: 'Control-plane and node identity certificates',
      settings: 'Settings',
      settingsDesc: 'Preferences, backup import/export, and about'
    }
  },
  help: {
    buttonLabel: 'Help',
    drawerTitle: 'Help & Getting Started',
    drawerSubtitle: 'Guidance for this page, even when the documentation is offline.',
    openGuide: 'Open guide',
    continueHere: 'Back to this page',
    topics: {
      'dashboard': { title: 'Publish your first service', hint: 'Pick a website or a port. Check that a node can reach your app before publishing its public address.' },
      'services': { title: 'Check a published service', hint: 'Open the service details and check that the entry node applied the changes. Try connecting from another network. Run diagnostics if it fails.' },
      'web': { title: 'Which address goes where?', hint: 'Use the existing app URL as the backend. Point the visitor domain at the entry node and check DNS.' },
      'media': { title: 'Stream from your media library', hint: 'Check the original library URL from the service node. Once published, sign in, play and seek using a mobile network.' },
      'port': { title: 'Game client cannot connect?', hint: 'Check whether the game uses TCP, UDP or both. Allow the public port at the entry server and match the target port to the game listener.' },
      'agents': { title: 'Connect a node', hint: 'Run the join command on a machine that can reach the app. If it goes offline, check the node process and its connection to the console.' },
      'certs': { title: 'Waiting for a certificate?', hint: 'Check DNS first. HTTP validation needs public access to port 80. DNS validation needs credentials that can edit records in this zone.' },
      'logs': { title: 'Trace a failed request', hint: 'Select the entry node and service, then narrow the time range around the failure. If the access log is empty, check DNS and the public port.' },
      'notifications': { title: 'Missing an alert?', hint: 'Send a test notification and check the delivery history. If it works, review trigger conditions and selected channels.' },
      'plugins': { title: 'Use a plugin', hint: 'Check the source and permissions before installing. Check that the plugin is running and assign policy plugins to the services they protect.' },
      'relay-listeners': { title: 'Check the relay path', hint: 'Check that both nodes are online. From the upstream node, test the address and port of the next relay listener.' },
      'egress-profiles': { title: 'Reach a backend via a proxy', hint: 'Check whether the service node can reach the proxy. Verify the selected egress profile and its credentials.' },
      'pki': { title: 'Check node identity', hint: 'Internal certificates authenticate nodes. Check system time and expiry if authentication fails.' },
      'settings': { title: 'Back up before making changes', hint: 'Export your configuration from data management and store it privately. Before importing, check what the preview says will be overwritten.' }
    },
    onboardingTitle: 'Getting Started Checklist',
    onboardingDesc: 'Verify an online node, publish your first service, and confirm access.',
    onboardingProgress: '{done}/{total} done',
    reopenOnboarding: 'Reopen guide',
    publishService: 'Publish Service',
    troubleshootingTitle: 'Common Troubleshooting',
    troubleshootingDesc: 'Find a symptom below or search for the error you see.',
    searchPlaceholder: 'Search symptoms or error messages',
    searchHint: 'Matched on this device. Remove passwords and tokens before pasting.',
    searchCount: '{count} matching guide | {count} matching guides',
    clearSearch: 'Clear troubleshooting search',
    noResults: 'No matching guides. Try “DNS”, “offline” or “port”.',
    quickLinksTitle: 'Quick Links',
    linkWebTitle: 'Publish a Website (HTTP/HTTPS)',
    linkWebDesc: 'Expose an internal web app safely over a public domain',
    linkPortTitle: 'Forward a Port (TCP/UDP)',
    linkPortDesc: 'Publish SSH, game servers, databases, or TLS SNI routes',
    linkDocsTitle: 'Documentation',
    linkDocsDesc: 'Read full guides, service field references, and upgrade notes'
  },
  troubleshooting: {
    actions: {
      openNodes: 'Open Nodes',
      openCerts: 'Open Certificates',
      openServices: 'Open Services'
    },
    guides: {
      port: {
        title: 'Port blocked or connection refused',
        summary: 'Traffic cannot reach the entry port or backend port due to a firewall, port conflict, or stopped backend.',
        steps: {
          0: 'Verify that host firewalls and cloud security groups allow the entry TCP/UDP port.',
          1: 'Confirm the backend service is running and listening on the expected host and port without conflicts.',
          2: 'Run Diagnostics from the service detail page to test reachability from both entry and service nodes.'
        }
      },
      dns: {
        title: 'DNS record not resolved',
        summary: 'The domain does not point to the entry node public IP yet, or a DNS-01 validation record has not propagated.',
        steps: {
          0: 'Verify A/AAAA or CNAME records point to the entry node public address without conflicting proxies.',
          1: 'Check public DNS propagation with dig or nslookup (changes may take a few minutes).',
          2: 'If using DNS-01 automatic certificates, verify the DNS provider API token and zone permissions.'
        }
      },
      certificate: {
        title: 'HTTPS certificate issuance or renewal failed',
        summary: 'ACME validation failed or the certificate is expiring; HTTPS services never silently downgrade to HTTP.',
        steps: {
          0: 'For HTTP-01, ensure the domain resolves to the entry node and port 80 is reachable; for DNS-01, check DNS credentials.',
          1: 'Inspect the ACME error details in Certificates, fix the environment, and trigger a retry.',
          2: 'Once fixed, click Retry on the service detail page to converge the HTTPS entry.'
        }
      },
      needs_upgrade: {
        title: 'Node needs an upgrade',
        summary: 'This Agent does not support service_snapshot_v2 yet, so new configuration updates are paused for it.',
        steps: {
          0: 'The node continues serving its last applied configuration without clearing active traffic.',
          1: 'Open Nodes to follow the upgrade guide via version policy hot-upgrade or manual binary update.',
          2: 'Once the upgraded node reconnects, the gate clears automatically and pending services sync immediately.'
        }
      },
      offline: {
        title: 'Node offline or heartbeat timed out',
        summary: 'The control plane cannot reach this node; configuration changes will apply once it reconnects.',
        steps: {
          0: 'Verify that the go-agent process is running and can reach the control plane over the network.',
          1: 'Check agent runtime logs for invalid tokens, expired TLS credentials, or endpoint changes.',
          2: 'Once the node comes back online it will pull the latest revision automatically.'
        }
      },
      conflict: {
        title: 'Entry address or port conflict',
        summary: 'Another service on the same entry node already uses this domain or protocol/port range.',
        steps: {
          0: 'Filter Services by this entry node to find the existing service using the domain or port.',
          1: 'Choose another domain/port or update the existing service before retrying.'
        }
      }
    }
  }
}
