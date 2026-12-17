// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Governance administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const governanceDe: SectionResources<'governance'> = {
  title: 'Nutzung und Zugriffsprüfung',
  description:
    'Sehen Sie, wie Kpivia genutzt wird, finden Sie veraltete Inhalte und prüfen Sie, wer worauf zugreifen kann.',
  tileBody: 'Nutzungsanalyse, veraltete Inhalte und der Bericht zur Zugriffsprüfung.',
  period: 'Zeitraum',
  periodDays_one: 'Letzter {{count}} Tag',
  periodDays_other: 'Letzte {{count}} Tage',
  usage: {
    title: 'Nutzung',
    activePeople: 'Aktive Personen',
    activePeopleHint: '{{count}} im Zeitraum angemeldet',
    queries: 'Abfragen',
    queriesHint: '{{count}} fehlgeschlagen',
    queriers: 'Personen mit Abfragen',
    neverSignedIn: 'Nie angemeldet',
    disabled: 'Deaktivierte Konten',
    serviceAccounts: 'Dienstkonten',
    daily: 'Abfragen pro Tag',
    dailyLabel: '{{day}}: {{count}} Abfragen, {{failed}} fehlgeschlagen',
    topQueriers: 'Am aktivsten',
    anonymous: 'Anonym',
    queriesCount_one: '{{count}} Abfrage',
    queriesCount_other: '{{count}} Abfragen',
    noQueries: 'Keine Abfragen in diesem Zeitraum.',
  },
  stale: {
    title: 'Veraltete Inhalte',
    description: 'Elemente, die seit {{count}} Tagen niemand geändert hat.',
    none: 'Keine veralteten Inhalte.',
    kind: 'Art',
    name: 'Name',
    updated: 'Zuletzt geändert',
    more: 'und {{count}} weitere nicht angezeigt',
    total_one: '{{count}} veraltetes Element von {{all}}',
    total_other: '{{count}} veraltete Elemente von {{all}}',
  },
  review: {
    title: 'Zugriffsprüfung',
    description:
      'Jedes Konto mit seinen Rollen, Gruppen und Freigaben. Prüfen Sie es regelmäßig und entfernen Sie Zugriffe, die niemand braucht (ISO 27001 A.5.18).',
    download: 'CSV herunterladen',
    inactiveAfter: 'Inaktiv nach',
    inactiveDays_one: '{{count}} Tag',
    inactiveDays_other: '{{count}} Tage',
    flagged_one: '{{count}} Konto braucht Aufmerksamkeit',
    flagged_other: '{{count}} Konten brauchen Aufmerksamkeit',
    allClear: 'Kein Konto braucht Aufmerksamkeit.',
    account: 'Konto',
    status: 'Status',
    lastSignIn: 'Letzte Anmeldung',
    never: 'Nie',
    mfa: 'Zwei-Faktor',
    roles: 'Rollen',
    groups: 'Gruppen',
    grants: 'Freigaben',
    flags: 'Hinweise',
    yes: 'Ja',
    no: 'Nein',
    none: 'Keine',
    viaGroup: '{{role}} (über Gruppe)',
    serviceAccount: 'Dienstkonto',
    empty: 'Es gibt keine Konten.',
  },
  flag: {
    never_signed_in: 'Nie angemeldet',
    inactive: 'Inaktiv',
    no_roles: 'Keine Rolle',
    disabled_with_access: 'Deaktiviert, hat noch Zugriff',
    admin_without_mfa: 'Admin ohne Zwei-Faktor',
  },
  status: {
    active: 'Aktiv',
    disabled: 'Deaktiviert',
    invited: 'Eingeladen',
  },
}
