// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// License administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const licenseAdminSv: SectionResources<'licenseAdmin'> = {
  title: 'Licens',
  description:
    'Utgåva, giltighet och platser för den här installationen, och var du laddar upp en licensnyckel. Nyckeln verifieras på den här servern; ingenting skickas någonstans.',
  tileBody: 'Se utgåva, giltighet och platser, och ladda upp en licensnyckel.',
  edition: 'Utgåva',
  editionBody: 'Vad den här installationen har licens för.',
  plan: 'Utgåva',
  plans: {
    community: 'Community',
    business: 'Business',
    enterprise: 'Enterprise',
  },
  statusLabel: 'Status',
  statuses: {
    community: 'Community, ingen licensnyckel',
    active: 'Aktiv',
    grace: 'Utgången, i respitperiod',
    expired: 'Utgången',
    not_yet_valid: 'Gäller inte ännu',
    invalid: 'Ogiltig nyckel',
  },
  company: 'Licensierad till',
  licenseId: 'Licens-id',
  expires: 'Går ut',
  graceEnds: 'Betalfunktioner stängs av',
  instanceId: 'Instans-id',
  instanceIdHint:
    'Ange det här id:t när du ber om en licens som är bunden till den här installationen.',
  copy: 'Kopiera instans-id',
  copied: 'Instans-id kopierat',
  source: 'Nyckeln anges av',
  sources: {
    none: 'Ingen nyckel',
    environment: 'Serverns miljö',
    uploaded: 'Uppladdad här',
  },
  none: 'Ingen',
  graceNotice:
    'Licensen har gått ut. Betalfunktionerna slutar fungera {{date}}; förnya nyckeln före dess. Dina data och alla Community-funktioner påverkas inte.',
  expiredNotice:
    'Licensen har gått ut och respitperioden är slut. Betalfunktionerna är avstängda. Dina data och alla Community-funktioner påverkas inte.',
  notYetValidNotice:
    'Licensen gäller inte ännu. Kontrollera serverns datum eller fråga den som utfärdade nyckeln.',
  invalidNotice:
    'Licensnyckeln på den här servern kunde inte verifieras ({{reason}}). Installationen körs som Community.',
  reasons: {
    malformed: 'det är ingen licensnyckel',
    unknown_key: 'den är signerad med en nyckel som den här versionen inte litar på',
    bad_signature: 'signaturen stämmer inte',
    invalid_claims: 'innehållet är ogiltigt',
    other_instance: 'den utfärdades för en annan installation',
  },
  seatsTitle: 'Platser',
  seatsBody:
    'Personer som var aktiva de senaste {{days}} dagarna. Det är tillåtet att överskrida platserna i 14 dagar; därefter kan bara nya personer inte aktiveras. Ingen som redan har åtkomst spärras någonsin.',
  named: 'Fullständiga användare',
  viewers: 'Läsare',
  usage: '{{used}} av {{limit}}',
  usageUnlimited: '{{used}}, ingen gräns',
  overNotice:
    'Ni har fler användare än licensen omfattar. Fram till {{date}} ändras ingenting; därefter kan inga nya personer aktiveras.',
  blockingNotice:
    'Ni har fler användare än licensen omfattar och karenstiden har gått ut, så inga nya personer kan aktiveras. Befintliga användare påverkas inte.',
  atLimitNotice: 'Alla platser i licensen används.',
  noSeats: 'Det finns ingen licensnyckel, så inga platser mäts.',
  reportTitle: 'Användningsrapport',
  reportBody:
    'En signerad rapport över antalet platser för användningsbaserad fakturering. Den innehåller inga namn eller e-postadresser. Skicka den till leverantören bara om du själv väljer det; Kpivia skickar den aldrig.',
  download: 'Ladda ner rapport',
  keyTitle: 'Licensnyckel',
  keyBody:
    'Klistra in en licensnyckel för att aktivera den direkt, utan omstart. Den verifieras på den här servern och lagras krypterad.',
  keyLabel: 'Licensnyckel',
  keyHint: 'Börjar med eyJ och har tre delar åtskilda av punkter.',
  activate: 'Aktivera nyckel',
  replace: 'Byt nyckel',
  activated: 'Licensnyckeln är aktiverad.',
  remove: 'Ta bort nyckel',
  removeConfirm:
    'Ta bort den uppladdade nyckeln? Betalfunktionerna stängs av. Dina data och alla Community-funktioner påverkas inte.',
  removeYes: 'Ta bort nyckel',
  removeNo: 'Avbryt',
  removed: 'Licensnyckeln är borttagen.',
  managedByEnvironment:
    'Nyckeln anges av serverns miljö (KPIVIA_LICENSE_KEY eller KPIVIA_LICENSE_FILE). Ändra den där och starta om servern.',
}
