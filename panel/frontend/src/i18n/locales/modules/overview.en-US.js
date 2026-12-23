// Overview dashboard, onboarding checklist, global search, help drawer,
// troubleshooting guidance, and service-centric traffic modules.
export default {
  overview: {
    title: 'Overview',
    subtitle: 'Track service health, online nodes, and items needing attention.',
    publishService: 'Publish Service',
    loadingLabel: 'Loading overview',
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
      label: 'Quick Launch',
      more: 'All templates',
      recommended: 'Recommended',
      mediaTitle: 'Emby / Jellyfin',
      mediaHint: 'HTTPS + Streaming accel',
      webTitle: 'Web App',
      webHint: 'Domain + Auto HTTPS',
      portTitle: 'TCP / UDP Port',
      portHint: 'SSH / DB / Direct IP',
      gameTitle: 'Game Server',
      gameHint: 'Low-latency port preset'
    },
    nodesTitle: 'Nodes',
    viewAllNodes: 'View all nodes',
    health: {
      ariaLabel: 'Overall health',
      loading: 'Checking health…',
      loadingSub: 'This only takes a moment.',
      error: "Couldn't check health right now",
      errorSub: 'Everything else still works. Try again in a moment.',
      attention: '{count} item(s) need attention',
      attentionSub: 'Issues affecting service access appear first.',
      clear: 'All healthy',
      clearSub: 'All services, nodes, and certificates are healthy.',
      empty: 'No services yet',
      emptySub: 'Publish your first web or port service to monitor its status here.',
      statsAria: 'Key numbers',
      services: 'Services',
      servicesDetail: 'Web {web} · Port {port}',
      nodes: 'Nodes online',
      nodesAllOnline: 'All online',
      nodesOffline: '{count} offline',
      nodesFailed: '{count} sync failed',
      certs: 'Certificates',
      certsExpiring: '{count} expiring soon',
      certsHealthy: 'All valid',
      unknown: '—'
    },
    attentionList: {
      ariaLabel: 'Things that need attention',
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
      affects: 'affects {count} service(s)',
      items: {
        offline: {
          title: '{count} node(s) offline',
          hint: 'Services on these nodes are unreachable for now',
          action: 'View nodes'
        },
        blocked: {
          title: 'Traffic blocked on {count} node(s)',
          hint: 'A traffic quota or policy paused forwarding on these nodes',
          action: 'View nodes'
        },
        sync: {
          title: '{count} node(s) failed to sync',
          hint: 'The latest configuration is not applied on these nodes',
          action: 'View nodes'
        },
        services: {
          title: '{count} service(s) have problems',
          hint: 'Failed, partly applied or waiting for a node upgrade',
          action: 'View services'
        },
        upgrade: {
          title: '{count} node(s) need an upgrade',
          hint: 'They keep running the last applied configuration until upgraded',
          action: 'Upgrade guide'
        },
        certs: {
          title: '{count} certificate(s) expiring soon',
          hint: 'Expiring within 30 days. Check that auto-renewal works',
          action: 'View certificates'
        }
      }
    },
    nodes: {
      ariaLabel: 'Nodes that need attention',
      healthy: 'All {count} node(s) online and synced',
      moreAttention: '{count} more node(s) need attention'
    },
    tiles: {
      synced: 'Synced',
      pending: 'Pending Sync',
      failed: 'Sync Failed',
      offline: 'Offline',
      needsUpgrade: 'Needs Upgrade',
      unknown: 'Unknown',
      webCount: 'Web {count}',
      portCount: 'Port {count}'
    },
    onboarding: {
      checkAction: 'Check node status',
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
      notices: '{count} alerts',
      details: 'System status',
      resume: 'Resume guide',
      ariaLabel: 'Getting started checklist',
      title: 'Publish your first service in 3 steps',
      desc: 'Progress updates automatically from live status. Reopen anytime from Help.',
      progress: '{done} / {total}',
      skip: 'Skip guide',
      close: 'Dismiss',
      completedBanner: 'All steps complete. Reopen this checklist anytime from Help at the top right.',
      done: 'Done',
      stepNodeTitle: 'Confirm an online node',
      stepNodeHint: 'At least one online node is required to sync service configurations',
      stepNodeReady: '{count} node(s) online',
      stepNodeAction: 'Manage Nodes',
      stepServiceTitle: 'Publish your first service',
      stepServiceHint: 'Choose one goal. Have the address you use today ready. You can change the settings before publishing.',
      stepServiceReady: '{count} service(s) published',
      stepVerifyTitle: 'Verify external access',
      stepVerifyHint: 'Test the domain or port from an external network. Open Service Details to run diagnostics if needed.',
      stepVerifyWaiting: 'Publish a service in step 2 first',
      stepVerifyOpen: 'Open access URL',
      stepVerifyInspect: 'View Service Details',
      stepVerifyConfirm: 'Mark accessible',
      stepVerifyConfirmed: 'Access verified',
      stepLabels: {
        node: 'Node ready',
        service: 'Publish service',
        verify: 'Verify access'
      },
      recommendedBadge: 'Recommended',
      mediaPills: {
        https: 'Auto HTTPS',
        redirect: '301 Redirect',
        accel: 'Streaming Accel'
      },
      webPills: {
        https: 'Auto HTTPS',
        proxy: 'Domain Proxy'
      },
      portPills: {
        proto: 'TCP / UDP',
        direct: 'No Domain Needed'
      },
      webTitle: 'Open a site by domain',
      webDesc: 'Start with a working web app or blog address and a domain such as app.example.com.',
      webAction: 'Publish a website',
      mediaTitle: 'Emby / Jellyfin HTTPS Streaming',
      mediaDesc: 'One-click media preset with streaming acceleration, automatic TLS, and HTTPS redirect.',
      mediaAction: 'Use media preset',
      portTitle: 'Connect a game or SSH client',
      portDesc: 'Start with the server address, port and protocol. Clients can connect by IP without a domain.',
      portAction: 'Forward a port',
      remoteHint: 'If this server cannot reach your app at home, connect a node on your home network first.',
      verifyPort: 'From another network, use the game or SSH client to connect to the public address and port. Check diagnostics if it fails.'
    },
    traffic: {
      loading: 'Loading traffic statistics',
      errorTitle: 'Failed to load traffic data',
      errorFallback: 'Unable to fetch traffic statistics. Please try again later.',
      trendTitle: 'Traffic Trend',
      viewAria: 'Trend view',
      granularityAria: 'Trend granularity',
      byNode: 'By Node',
      byService: 'By Service',
      granularityHour: 'Hour',
      granularityDay: 'Day',
      granularityMonth: 'Month',
      allNodes: 'All Nodes',
      healthBadge: 'Overview',
      nodesCount: '{count} nodes',
      used: 'Used',
      remaining: 'Remaining',
      usage: 'Usage',
      unlimited: 'Unlimited',
      noQuota: 'No quota set',
      availableQuota: 'Available quota',
      ofQuota: '{pct}% of quota',
      usedOverQuota: 'Used / Quota',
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
        analyze: 'Analyze',
        remaining: 'Remaining',
        manage: 'Manage',
        upDown: 'Up / Down',
        currentRate: 'Current Rate',
        unlimited: 'Unlimited',
        noMonthlyQuota: 'No monthly quota set',
        quotaSub: '{pct}% of quota · Quota {quota}'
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
    clearAria: 'Clear search',
    partialWarning: 'Some resources failed to load; results may be incomplete',
    retry: 'Retry',
    searching: 'Searching…',
    quickNavAria: 'Quick Navigation',
    quickNavTitle: 'Quick Navigation',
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
      plugin: 'Plugins',
      relay: 'Relay'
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
    hintSelect: 'Select',
    hintOpen: 'Open',
    hintClose: 'Close',
    groups: {
      services: 'Services',
      agents: 'Nodes',
      plugins: 'Installed Plugins',
      certs: 'Certificates',
      relays: 'Relay Listeners'
    },
    types: {
      webService: 'Web',
      portService: 'Port',
      service: 'Service',
      agent: 'Node',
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
    reopenOnboarding: 'Reopen Onboarding Guide',
    publishService: 'Publish Service',
    troubleshootingTitle: 'Common Troubleshooting',
    troubleshootingDesc: 'Step-by-step checks for blocked ports, DNS, certificates, and node upgrades.',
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
