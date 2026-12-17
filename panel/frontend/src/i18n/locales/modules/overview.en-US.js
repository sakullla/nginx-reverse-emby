// Overview dashboard, onboarding checklist, global search, help drawer,
// troubleshooting guidance, and service-centric traffic modules.
export default {
  overview: {
    title: 'Cluster Overview',
    subtitle: 'Monitor services, node health, and traffic trends',
    publishService: 'Publish Service',
    loadingLabel: 'Loading overview',
    agentsErrorTitle: 'Failed to load nodes',
    agentsErrorFallback: 'Check your control-plane connection and retry',
    emptyNodesTitle: 'No nodes yet',
    emptyNodesDesc: 'Add your first Agent node to see service status, node health, and traffic trends here.',
    emptyNodesAction: 'Add Node',
    emptyServicesTitle: 'No services published yet',
    emptyServicesDesc: 'Choose a service type to start. The wizard handles routing paths and HTTPS certificates automatically.',
    emptyServicesWeb: 'Publish Website',
    emptyServicesPort: 'Forward Port',
    nodesTitle: 'Node Status',
    viewAllNodes: 'View all',
    attention: {
      label: 'Needs Attention',
      allClear: 'All systems healthy — nothing needs attention',
      error: 'Failed to load cluster status',
      retry: 'Retry',
      loading: 'Checking cluster status…',
      servicesAttention: 'service(s) need attention',
      nodesNeedUpgrade: 'node(s) need upgrade',
      nodesOffline: 'node(s) offline',
      nodesBlocked: 'node(s) traffic blocked',
      certsExpiring: 'certificate(s) expiring soon',
      nodesSyncFailed: 'node(s) sync failed',
      affectedServicesHint: 'Affects {count} service(s)'
    },
    metrics: {
      title: 'Services & Cluster Metrics',
      nodesOnline: 'Nodes Online',
      allOnline: 'All online',
      offlineCount: '{count} offline',
      upgradeCount: '{count} need upgrade',
      webServices: 'Web Services',
      portServices: 'Port Services',
      certs: 'Certificates',
      certsExpiring: '{count} expiring soon',
      certsHealthy: 'All healthy',
      otherNodes: 'Other',
      statusActive: '{count} active',
      statusPending: '{count} pending',
      statusIssue: '{count} attention'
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
      ariaLabel: 'Getting started checklist',
      title: 'Publish your first service in 3 steps',
      desc: 'Progress updates automatically from live cluster data. You can skip this checklist or reopen it anytime from Help.',
      progress: '{done} / {total}',
      skip: 'Skip guide',
      close: 'Dismiss',
      completedBanner: 'All steps completed. You can reopen this checklist anytime from the Help button.',
      done: 'Done',
      stepNodeTitle: 'Check an online node',
      stepNodeHint: 'At least one online node is required to receive service configuration',
      stepNodeReady: '{count} node(s) online',
      stepNodeAction: 'Manage Nodes',
      stepServiceTitle: 'Publish your first service',
      stepServiceHint: 'Choose a Web service (HTTP/HTTPS) or a Port forwarding service (TCP/UDP)',
      stepServiceWeb: 'Publish Website',
      stepServicePort: 'Forward Port',
      stepServiceReady: '{count} service(s) published',
      stepVerifyTitle: 'Open or confirm access',
      stepVerifyHint: 'Verify reachability from a real client through the published entry address',
      stepVerifyWaiting: 'Publish a service in step 2 first',
      stepVerifyOpen: 'Open entry URL',
      stepVerifyInspect: 'View Service Details',
      stepVerifyConfirm: 'Confirm reachable',
      stepVerifyConfirmed: 'Client access confirmed'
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
    placeholder: 'Search services by name, domain, port, ID, or search nodes, certs, plugins…',
    clearAria: 'Clear search',
    partialWarning: 'Some resources failed to load; results may be incomplete',
    retry: 'Retry',
    searching: 'Searching…',
    quickNavAria: 'Quick Navigation',
    quickNavTitle: 'Quick Navigation',
    navBadge: 'Nav',
    empty: 'No matching results',
    resultsAria: 'Search Results',
    countSuffix: '{count}',
    hintSelect: 'Select',
    hintOpen: 'Open',
    hintClose: 'Close',
    groups: {
      services: 'Services',
      agents: 'Nodes',
      plugins: 'Installed Plugins'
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
