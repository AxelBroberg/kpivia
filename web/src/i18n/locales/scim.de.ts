// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SCIM provisioning administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { PartialSectionResources } from '../sections'

export const scimDe: PartialSectionResources<'scim'> = {
  title: 'SCIM-Bereitstellung',
  description:
    'Lassen Sie Ihren Identitätsanbieter Benutzer und Gruppen automatisch anlegen, aktualisieren und deaktivieren (SCIM 2.0).',
  connection: 'Verbindung',
  connectionDescription:
    'Geben Sie dem Identitätsanbieter die Basis-URL und den Token unten. Benutzer werden ohne Passwort angelegt und melden sich per Single Sign-on an.',
  baseUrl: 'SCIM-Basis-URL',
  baseUrlHint: 'Tragen Sie diese beim Identitätsanbieter als Mandanten-URL ein.',
  noBaseUrl:
    'KPIVIA_PUBLIC_URL ist auf dem Server nicht gesetzt, daher ist die Basis-URL unbekannt. Setzen Sie sie auf die Adresse, unter der Benutzer Kpivia erreichen; die SCIM-Basis-URL ist diese Adresse gefolgt von /scim/v2.',
  enabled: 'SCIM-Bereitstellung aktivieren',
  enabledHint:
    'Standardmäßig aus. Solange sie aus ist, wird der Identitätsanbieter abgewiesen, unabhängig von seinem Token.',
  provider: 'Single-Sign-on-Anbieter',
  noProvider: 'Keiner',
  providerHint:
    'Der Anbieter, zu dem Ihr SCIM-Verzeichnis gehört. Von ihm bereitgestellte Benutzer dürfen sich dann über ihn anmelden, auch wenn er E-Mail-Adressen nicht verifiziert (Microsoft Entra ID tut das nie). Ohne ihn können sie sich nicht anmelden.',
  adminGroups: 'Hinzufügen von Benutzern zu Gruppen mit administrativen Rollen erlauben',
  adminGroupsHint:
    'Aus: Der Identitätsanbieter kann niemanden in eine Gruppe aufnehmen, die administrative Berechtigungen trägt. Aktivieren Sie dies nur, wenn Sie allen vertrauen, die diese Gruppe beim Identitätsanbieter verwalten können.',
  save: 'Einstellungen speichern',
  saved: 'SCIM-Einstellungen gespeichert.',
  working: 'Wird bearbeitet…',
  cancel: 'Abbrechen',
  tokenTitle: 'Token',
  tokenDescription:
    'Der Identitätsanbieter sendet diesen Token mit jeder Anfrage. Er gilt nur für SCIM, und Kpivia speichert nur einen Hash davon.',
  noToken: 'Noch kein Token. Erzeugen Sie einen, um den Identitätsanbieter zu verbinden.',
  tokenPrefix: 'Token',
  tokenCreated: 'Erstellt',
  tokenLastUsed: 'Zuletzt verwendet',
  tokenNeverUsed: 'Nie',
  tokenExpires: 'Läuft ab',
  tokenExpired: 'Abgelaufen. Erneuern Sie den Token.',
  tokenExpiresSoon: 'Läuft bald ab. Erneuern Sie den Token vorher.',
  tokenDays: 'Gültig für (Tage)',
  tokenDaysHint:
    'Gilt beim Erzeugen oder Erneuern des Tokens: 1 bis 730 Tage. Nach Ablauf wird der Identitätsanbieter abgewiesen, bis Sie den Token erneuern.',
  generate: 'Token erzeugen',
  rotate: 'Token erneuern',
  revoke: 'Token widerrufen',
  tokenShownTitle: 'SCIM-Token',
  tokenShownBody:
    'Kopieren Sie diesen Token jetzt in den Identitätsanbieter. Er wird nur einmal angezeigt und kann später nicht abgerufen werden.',
  rotateTitle: 'Token erneuern?',
  rotateBody:
    'Der aktuelle Token funktioniert sofort nicht mehr. Die Bereitstellung schlägt fehl, bis Sie den neuen Token beim Identitätsanbieter eintragen.',
  revokeTitle: 'Token widerrufen?',
  revokeBody:
    'Die Bereitstellung stoppt, bis Sie einen neuen Token erzeugen. Bereits bereitgestellte Benutzer und Gruppen bleiben unverändert.',
  revoked: 'Token widerrufen.',
}
