// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Usage analytics and access review strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const governanceSv: SectionResources<'governance'> = {
  title: 'Användning och behörighetsgranskning',
  description:
    'Se hur Kpivia används, hitta inaktuellt innehåll och granska vem som kommer åt vad.',
  tileBody: 'Användningsstatistik, inaktuellt innehåll och rapport för behörighetsgranskning.',
  period: 'Period',
  periodDays_one: 'Senaste {{count}} dagen',
  periodDays_other: 'Senaste {{count}} dagarna',
  usage: {
    title: 'Användning',
    activePeople: 'Aktiva personer',
    activePeopleHint: '{{count}} loggade in under perioden',
    queries: 'Frågor',
    queriesHint: '{{count}} misslyckades',
    queriers: 'Personer som körde frågor',
    neverSignedIn: 'Har aldrig loggat in',
    disabled: 'Inaktiverade konton',
    serviceAccounts: 'Tjänstekonton',
    daily: 'Frågor per dag',
    dailyLabel: '{{day}}: {{count}} frågor, {{failed}} misslyckades',
    topQueriers: 'Mest aktiva',
    anonymous: 'Anonym',
    queriesCount_one: '{{count}} fråga',
    queriesCount_other: '{{count}} frågor',
    noQueries: 'Inga frågor under perioden.',
  },
  stale: {
    title: 'Inaktuellt innehåll',
    description: 'Objekt som ingen har ändrat på {{count}} dagar.',
    none: 'Inget inaktuellt innehåll.',
    kind: 'Typ',
    name: 'Namn',
    updated: 'Senast ändrad',
    more: 'och {{count}} till som inte visas',
    total_one: '{{count}} inaktuellt objekt av {{all}}',
    total_other: '{{count}} inaktuella objekt av {{all}}',
  },
  review: {
    title: 'Behörighetsgranskning',
    description:
      'Alla konton med roller, grupper och behörigheter. Granska regelbundet och ta bort åtkomst som ingen behöver (ISO 27001 A.5.18).',
    download: 'Ladda ner CSV',
    inactiveAfter: 'Inaktiv efter',
    inactiveDays_one: '{{count}} dag',
    inactiveDays_other: '{{count}} dagar',
    flagged_one: '{{count}} konto behöver granskas',
    flagged_other: '{{count}} konton behöver granskas',
    allClear: 'Inget konto behöver granskas.',
    account: 'Konto',
    status: 'Status',
    lastSignIn: 'Senaste inloggning',
    never: 'Aldrig',
    mfa: 'Tvåstegs',
    roles: 'Roller',
    groups: 'Grupper',
    grants: 'Behörigheter',
    flags: 'Flaggor',
    yes: 'Ja',
    no: 'Nej',
    none: 'Inga',
    viaGroup: '{{role}} (via grupp)',
    serviceAccount: 'Tjänstekonto',
    empty: 'Det finns inga konton.',
  },
  flag: {
    never_signed_in: 'Har aldrig loggat in',
    inactive: 'Inaktiv',
    no_roles: 'Ingen roll',
    disabled_with_access: 'Inaktiverad, har fortfarande åtkomst',
    admin_without_mfa: 'Admin utan tvåstegs',
  },
  status: {
    active: 'Aktiv',
    disabled: 'Inaktiverad',
    invited: 'Inbjuden',
  },
}
