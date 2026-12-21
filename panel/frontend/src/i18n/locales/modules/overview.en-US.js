// Overview dashboard, onboarding checklist, global search, help drawer,
// troubleshooting guidance, and service-centric traffic modules.
export default {
  overview: {
    title: 'Overview',
    subtitle: 'Whether services, nodes and certificates are healthy, and what needs you.',
    publishService: 'Publish Service',
    loadingLabel: 'Loading overview',
    agentsErrorTitle: 'Failed to load nodes',
    agentsErrorFallback: 'Check your control-plane connection and retry',
    emptyNodesTitle: 'No nodes yet',
    emptyNodesDesc: 'Add a node, then publish services on it.',
    emptyNodesAction: 'Add Node',
    emptyServicesTitle: 'No services yet',
    emptyServicesDesc: 'A node is ready. Choose how to connect.',
    emptyServicesWeb: 'Publish Website',
    emptyServicesPort: 'Forward Port',
    nodesTitle: 'Nodes',
    viewAllNodes: 'View all nodes',
    health: {
      ariaLabel: 'Overall health',
      loading: 'Checking health…',
      loadingSub: 'This only takes a moment.',
      error: "Couldn't check health right now",
      errorSub: 'Everything else still works. Try again in a moment.',
      attention: '{count} thing(s) need attention',
      attentionSub: 'Issues affecting service access appear first.',
      clear: 'All clear',
      clearSub: 'Services, nodes and certificates are all healthy.',
      empty: 'No services yet',
      emptySub: 'Publish your first website or port and its health shows up here.',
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
      checkHint: 'No node is confirmed ready yet. Review the sync progress and any issues on the Nodes page.',
      checkTitle: 'Check your nodes',
      upgradeAction: 'View node upgrades',
      upgradeHint: 'The online machines need an update to accept service settings. Follow the upgrade guide for one of them.',
      upgradeTitle: 'Update a node before publishing',
      offlineAction: 'View offline nodes',
      offlineHint: 'Your machines are offline. Check their connection on the Nodes page, then return here to publish.',
      offlineTitle: 'Bring a node back online',
      joinAction: 'Add a node',
      joinHint: 'A node is a machine that forwards requests. Add one on the Nodes page, then return here once it is online.',
      joinTitle: 'Connect a machine first',
      notices: '{count} alerts',
      details: 'System status',
      resume: 'Resume guide',
      ariaLabel: 'Getting started checklist',
      title: 'Publish your first service in 3 steps',
      desc: 'Progress updates automatically from live data. Reopen it anytime from Help.',
      progress: '{done} / {total}',
      skip: 'Skip guide',
      close: 'Dismiss',
      completedBanner: 'All done! You can reopen this checklist anytime from Help at the top right.',
      done: 'Done',
      stepNodeTitle: 'Check an online node',
      stepNodeHint: 'At least one online node is required to receive service configuration',
      stepNodeReady: '{count} node(s) online',
      stepNodeAction: 'Manage Nodes',
      stepServiceTitle: 'Publish your first service',
      stepServiceHint: 'To access Emby, a NAS or a website, have the app address and your domain ready. For a game or SSH, forward a port.',
      stepServiceWeb: 'Publish Website',
      stepServicePort: 'Forward Port',
      stepServiceReady: '{count} service(s) published',
      stepVerifyTitle: 'Try connecting from outside',
      stepVerifyHint: 'Open the website or connect to the port from another network. If it does not work, check the service details.',
      stepVerifyWaiting: 'Publish a service in step 2 first',
      stepVerifyOpen: 'Open entry URL',
      stepVerifyInspect: 'View Service Details',
      stepVerifyConfirm: 'Confirm reachable',
      stepVerifyConfirmed: 'Client access confirmed',
      stepLabels: {
        node: 'Node ready',
        service: 'Publish service',
        verify: 'Verify access'
      },
      quickStartTitle: 'Common ways to start',
      quickStartDesc: 'Jump straight into a common setup or enroll another machine.',
      quickWebTitle: 'Publish Emby, NAS, or a website',
      quickWebDesc: 'Automatic HTTPS certificates, streaming presets, and cross-node relay.',
      quickPortTitle: 'Forward game, SSH, or database ports',
      quickPortDesc: 'Supports single ports, port ranges, and simultaneous TCP+UDP forwarding.',
      quickNodeTitle: 'Connect a server or Windows PC',
      quickNodeDesc: 'One-command enrollment for Linux, macOS, and Windows nodes.',
      quickNodeAction: 'Manage or Add Nodes'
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
      web: 'Publish a website',
      webDesc: 'Enter the domain, then the app address',
      media: 'Publish Emby or Jellyfin',
      mediaDesc: 'Access your media library with a domain',
      port: 'Forward a port',
      portDesc: 'Connect a client to another machine',
      game: 'Connect to a game server',
      gameDesc: 'Forward a game port',
      proxy: 'Create a proxy endpoint',
      proxyDesc: 'Set credentials for SOCKS or HTTP',
      attention: 'Troubleshoot unavailable services',
      attentionDesc: 'Review services that need attention',
      overview: 'Overview',
      overviewDesc: 'Service stats, node health, and traffic trends',
      services: 'Services',
      servicesDesc: 'Manage web and port forwarding services',
      serviceCreate: 'Publish Service',
      serviceCreateDesc: 'Create a web or port service with the wizard',
      agents: 'Nodes',
      agentsDesc: 'Inspect, enroll, and upgrade Agent nodes',
      certs: 'Certificates',
      certsDesc: 'Manage and auto-issue public HTTPS certificates',
      logs: 'Log Center',
      logsDesc: 'Inspect proxy access, node runtime, and audit logs',
      notifications: 'Notifications',
      notificationsDesc: 'Manage proactive alert channels and delivery history',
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
    drawerSubtitle: 'Onboarding checklist, troubleshooting guides, and docs',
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
