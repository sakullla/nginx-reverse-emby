// Application shell, navigation, theme menu and the v2 base component strings.
export default {
  routes: {
    dashboard: 'Overview',
    serviceCreate: 'Publish Service',
    serviceDetail: 'Service Details',
    egressProfiles: 'Egress Profiles',
    pki: 'Internal PKI',
    designSystem: 'Design System'
  },
  topbar: {
    searchPlaceholder: 'Quick search'
  },
  shell: {
    nav: {
      overview: 'Overview',
      services: 'Services',
      infrastructure: 'Infrastructure',
      network: 'Access',
      networkRelay: 'Network & Relay',
      nodes: 'Nodes',
      security: 'Advanced networking',
      certificates: 'Certificates',
      certCenter: 'Certificates',
      publicCertificates: 'Public Certs',
      observe: 'Observe & Alerts',
      logs: 'Logs',
      logCenter: 'Log Center',
      notifications: 'Notifications',
      alertCenter: 'Alert Center',
      extend: 'Extend',
      plugins: 'Extensions',
      pluginCenter: 'Plugin Center',
      pluginsInstalled: 'Installed',
      marketplace: 'Marketplace',
      advanced: 'Advanced',
      pluginApps: 'Plugin apps',
      showMoreApps: 'Show {count} more',
      showLessApps: 'Show fewer',
      relayListeners: 'Relay Listeners',
      egressProfiles: 'Egress Profiles',
      pki: 'Internal PKI',
      settings: 'Settings',
      withHint: '{label}, {hint}'
    },
    more: {
      title: 'All pages',
      groups: {
        primary: 'Core',
        observe: 'Observe & Alerts',
        secondary: 'Tools',
        system: 'System'
      }
    }
  },
  globalSearch: {
    quickActions: {
      publish: 'Publish Service',
      publishDesc: 'Create a web proxy or port forward',
      alertRule: 'New Alert Rule',
      alertRuleDesc: 'Configure resource or event alerts',
      enrollNode: 'Enroll Node',
      enrollNodeDesc: 'Enroll a VPS or LAN server',
      toggleTheme: 'Toggle Theme',
      toggleThemeToDark: 'Switch to dark mode',
      toggleThemeToLight: 'Switch to light mode',
      toggleLocale: 'Switch Language',
      toggleLocaleToEn: 'Switch interface to English',
      toggleLocaleToZh: 'Switch interface to Simplified Chinese',
      themePreset: 'Theme: {name}',
      themePresetDesc: 'Switch to the {name} visual theme preset'
    },
    quickNav: {
      alertRule: 'New Alert Rule',
      alertRuleDesc: 'Open Alert Center to create a resource or event alert rule',
      toggleTheme: 'Toggle Light / Dark Theme',
      toggleThemeDesc: 'Immediately switch between light and dark mode',
      toggleLocale: 'Switch Display Language',
      toggleLocaleDesc: 'Immediately switch between Simplified Chinese and English',
      certCenter: 'Certificate Center',
      certCenterDesc: 'Manage public HTTPS certificates and internal PKI',
      networkRelay: 'Network & Relay',
      networkRelayDesc: 'Manage relay listeners and egress profiles',
      alertCenter: 'Alert Center',
      alertCenterDesc: 'Configure alert rules, review deliveries, and manage channels',
      pluginCenter: 'Plugin Center',
      pluginCenterDesc: 'Manage installed plugins, marketplace, and repositories',
      systemSettings: 'Settings',
      systemSettingsDesc: 'Preferences, backup & restore, Telegram bots, and AI / MCP'
    }
  },
  // WorkbenchSection badge: how many settings in a group differ from defaults.
  workbench: {
    changed: 'Changed',
    changedCount: '{count} changed'
  },
  themes: {
    light: 'Light',
    dark: 'Dark',
    modeGroup: 'Mode',
    accentGroup: 'Colour theme',
    presetGroup: 'Visual Theme',
    switchToDark: 'Switch to dark',
    switchToLight: 'Switch to light',
    accents: {
      blue: 'Indigo',
      green: 'Emerald',
      violet: 'Violet',
      orange: 'Amber',
      graphite: 'Graphite'
    },
    accentDescriptions: {
      blue: 'Pure neutral canvas with indigo interactive accents',
      green: 'Pure neutral canvas with emerald interactive accents',
      violet: 'Pure neutral canvas with violet interactive accents',
      orange: 'Pure neutral canvas with warm amber interactive accents',
      graphite: 'Pure neutral canvas with monochrome graphite controls'
    }
  },
  ui: {
    revealInput: 'Show {field}',
    maskInput: 'Hide {field}',
    detailPrev: 'Previous',
    detailNext: 'Next',
    detailPrevShortcut: 'Previous (↑ / K)',
    detailNextShortcut: 'Next (↓ / J)',
    detailPosition: 'Entry {current} of {total}',
    dismiss: 'Dismiss',
    loading: 'Loading…',
    field: {
      optional: 'Optional',
      learnMore: 'Learn more'
    },
    // ListMoreMenu: the last control of a list toolbar.
    listMore: {
      label: 'More',
      bulk: 'Bulk actions',
      exitBulk: 'Exit bulk',
      view: 'Layout',
      sort: 'Sort by',
      order: 'Order',
      ascending: 'Ascending',
      descending: 'Descending'
    },
    pagination: {
      label: 'Pagination',
      count: '{count} item | {count} items',
      summary: '{count} · Page {page} / {pages}',
      page: 'Page {page}',
      previous: 'Previous',
      next: 'Next',
      go: 'Go',
      jump: 'Enter a page from 1 to {pages}.'
    },
    copy: {
      copyCommand: 'Copy command',
      showCommand: 'Show command',
      hideCommand: 'Hide command',
      revealToCopy: 'Copy failed. Show the command to copy it manually.',
      commandPrivacy: 'Contains a private token.',
      copy: 'Copy',
      copyNamed: 'Copy {name}',
      errorTitle: 'Copy failed',
      manual: 'Copy the selected text below manually.',
      copied: 'Copied',
      failed: 'Copy failed, please copy manually'
    },
    beginnerTip: {
      badge: 'Quick Tip'
    },
    combobox: {
      clear: 'Clear',
      empty: 'No matches'
    },
    table: {
      selectAll: 'Select all',
      selectRow: 'Select {name}',
      actions: 'Actions',
      empty: 'No data'
    },
    stepper: {
      label: 'Steps',
      complete: 'Completed',
      current: 'Current step',
      upcoming: 'Not started'
    },
    empty: {
      title: 'No data',
      description: 'Nothing here yet.'
    },
    status: {
      active: 'Active',
      online: 'Online',
      success: 'Success',
      pending: 'Pending',
      syncing: 'Syncing',
      issuing: 'Issuing',
      running: 'Running',
      switching: 'Switching',
      deleting: 'Deleting',
      info: 'Info',
      degraded: 'Degraded',
      blocked: 'Changes held',
      sync_failed: 'Sync failed',
      needs_upgrade: 'Needs upgrade',
      expiring: 'Expiring soon',
      warning: 'Warning',
      failed: 'Failed',
      offline: 'Offline',
      expired: 'Expired',
      traffic_blocked: 'Traffic blocked',
      danger: 'Error',
      disabled: 'Disabled',
      unknown: 'Unknown',
      neutral: 'Normal'
    }
  },
  serviceShell: {
    backToList: 'Back to services',
    kinds: {
      all: 'All',
      web: 'Web',
      port: 'Port'
    },
    list: {
      title: 'Services',
      description: 'Publish internal web apps and TCP/UDP ports with automatic HTTPS certificates and cross-node Relay.',
      create: 'Publish Service',
      kindAria: 'Service type',
      emptyTitle: 'No services yet',
      emptyDescription: 'Choose a service type: web services route by domain; port services forward TCP/UDP ports directly.',
      exampleWebTitle: 'Web Service',
      exampleWebDesc: 'e.g. publish http://127.0.0.1:8096 as https://emby.example.com',
      examplePortTitle: 'Port Forwarding',
      examplePortDesc: 'e.g. expose a game server on port 25565',
      exampleProxyTitle: 'Proxy Entry',
      exampleProxyDesc: 'e.g. expose an authenticated SOCKS / HTTP proxy on port 1080'
    },
    create: {
      title: 'Publish Service',
      description: 'Fill in the backend, entry and HTTPS step by step, then publish in one go.',
      pendingTitle: 'Wizard coming soon',
      pendingBody: 'The creation wizard is being connected to the new service API and will appear here.',
      steps: {
        type: 'Type',
        backend: 'Backend & node',
        entry: 'Entry',
        https: 'Path & HTTPS',
        confirm: 'Confirm'
      }
    },
    detail: {
      title: 'Service #{id}',
      tabsAria: 'Service details',
      pendingTitle: 'Details coming soon',
      pendingBody: 'The service details page is being connected to the new service API.',
      tabs: {
        overview: 'Overview',
        settings: 'Settings',
        traffic: 'Traffic',
        logs: 'Logs',
        diagnostics: 'Diagnostics',
        resources: 'Related'
      }
    }
  },
  designSystem: {
    intro: 'Tokens and components of the five themes. Each theme has a complete light and dark palette; states combine colour, shape and text, while protocols and other metadata stay neutral.',
    nestedBody: 'Nested sections drop their border, shadow and fill and are separated by a single hairline.',
    toneBorder: 'Border',
    toneMark: 'Mark',
    swatchGroups: {
      backgrounds: 'Canvas and surfaces',
      borders: 'Hairlines',
      text: 'Text',
      sidebar: 'Sidebar',
      accent: 'Primary and buttons',
      charts: 'Chart palette',
      protocols: 'Protocol micro-tags'
    },
    badges: {
      info: 'Syncing'
    },
    metrics: {
      cpu: 'CPU',
      memory: 'Memory',
      disk: 'Disk',
      quota: 'Cycle Quota'
    },
    title: 'Design System',
    description: 'Switch mode and theme to check hierarchy, states and contrast.',
    themeNow: 'Current look: {theme}',
    sections: {
      tokens: 'Colour & type',
      actions: 'Actions',
      forms: 'Forms',
      navigation: 'Navigation & steps',
      data: 'Data display',
      feedback: 'Status & feedback'
    },
    swatches: {
      sidebar: 'Sidebar',
      sidebarHover: 'Sidebar hover',
      sidebarActive: 'Sidebar current',
      sidebarText: 'Sidebar text',
      borderControl: 'Control border',
      raised: 'Raised surface',
      sunken: 'Sunken',
      hover: 'Hover',
      active: 'Selected',
      borderSubtle: 'Subtle hairline',
      borderStrong: 'Strong hairline',
      textSecondary: 'Secondary text',
      textTertiary: 'Tertiary text',
      primaryHover: 'Primary hover',
      primarySoft: 'Primary soft',
      buttonBg: 'Button solid',
      brand: 'Brand fill',
      chart1: 'Chart 1',
      chart2: 'Chart 2',
      chart3: 'Chart 3',
      chart4: 'Chart 4',
      chart5: 'Chart 5',
      chart6: 'Chart 6',
      chart7: 'Chart 7',
      canvas: 'Canvas',
      surface: 'Surface',
      subtle: 'Subtle',
      border: 'Border',
      text: 'Text',
      muted: 'Muted text',
      primary: 'Primary',
      accent: 'Accent',
      success: 'Success',
      warning: 'Warning',
      danger: 'Danger',
      info: 'Info'
    },
    typeDisplay: 'Publish private services to the internet, safely',
    typeBody: 'Prose uses the system UI font; addresses, ports and IDs use a monospace font for easy checking.',
    publish: 'Publish Service',
    ghost: 'Secondary action',
    small: 'Small',
    tooltip: 'Tooltips add context and never carry required information',
    hoverMe: 'Hover for a tip',
    menuPicked: 'Picked: {label}',
    menuOpen: 'Open',
    menuDiagnose: 'Diagnose',
    fieldBackend: 'Backend address',
    fieldBackendHelp: 'Requests reaching the entry are forwarded here. Type one or pick a known backend.',
    fieldDomain: 'Domain',
    domainError: 'Enter a full public domain, e.g. emby.example.com',
    fieldNode: 'Entry node',
    nodeLocal: 'This machine',
    fieldProtocol: 'Protocol',
    switchHttps: 'Automatic HTTPS',
    switchHttpsHelp: 'Issue and renew certificates automatically and redirect HTTP to HTTPS.',
    switchHttp3: 'HTTP/3',
    switchHttp3Hint: 'The entry node must allow UDP port 443.',
    switchDisabled: 'Locked option',
    calloutInfoTitle: 'Access path is chosen for you',
    calloutInfoBody: 'The entry connects directly when it can reach the backend; otherwise it relays automatically.',
    calloutWarnTitle: 'Node needs an upgrade',
    calloutWarnBody: 'This node version cannot receive service-center configuration. Its last applied configuration is kept until it is upgraded.',
    calloutDangerBody: 'Certificate issuance failed: the DNS record does not point at the entry node yet.',
    calloutSuccessBody: 'Configuration is active on all nodes.',
    upgradeGuide: 'Upgrade guide',
    stepHints: {
      type: 'Web or port',
      backend: 'Where it runs',
      entry: 'Where it is reached',
      https: 'Handled for you',
      confirm: 'Review and publish'
    },
    colName: 'Name',
    colStatus: 'Status',
    colEntry: 'Entry',
    colBackend: 'Backend',
    colRequests: 'Requests',
    tableAria: 'Example services',
    kvPath: 'Access path',
    kvPathValue: 'Direct to backend',
    kvCert: 'Certificate',
    kvUpdated: 'Last updated',
    emptyTitle: 'No matching services',
    emptyBody: 'Adjust the filters or publish a new service.',
    openDrawer: 'Open drawer',
    openModal: 'Open dialog',
    drawerTitle: 'Emby',
    drawerSubtitle: 'Web service · this machine',
    drawerRoutingTitle: 'Entry & Backend',
    drawerRuntimeTitle: 'Runtime & TLS',
    modalTitle: 'Delete this service?',
    modalBody: 'The entry stops accepting requests immediately. Shared listeners and certificates are kept.'
  }
}
