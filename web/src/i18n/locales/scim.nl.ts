// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SCIM provisioning administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { PartialSectionResources } from '../sections'

export const scimNl: PartialSectionResources<'scim'> = {
  title: 'SCIM-provisioning',
  description:
    'Laat uw identiteitsprovider personen en groepen automatisch aanmaken, bijwerken en deactiveren (SCIM 2.0).',
  connection: 'Verbinding',
  connectionDescription:
    'Geef de identiteitsprovider de basis-URL en het token hieronder. Personen worden zonder wachtwoord aangemaakt en melden zich aan met single sign-on.',
  baseUrl: 'SCIM-basis-URL',
  baseUrlHint: 'Voer dit in als tenant-URL bij de identiteitsprovider.',
  noBaseUrl:
    'KPIVIA_PUBLIC_URL is niet ingesteld op de server, dus de basis-URL is onbekend. Stel dit in op het adres waarmee mensen Kpivia bereiken; de SCIM-basis-URL is dat adres gevolgd door /scim/v2.',
  enabled: 'SCIM-provisioning inschakelen',
  enabledHint:
    'Standaard uitgeschakeld. Zolang dit uit staat, wordt de identiteitsprovider geweigerd, welk token die ook gebruikt.',
  provider: 'Single sign-on-provider',
  noProvider: 'Geen',
  providerHint:
    'De provider waartoe uw SCIM-directory behoort. Personen die daarmee worden geprovisioneerd, mogen zich er dan mee aanmelden, ook al verifieert die geen e-mailadressen (Microsoft Entra ID doet dat nooit). Zonder deze koppeling kunnen ze zich niet aanmelden.',
  adminGroups: 'Toestaan dat personen worden toegevoegd aan groepen met beheerdersrollen',
  adminGroupsHint:
    'Uit: de identiteitsprovider kan niemand in een groep plaatsen die beheerdersmachtigingen draagt. Zet dit alleen aan als u iedereen vertrouwt die die groep bij de identiteitsprovider kan beheren.',
  save: 'Instellingen opslaan',
  saved: 'SCIM-instellingen opgeslagen.',
  working: 'Bezig…',
  cancel: 'Annuleren',
  tokenTitle: 'Token',
  tokenDescription:
    'De identiteitsprovider stuurt dit token mee met elk verzoek. Het werkt alleen voor SCIM en Kpivia bewaart er alleen een hash van.',
  noToken: 'Nog geen token. Genereer er een om de identiteitsprovider te koppelen.',
  tokenPrefix: 'Token',
  tokenCreated: 'Aangemaakt',
  tokenLastUsed: 'Laatst gebruikt',
  tokenNeverUsed: 'Nooit',
  tokenExpires: 'Verloopt',
  tokenExpired: 'Verlopen. Vernieuw het token.',
  tokenExpiresSoon: 'Verloopt binnenkort. Vernieuw het token voordat het zover is.',
  tokenDays: 'Geldig voor (dagen)',
  tokenDaysHint:
    'Geldt wanneer u het token genereert of vernieuwt: 1 tot 730 dagen. Zodra het verloopt, wordt de identiteitsprovider geweigerd totdat u het token vernieuwt.',
  generate: 'Token genereren',
  rotate: 'Token vernieuwen',
  revoke: 'Token intrekken',
  tokenShownTitle: 'SCIM-token',
  tokenShownBody:
    'Kopieer dit token nu naar de identiteitsprovider. Het wordt maar één keer getoond en kan later niet meer worden opgehaald.',
  rotateTitle: 'Het token vernieuwen?',
  rotateBody:
    'Het huidige token werkt direct niet meer. Provisioning mislukt totdat u het nieuwe token bij de identiteitsprovider invoert.',
  revokeTitle: 'Het token intrekken?',
  revokeBody:
    'Provisioning stopt totdat u een nieuw token genereert. Personen en groepen die al zijn geprovisioneerd blijven zoals ze zijn.',
  revoked: 'Token ingetrokken.',
}
