// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// GDPR toolkit strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

export const privacyEn = {
  title: 'Privacy (GDPR)',
  description:
    'See what personal data Kpivia stores, answer access and erasure requests, and draft your records.',
  tileBody: 'Personal data inventory, data export, erasure, RoPA and DPIA drafts.',
  inventory: {
    title: 'Personal data inventory',
    description:
      'What Kpivia stores about people, why, for how long, and what erasure does. Legal bases are suggestions: you decide.',
    data: 'Data',
    purpose: 'Purpose',
    legalBasis: 'Suggested legal basis',
    retention: 'Retention',
    erasure: 'On erasure',
    records: 'Records',
    inExport: 'Included in the data export',
    notInExport: 'Not in the data export',
  },
  retention: {
    title: 'Retention settings in effect',
    description: 'Set with environment variables on the server; restart to change them.',
    name: 'Setting',
    value: 'Value',
    variable: 'Variable',
  },
  documents: {
    title: 'Records',
    description:
      'Drafts filled in from the inventory. Complete the items marked TODO and keep the result with your records.',
    ropa: 'Download RoPA draft (Art. 30)',
    dpia: 'Download DPIA draft (Art. 35)',
  },
  people: {
    title: 'Requests from people',
    description:
      'Export everything held about a person (Art. 15 and 20) or erase them (Art. 17). Both are audited.',
    person: 'Person',
    choose: 'Choose a person',
    export: 'Export data',
    erase: 'Erase…',
    unavailable: 'No people to show.',
  },
  erase: {
    title: 'Erase {{name}}?',
    description:
      'This deletes the account, sessions, tokens, memberships and query history, and removes the name, IP address and user agent from their audit events. The audit log stays intact and verifiable. Content they authored stays. This cannot be undone.',
    confirm: 'Type the email address {{email}} to confirm',
    submit: 'Erase permanently',
    cancel: 'Cancel',
    working: 'Working…',
    done: 'Erased. {{events}} audit events pseudonymised, {{queries}} queries deleted.',
  },
  account: {
    title: 'Your data',
    description: 'Download everything Kpivia holds about you as a JSON file.',
    download: 'Download my data',
  },
}
