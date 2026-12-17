// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SCIM provisioning administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const scimSv: SectionResources<'scim'> = {
  title: 'SCIM-provisionering',
  description:
    'Låt din identitetsleverantör skapa, uppdatera och inaktivera personer och grupper automatiskt (SCIM 2.0).',
  connection: 'Anslutning',
  connectionDescription:
    'Ge identitetsleverantören bas-URL:en och token nedan. Personer skapas utan lösenord och loggar in med enkel inloggning.',
  baseUrl: 'SCIM-bas-URL',
  baseUrlHint: 'Ange den som tenant-URL hos identitetsleverantören.',
  noBaseUrl:
    'KPIVIA_PUBLIC_URL är inte satt på servern, så bas-URL:en är okänd. Sätt den till adressen som folk använder för att nå Kpivia; SCIM-bas-URL:en är den adressen följd av /scim/v2.',
  enabled: 'Aktivera SCIM-provisionering',
  enabledHint: 'Av som standard. När den är av nekas identitetsleverantören, oavsett token.',
  provider: 'Leverantör för enkel inloggning',
  noProvider: 'Ingen',
  providerHint:
    'Leverantören som din SCIM-katalog tillhör. Personer den provisionerar får då logga in via den, trots att den inte verifierar e-postadresser (Microsoft Entra ID gör aldrig det). Utan den kan de inte logga in.',
  adminGroups: 'Tillåt att personer läggs i grupper med administrativa roller',
  adminGroupsHint:
    'Av: identitetsleverantören kan inte lägga någon i en grupp som har administrativa behörigheter. Aktivera bara om du litar på alla som kan hantera gruppen hos identitetsleverantören.',
  save: 'Spara inställningar',
  saved: 'SCIM-inställningarna sparades.',
  working: 'Arbetar…',
  cancel: 'Avbryt',
  tokenTitle: 'Token',
  tokenDescription:
    'Identitetsleverantören skickar den här token med varje anrop. Den gäller bara för SCIM, och Kpivia lagrar bara en hash av den.',
  noToken: 'Ingen token ännu. Skapa en för att ansluta identitetsleverantören.',
  tokenPrefix: 'Token',
  tokenCreated: 'Skapad',
  tokenLastUsed: 'Senast använd',
  tokenNeverUsed: 'Aldrig',
  tokenExpires: 'Går ut',
  tokenExpired: 'Utgången. Byt token.',
  tokenExpiresSoon: 'Går snart ut. Byt token innan dess.',
  tokenDays: 'Giltig i (dagar)',
  tokenDaysHint:
    'Gäller när du skapar eller byter token: 1 till 730 dagar. När den har gått ut nekas identitetsleverantören tills du byter token.',
  generate: 'Skapa token',
  rotate: 'Byt token',
  revoke: 'Återkalla token',
  tokenShownTitle: 'SCIM-token',
  tokenShownBody:
    'Kopiera token till identitetsleverantören nu. Den visas bara en gång och kan inte hämtas senare.',
  rotateTitle: 'Byta token?',
  rotateBody:
    'Den nuvarande token slutar fungera direkt. Provisioneringen misslyckas tills du anger den nya token hos identitetsleverantören.',
  revokeTitle: 'Återkalla token?',
  revokeBody:
    'Provisioneringen stannar tills du skapar en ny token. Personer och grupper som redan har provisionerats ligger kvar som de är.',
  revoked: 'Token återkallad.',
}
