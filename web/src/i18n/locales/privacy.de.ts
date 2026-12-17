// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Privacy administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const privacyDe: SectionResources<'privacy'> = {
  title: 'Datenschutz (DSGVO)',
  description:
    'Sehen Sie, welche personenbezogenen Daten Kpivia speichert, beantworten Sie Auskunfts- und Löschanfragen und entwerfen Sie Ihre Verzeichnisse.',
  tileBody: 'Inventar personenbezogener Daten, Datenexport, Löschung, VVT- und DSFA-Entwürfe.',
  inventory: {
    title: 'Inventar personenbezogener Daten',
    description:
      'Was Kpivia über Personen speichert, warum, wie lange und was die Löschung bewirkt. Rechtsgrundlagen sind Vorschläge: Sie entscheiden.',
    data: 'Daten',
    purpose: 'Zweck',
    legalBasis: 'Vorgeschlagene Rechtsgrundlage',
    retention: 'Aufbewahrung',
    erasure: 'Bei Löschung',
    records: 'Datensätze',
    inExport: 'Im Datenexport enthalten',
    notInExport: 'Nicht im Datenexport',
  },
  retention: {
    title: 'Geltende Aufbewahrungseinstellungen',
    description: 'Werden über Umgebungsvariablen auf dem Server gesetzt; zum Ändern neu starten.',
    name: 'Einstellung',
    value: 'Wert',
    variable: 'Variable',
  },
  documents: {
    title: 'Verzeichnisse',
    description:
      'Aus dem Inventar ausgefüllte Entwürfe. Vervollständigen Sie die mit TODO markierten Punkte und bewahren Sie das Ergebnis bei Ihren Unterlagen auf.',
    ropa: 'VVT-Entwurf herunterladen (Art. 30)',
    dpia: 'DSFA-Entwurf herunterladen (Art. 35)',
  },
  people: {
    title: 'Anfragen von Personen',
    description:
      'Exportieren Sie alles, was über eine Person gespeichert ist (Art. 15 und 20), oder löschen Sie sie (Art. 17). Beides wird protokolliert.',
    person: 'Person',
    choose: 'Person auswählen',
    export: 'Daten exportieren',
    erase: 'Löschen…',
    unavailable: 'Keine Personen anzuzeigen.',
  },
  erase: {
    title: '{{name}} löschen?',
    description:
      'Dies löscht das Konto, Sitzungen, Token, Mitgliedschaften und den Abfrageverlauf und entfernt Name, IP-Adresse und User-Agent aus den Audit-Ereignissen der Person. Das Audit-Protokoll bleibt intakt und überprüfbar. Von der Person erstellte Inhalte bleiben bestehen. Dies kann nicht rückgängig gemacht werden.',
    confirm: 'Geben Sie zur Bestätigung die E-Mail-Adresse {{email}} ein',
    submit: 'Endgültig löschen',
    cancel: 'Abbrechen',
    working: 'Wird bearbeitet…',
    done: 'Gelöscht. {{events}} Audit-Ereignisse pseudonymisiert, {{queries}} Abfragen gelöscht.',
  },
  account: {
    title: 'Ihre Daten',
    description: 'Laden Sie alles, was Kpivia über Sie speichert, als JSON-Datei herunter.',
    download: 'Meine Daten herunterladen',
  },
}
