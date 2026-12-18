// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// License administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const licenseAdminDe: SectionResources<'licenseAdmin'> = {
  title: 'Lizenz',
  description:
    'Edition, Laufzeit und Plätze dieser Installation und der Ort zum Hochladen eines Lizenzschlüssels. Der Schlüssel wird auf diesem Server geprüft; es wird nichts gesendet.',
  tileBody: 'Edition, Laufzeit und Plätze ansehen und einen Lizenzschlüssel hochladen.',
  edition: 'Edition',
  editionBody: 'Wofür diese Installation lizenziert ist.',
  plan: 'Edition',
  plans: {
    community: 'Community',
    business: 'Business',
    enterprise: 'Enterprise',
  },
  statusLabel: 'Status',
  statuses: {
    community: 'Community, kein Lizenzschlüssel',
    active: 'Aktiv',
    grace: 'Abgelaufen, in der Kulanzfrist',
    expired: 'Abgelaufen',
    not_yet_valid: 'Noch nicht gültig',
    invalid: 'Schlüssel ungültig',
  },
  company: 'Lizenziert für',
  licenseId: 'Lizenz-ID',
  expires: 'Läuft ab',
  graceEnds: 'Kostenpflichtige Funktionen enden',
  instanceId: 'Instanz-ID',
  instanceIdHint:
    'Nennen Sie diese ID, wenn Sie eine an diese Installation gebundene Lizenz anfordern.',
  copy: 'Instanz-ID kopieren',
  copied: 'Instanz-ID kopiert',
  source: 'Schlüssel gesetzt durch',
  sources: {
    none: 'Kein Schlüssel',
    environment: 'Die Serverumgebung',
    uploaded: 'Hier hochgeladen',
  },
  none: 'Keine',
  graceNotice:
    'Die Lizenz ist abgelaufen. Kostenpflichtige Funktionen enden am {{date}}; erneuern Sie den Schlüssel bis dahin. Ihre Daten und alle Community-Funktionen sind nicht betroffen.',
  expiredNotice:
    'Die Lizenz ist abgelaufen und die Kulanzfrist ist beendet. Kostenpflichtige Funktionen sind aus. Ihre Daten und alle Community-Funktionen sind nicht betroffen.',
  notYetValidNotice:
    'Die Lizenz ist noch nicht gültig. Prüfen Sie das Serverdatum oder fragen Sie den Aussteller des Schlüssels.',
  invalidNotice:
    'Der Lizenzschlüssel auf diesem Server konnte nicht geprüft werden ({{reason}}). Die Installation läuft als Community.',
  reasons: {
    malformed: 'er ist kein Lizenzschlüssel',
    unknown_key: 'er wurde mit einem Schlüssel signiert, dem diese Version nicht vertraut',
    bad_signature: 'die Signatur stimmt nicht',
    invalid_claims: 'sein Inhalt ist ungültig',
    other_instance: 'er wurde für eine andere Installation ausgestellt',
  },
  seatsTitle: 'Plätze',
  seatsBody:
    'Personen, die in den letzten {{days}} Tagen aktiv waren. Die Plätze dürfen 14 Tage lang überschritten werden; danach können nur neue Personen nicht mehr aktiviert werden. Wer bereits Zugriff hat, wird nie ausgesperrt.',
  named: 'Vollnutzer',
  viewers: 'Betrachter',
  usage: '{{used}} von {{limit}}',
  usageUnlimited: '{{used}}, keine Begrenzung',
  overNotice:
    'Sie haben mehr Nutzer als Ihre Lizenz abdeckt. Bis {{date}} ändert sich nichts; danach können keine neuen Personen aktiviert werden.',
  blockingNotice:
    'Sie haben mehr Nutzer als Ihre Lizenz abdeckt und die Kulanzfrist ist abgelaufen, daher können keine neuen Personen aktiviert werden. Bestehende Nutzer sind nicht betroffen.',
  atLimitNotice: 'Alle Plätze Ihrer Lizenz sind belegt.',
  noSeats: 'Es gibt keinen Lizenzschlüssel, daher werden keine Plätze gezählt.',
  reportTitle: 'Nutzungsbericht',
  reportBody:
    'Ein signierter Bericht über die Platzzahlen für die nutzungsbasierte Abrechnung. Er enthält keine Namen oder E-Mail-Adressen. Senden Sie ihn nur an den Anbieter, wenn Sie das möchten; Kpivia sendet ihn nie.',
  download: 'Bericht herunterladen',
  keyTitle: 'Lizenzschlüssel',
  keyBody:
    'Fügen Sie einen Lizenzschlüssel ein, um ihn sofort ohne Neustart zu aktivieren. Er wird auf diesem Server geprüft und verschlüsselt gespeichert.',
  keyLabel: 'Lizenzschlüssel',
  keyHint: 'Beginnt mit eyJ und besteht aus drei durch Punkte getrennten Teilen.',
  activate: 'Schlüssel aktivieren',
  replace: 'Schlüssel ersetzen',
  activated: 'Lizenzschlüssel aktiviert.',
  remove: 'Schlüssel entfernen',
  removeConfirm:
    'Den hochgeladenen Schlüssel entfernen? Kostenpflichtige Funktionen werden ausgeschaltet. Ihre Daten und alle Community-Funktionen sind nicht betroffen.',
  removeYes: 'Schlüssel entfernen',
  removeNo: 'Abbrechen',
  removed: 'Lizenzschlüssel entfernt.',
  managedByEnvironment:
    'Der Schlüssel wird von der Serverumgebung gesetzt (KPIVIA_LICENSE_KEY oder KPIVIA_LICENSE_FILE). Ändern Sie ihn dort und starten Sie den Server neu.',
}
