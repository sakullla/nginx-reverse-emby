// Service Center list & detail localization (en-US).
export default {
  serviceCenter: {
    common: {
      unnamed: 'Untitled Service',
      pluginBackend: 'Plugin Backend',
      proxyEntryNoBackend: 'Proxy entry (routes per client target)',
      noBackend: 'No backend configured',
      multipleBackends: '{first} (+{count} total)'
    },
    kinds: {
      all: 'All',
      web: 'Website',
      port: 'Port'
    },
    portModes: {
      tlsSni: 'TLS SNI',
      proxy: 'Proxy Entry',
      range: '{proto} Range'
    },
    status: {
      all: 'All statuses',
      active: 'Active',
      pending: 'Pending',
      degraded: 'Degraded',
      failed: 'Failed',
      disabled: 'Disabled',
      blocked: 'Upgrade needed',
      deleting: 'Deleting',
      unknown: 'Unknown',
      attentionFallback: 'This service needs attention. Open details to troubleshoot.'
    },
    path: {
      auto: 'Auto path',
      direct: 'Direct',
      relay: 'Relay',
      custom: 'Custom Relay'
    },
    certificate: {
      ready: 'Cert ready',
      expiresAt: 'Expires {date}',
      preparing: 'Preparing cert',
      failed: 'Cert failed',
      notReady: 'Cert pending'
    },
    fields: {
      id: 'Service ID',
      name: 'Service Name',
      kind: 'Type',
      entryAddress: 'Entry Address',
      entryNode: 'Entry Node',
      serviceNode: 'Service Node',
      path: 'Path',
      backends: 'Backends',
      certificate: 'Certificate',
      traffic: 'Traffic',
      status: 'Status',
      tags: 'Tags',
      updatedAt: 'Updated'
    },
    actions: {
      create: 'Publish Service',
      open: 'Open',
      openEntry: 'Open Entry URL',
      editSettings: 'Edit Settings',
      diagnose: 'Run Diagnostics',
      runDiagnostics: 'Run Diagnostics',
      retry: 'Retry',
      delete: 'Delete Service',
      more: 'More actions',
      enable: 'Enable',
      disable: 'Disable',
      bulkMode: 'Bulk Actions',
      exitBulk: 'Exit Bulk Mode',
      clearFilters: 'Clear Filters',
      toggleEnabled: 'Toggle enabled state for {name}',
      viewCards: 'Card view',
      viewTable: 'Table view',
      viewModeAria: 'Switch list layout'
    },
    filters: {
      searchPlaceholder: 'Search by name, domain, port, backend, or ID…',
      searchAria: 'Search services',
      allNodes: 'All Nodes',
      nodeAria: 'Filter by node',
      allStatuses: 'All Statuses',
      statusAria: 'Filter by status',
      allTags: 'All Tags',
      tagAria: 'Filter by tag',
      filterByTag: 'Filter by tag #{tag}',
      sortAria: 'Sort services',
      sortUpdatedDesc: 'Recently updated',
      sortIdAsc: 'ID ascending',
      sortIdDesc: 'ID descending',
      sortNameAsc: 'Name A–Z',
      sortStatusAsc: 'By status'
    },
    list: {
      tableAria: 'Services list',
      filteredEmptyTitle: 'No matching services',
      filteredEmptyDesc: 'Try adjusting your filters or search keyword, or publish a new service.',
      summaryCount: '{total} services · Page {page} of {totalPages}',
      pageSizeAria: 'Items per page',
      prevPage: 'Previous',
      nextPage: 'Next',
      upgradeBannerTitle: 'Some nodes require an upgrade',
      upgradeBannerBody: '{count} node(s) do not support the Service Center config protocol yet. Services on those nodes show as "Upgrade needed" and hold new changes.',
      loadErrorTitle: 'Failed to load services'
    },
    needsUpgrade: {
      cardNotice: 'Entry node needs upgrade; changes are held.',
      bannerTitle: 'Node needs upgrade; changes not pushed',
      bannerBody: 'Node(s) {nodes} are running an older Agent version and keep serving their last applied config. New changes will sync automatically once upgraded.',
      viewGuide: 'Upgrade Guide'
    },
    cutover: {
      badgeParallel: 'Parallel cutover',
      badgeReplacing: 'Switching entry',
      cardParallelNotice: 'Old and new entries are both serving. Complete or cancel cutover when ready.',
      cardReplaceNotice: 'The old entry will retire automatically once the new entry takes effect.',
      parallelTitle: 'Parallel cutover in progress',
      replaceTitle: 'Entry cutover in progress',
      fromNode: 'Previous entry node',
      toNode: 'New entry node',
      oldServing: 'Old entry still serving',
      oldStopping: 'Old entry retiring',
      newReady: 'New entry ready',
      newPreparing: 'New entry applying',
      parallelHelp: 'Both old and new entries are currently active. After verifying the new entry, click "Complete Cutover" to retire the old entry, or "Cancel Cutover" to roll back.',
      replaceHelp: 'Once the new entry applies on the target node, the old entry retires automatically. If the new entry fails, the old entry stays active.',
      completeBtn: 'Complete Cutover',
      cancelBtn: 'Cancel Cutover'
    },
    deleting: {
      cardNotice: 'Deletion pending until nodes apply removal.',
      bannerTitle: 'Deleting service',
      bannerBody: 'Removal has been queued for affected nodes. If a node is offline, this service remains in "Deleting" state until applied. The following shared resources are retained:'
    },
    delete: {
      title: 'Delete Service',
      batchTitle: 'Delete {count} Services',
      subtitle: 'Review the entries that will stop and the shared resources that will be kept.',
      stoppedTitle: 'Entries to stop',
      retainedTitle: 'Shared resources kept',
      cleanedTitle: 'Dedicated resources to clean up',
      cleanedDedicatedListener: 'Created automatically for this service and unused elsewhere; will be removed',
      retainedSharedListener: 'Referenced by other services or not exclusively owned; kept intact',
      retainedSharedCertificate: 'Shared or independently managed certificates are kept without affecting other services',
      retainedNodes: 'Entry and service nodes remain intact',
      retainedGeneric: 'Shared resource will be kept',
      offlineWarning: 'If any affected node is offline or has not applied yet, the service stays in "Deleting" state instead of disappearing immediately.',
      confirm: 'Confirm Delete',
      submitting: 'Deleting…',
      startedToast: 'Service deletion started'
    },
    resourceKinds: {
      certificate: 'Certificate',
      relay_listener: 'Relay Listener',
      agent: 'Node',
      resource: 'Resource'
    },
    nodeRoles: {
      entry: 'Entry',
      previous_entry: 'Previous Entry',
      service: 'Service',
      relay: 'Relay',
      retiring: 'Retiring',
      deleting: 'Deleting'
    },
    nodeState: {
      applied: 'Applied',
      pending: 'Pending',
      blocked: 'Upgrade needed',
      needsUpgrade: 'Upgrade needed',
      offline: 'Offline',
      failed: 'Apply failed',
      missing: 'Missing node',
      unknown: 'Unknown'
    },
    lb: {
      adaptive: 'Adaptive',
      round_robin: 'Round Robin',
      random: 'Random'
    },
    topology: {
      title: 'Traffic Path',
      aria: 'Service traffic forwarding path',
      client: 'Client',
      browser: 'Browser / Client',
      tcpUdpClient: 'TCP / UDP Client',
      entryNode: 'Entry Node',
      retiringEntry: 'Previous Entry (Parallel)',
      serviceNode: 'Service Node (Relay)',
      customRelay: 'Relay Chain',
      relayHop: 'Relay Listener',
      multiHopRelay: '{count}-hop Relay Chain',
      managedListener: 'Managed listener #{id}',
      listenerIds: 'Listeners {ids}',
      backend: 'Backends',
      moreBackends: 'and {count} more'
    },
    overview: {
      accessTitle: 'Access Address & Verification',
      verifyCommandLabel: 'Client connectivity check command',
      externalVerifyHint: 'A passing node-side probe does not prove public firewall or DNS reachability. Run the command above from an external client to verify.',
      nodesTitle: 'Node Apply Progress',
      revisionLabel: 'Config rev r{rev}',
      noNodes: 'No node status reported yet.',
      summaryTitle: 'Service Summary',
      failedTitle: 'Service apply failed',
      degradedTitle: 'Service partially active or dependency degraded'
    },
    clientCheck: {
      title: 'Client Access Confirmation',
      description: 'Tracks your manual verification from an external client, kept separate from node-side system probes.',
      confirmed: 'Confirmed reachable',
      unconfirmed: 'Not confirmed',
      stale: 'Config changed (re-verify)',
      checkedAt: 'Confirmed at',
      markConfirmed: 'Mark confirmed reachable',
      markUnconfirmed: 'Clear confirmation'
    },
    checks: {
      title: 'System Checks',
      location: 'Checked from',
      stale: 'Stale',
      empty: 'No checks recorded yet.',
      kinds: {
        apply: 'Node Config Apply',
        certificate: 'HTTPS Certificate',
        probe: 'Backend Reachability Probe',
        path: 'Path Selection',
        cutover: 'Entry Cutover',
        client_check: 'Client Verification'
      },
      states: {
        ok: 'OK',
        connected: 'Connected',
        ready: 'Ready',
        pending: 'Pending',
        failed: 'Failed',
        error: 'Error',
        blocked: 'Blocked',
        untested: 'Untested'
      }
    },
    links: {
      viewAccessLogs: 'Open Access Logs',
      viewAlerts: 'Open Related Alerts'
    },
    detail: {
      loadErrorTitle: 'Failed to load service details',
      notFoundTitle: 'Service not found',
      notFoundDesc: 'This service may have been deleted or you do not have access to it.',
      metaSaved: 'Service metadata updated (no node reload triggered)',
      settingsSaved: 'Service settings saved; waiting for nodes to apply',
      clientCheckUpdated: 'Client verification updated',
      logsOpenFull: 'Open Full Log Center'
    },
    traffic: {
      title: 'Service Traffic Trend',
      scopeNote: 'Scope: Service-level · Entry node {node} · Accounting: {direction} (excludes other services)',
      granularityAria: 'Traffic granularity',
      granularity: {
        hour: 'Hourly',
        day: 'Daily',
        month: 'Monthly'
      },
      directions: {
        both: 'RX + TX',
        rx: 'Inbound only',
        tx: 'Outbound only',
        max: 'Max(RX, TX)'
      },
      accounted: 'Current Cycle Accounted',
      rx: 'Inbound (RX)',
      tx: 'Outbound (TX)',
      periodTotal: 'Selected Range Total',
      ofNodeShare: '{pct}% of entry node total',
      noData: 'No data',
      disabledTitle: 'Traffic statistics disabled',
      disabledDesc: 'Traffic collection is turned off for this panel, so service usage is unavailable.',
      emptyTitle: 'No service traffic yet',
      emptyDesc: 'No traffic samples were recorded for this service in the selected range.'
    },
    diagnostics: {
      httpKind: 'Website Path Diagnostics',
      tcpKind: 'Port TCP Path Diagnostics',
      entryNode: 'Probe node: {node}',
      run: 'Run Diagnostics',
      rerun: 'Re-run Diagnostics',
      copySummary: 'Copy Summary',
      copiedSummary: 'Summary Copied',
      idleTitle: 'On-demand live path probe',
      idleDesc: 'Click "Run Diagnostics" to probe Relay hops and backend reachability directly from the entry node.',
      runningTitle: 'Probing live path from node…',
      runningDesc: 'Measuring real forwarding latency and connectivity. This usually takes a few seconds.',
      udpUnsupportedTitle: 'Active connect probes are not supported for UDP port services',
      udpUnsupportedDesc: 'UDP is connectionless and cannot be handshake-probed from the control plane. Verify connectivity directly with your client tool.',
      startFailed: 'Failed to start diagnostic task',
      totalProbes: 'Total Probes',
      succeeded: 'Succeeded',
      failed: 'Failed',
      avgLatency: 'Avg Latency',
      totalPaths: 'Total Paths',
      successPaths: 'Healthy Paths',
      failedPaths: 'Failed Paths',
      relayPathsTitle: 'Relay Path Probes',
      pathIndex: 'Path {index}',
      selectedPath: 'Selected',
      ok: 'OK',
      fail: 'Failed',
      hopEntry: 'Entry',
      backendsTitle: 'Backend Latency Details',
      preferred: 'Preferred',
      latency: 'Latency',
      historyLatency: 'History Latency',
      stability: 'Stability',
      recent24h: '24h OK / Fail',
      samplesTitle: 'Probe Samples',
      quality: {
        excellent: 'Excellent',
        good: 'Good',
        fair: 'Fair',
        poor: 'Poor',
        unavailable: 'Unavailable',
        unknown: 'Unknown'
      }
    },
    resources: {
      nodesTitle: 'Associated Nodes',
      openNodesPage: 'Manage Nodes',
      certificateTitle: 'HTTPS Certificate',
      openCertsPage: 'Certificates',
      relayTitle: 'Relay Listeners',
      openRelayPage: 'Relay Listeners (Advanced)',
      managedByService: 'Managed by this service',
      sharedListener: 'Shared / Custom Listener',
      sharedWithServices: 'Also used by',
      listenerFallback: 'Listener #{id}',
      noRelayListeners: 'Direct path — no Relay listeners used.',
      egressTitle: 'Egress Profile',
      openEgressPage: 'Manage Egress Profiles',
      egressDirect: 'Direct node egress (no profile bound)',
      policyTitle: 'Plugin / WASM Policy',
      openPluginsPage: 'Manage Plugins',
      policyBound: 'Bound',
      noPolicy: 'No plugin policy bound.',
      observabilityTitle: 'Observability Shortcuts'
    }
  }
}
