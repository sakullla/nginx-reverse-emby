// Capture scenario: service creation wizard.
export const steps = [
  {
    name: 'services-wizard',
    order: 310,
    async run({ L, capture, open }) {
      await open('/services/new', L('向导即将开放', 'Wizard coming soon'))
      await capture('services-create')
    }
  }
]
