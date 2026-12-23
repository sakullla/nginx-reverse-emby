// Login & Setup Wizard onboarding copy (value chips, token help, token roles,
// and first-run save checklist). Merged into base `login` and `setup` keys.
export default {
  login: {
    valueChipsAria: 'Key capabilities',
    valueChips: {
      media: 'Emby / Jellyfin Ready',
      https: 'Auto HTTPS',
      relay: 'Multi-Node Relay'
    },
    helpSubtitle: 'Docker logs or Linux .env',
    helpDockerLabel: 'Inspect container logs to find your token',
    helpMoreLabel: 'Show full recovery steps',
    helpHideLabel: 'Hide recovery steps'
  },
  setup: {
    dockerCmdLabel: 'Find setup code on Docker host',
    rolesTitle: 'What is each token for?',
    rolePanelTitle: 'Panel Token',
    rolePanelBadge: 'Daily sign-in',
    rolePanelDesc: 'Used to sign in to this web console. Save it in your password manager.',
    roleRegisterTitle: 'Register Token',
    roleRegisterBadge: 'Joining nodes',
    roleRegisterDesc: 'Used only when attaching remote Agent servers—not needed for daily browsing.',
    copyBoth: 'Copy Both Tokens',
    copiedBoth: 'Both Tokens Copied',
    checklistTitle: 'Before entering the console',
    checklistPanel: 'I have saved the Panel Token',
    checklistRegister: 'I have saved the Register Token',
    checklistAllSaved: 'Both tokens are backed up—you are ready to enter.',
    checklistReminder: 'You can enter anytime, though saving both tokens first is strongly recommended.',
    panelTokenHint: 'Use this next time you sign in to the console',
    registerTokenHint: 'Use this when enrolling remote Agent nodes'
  }
}
