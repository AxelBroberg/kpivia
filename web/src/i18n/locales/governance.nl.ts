// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Governance administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const governanceNl: SectionResources<'governance'> = {
  title: 'Gebruik en toegangsbeoordeling',
  description:
    'Zie hoe Kpivia wordt gebruikt, vind verouderde inhoud en beoordeel wie waartoe toegang heeft.',
  tileBody: 'Gebruiksanalyse, verouderde inhoud en het rapport voor de toegangsbeoordeling.',
  period: 'Periode',
  periodDays_one: 'Laatste {{count}} dag',
  periodDays_other: 'Laatste {{count}} dagen',
  usage: {
    title: 'Gebruik',
    activePeople: 'Actieve mensen',
    activePeopleHint: '{{count}} aangemeld in de periode',
    queries: 'Query’s',
    queriesHint: '{{count}} mislukt',
    queriers: 'Mensen die query’s uitvoeren',
    neverSignedIn: 'Nooit aangemeld',
    disabled: 'Uitgeschakelde accounts',
    serviceAccounts: 'Serviceaccounts',
    daily: 'Query’s per dag',
    dailyLabel: '{{day}}: {{count}} query’s, {{failed}} mislukt',
    topQueriers: 'Meest actief',
    anonymous: 'Anoniem',
    queriesCount_one: '{{count}} query',
    queriesCount_other: '{{count}} query’s',
    noQueries: 'Geen query’s in deze periode.',
  },
  stale: {
    title: 'Verouderde inhoud',
    description: 'Items die al {{count}} dagen door niemand zijn gewijzigd.',
    none: 'Geen verouderde inhoud.',
    kind: 'Soort',
    name: 'Naam',
    updated: 'Laatst gewijzigd',
    more: 'en nog {{count}} niet getoond',
    total_one: '{{count}} verouderd item van {{all}}',
    total_other: '{{count}} verouderde items van {{all}}',
  },
  review: {
    title: 'Toegangsbeoordeling',
    description:
      'Elk account met zijn rollen, groepen en rechten. Beoordeel het regelmatig en verwijder toegang die niemand nodig heeft (ISO 27001 A.5.18).',
    download: 'CSV downloaden',
    inactiveAfter: 'Inactief na',
    inactiveDays_one: '{{count}} dag',
    inactiveDays_other: '{{count}} dagen',
    flagged_one: '{{count}} account vraagt aandacht',
    flagged_other: '{{count}} accounts vragen aandacht',
    allClear: 'Geen account vraagt aandacht.',
    account: 'Account',
    status: 'Status',
    lastSignIn: 'Laatste aanmelding',
    never: 'Nooit',
    mfa: 'Tweestapsverificatie',
    roles: 'Rollen',
    groups: 'Groepen',
    grants: 'Rechten',
    flags: 'Markeringen',
    yes: 'Ja',
    no: 'Nee',
    none: 'Geen',
    viaGroup: '{{role}} (via groep)',
    serviceAccount: 'Serviceaccount',
    empty: 'Er zijn geen accounts.',
  },
  flag: {
    never_signed_in: 'Nooit aangemeld',
    inactive: 'Inactief',
    no_roles: 'Geen rol',
    disabled_with_access: 'Uitgeschakeld, heeft nog toegang',
    admin_without_mfa: 'Beheerder zonder tweestapsverificatie',
  },
  status: {
    active: 'Actief',
    disabled: 'Uitgeschakeld',
    invited: 'Uitgenodigd',
  },
}
