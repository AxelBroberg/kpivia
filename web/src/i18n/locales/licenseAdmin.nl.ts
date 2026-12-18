// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// License administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const licenseAdminNl: SectionResources<'licenseAdmin'> = {
  title: 'Licentie',
  description:
    'De editie, geldigheid en plaatsen van deze installatie, en waar u een licentiesleutel uploadt. De sleutel wordt op deze server gecontroleerd; er wordt niets verstuurd.',
  tileBody: 'Bekijk editie, geldigheid en plaatsen en upload een licentiesleutel.',
  edition: 'Editie',
  editionBody: 'Waarvoor deze installatie in licentie is gegeven.',
  plan: 'Editie',
  plans: {
    community: 'Community',
    business: 'Business',
    enterprise: 'Enterprise',
  },
  statusLabel: 'Status',
  statuses: {
    community: 'Community, geen licentiesleutel',
    active: 'Actief',
    grace: 'Verlopen, in coulanceperiode',
    expired: 'Verlopen',
    not_yet_valid: 'Nog niet geldig',
    invalid: 'Sleutel ongeldig',
  },
  company: 'Gelicentieerd aan',
  licenseId: 'Licentie-id',
  expires: 'Verloopt',
  graceEnds: 'Betaalde functies stoppen',
  instanceId: 'Instantie-id',
  instanceIdHint:
    'Geef dit id door wanneer u een licentie aanvraagt die aan deze installatie is gebonden.',
  copy: 'Instantie-id kopiëren',
  copied: 'Instantie-id gekopieerd',
  source: 'Sleutel ingesteld door',
  sources: {
    none: 'Geen sleutel',
    environment: 'De serveromgeving',
    uploaded: 'Hier geüpload',
  },
  none: 'Geen',
  graceNotice:
    'Deze licentie is verlopen. Betaalde functies stoppen op {{date}}; vernieuw de sleutel vóór die tijd. Uw gegevens en alle Community-functies worden niet getroffen.',
  expiredNotice:
    'Deze licentie is verlopen en de coulanceperiode is voorbij. Betaalde functies zijn uit. Uw gegevens en alle Community-functies worden niet getroffen.',
  notYetValidNotice:
    'Deze licentie is nog niet geldig. Controleer de serverdatum of vraag de uitgever van de sleutel.',
  invalidNotice:
    'De licentiesleutel op deze server kon niet worden gecontroleerd ({{reason}}). De installatie draait als Community.',
  reasons: {
    malformed: 'het is geen licentiesleutel',
    unknown_key: 'hij is ondertekend met een sleutel die deze versie niet vertrouwt',
    bad_signature: 'de handtekening klopt niet',
    invalid_claims: 'de inhoud is ongeldig',
    other_instance: 'hij is uitgegeven voor een andere installatie',
  },
  seatsTitle: 'Plaatsen',
  seatsBody:
    'Mensen die de afgelopen {{days}} dagen actief waren. De plaatsen mogen 14 dagen worden overschreden; daarna kunnen alleen nieuwe mensen niet meer worden geactiveerd. Wie al toegang heeft, wordt nooit buitengesloten.',
  named: 'Volledige gebruikers',
  viewers: 'Kijkers',
  usage: '{{used}} van {{limit}}',
  usageUnlimited: '{{used}}, geen limiet',
  overNotice:
    'U hebt meer gebruikers dan uw licentie dekt. Tot {{date}} verandert er niets; daarna kunnen geen nieuwe mensen meer worden geactiveerd.',
  blockingNotice:
    'U hebt meer gebruikers dan uw licentie dekt en de coulanceperiode is voorbij, dus er kunnen geen nieuwe mensen worden geactiveerd. Bestaande gebruikers worden niet getroffen.',
  atLimitNotice: 'Alle plaatsen van uw licentie zijn in gebruik.',
  noSeats: 'Er is geen licentiesleutel, dus er worden geen plaatsen geteld.',
  reportTitle: 'Gebruiksrapport',
  reportBody:
    'Een ondertekend rapport van het aantal plaatsen voor gebruiksgebaseerde facturering. Het bevat geen namen of e-mailadressen. Stuur het alleen naar de leverancier als u dat zelf kiest; Kpivia verstuurt het nooit.',
  download: 'Rapport downloaden',
  keyTitle: 'Licentiesleutel',
  keyBody:
    'Plak een licentiesleutel om die direct te activeren, zonder herstart. Hij wordt op deze server gecontroleerd en versleuteld opgeslagen.',
  keyLabel: 'Licentiesleutel',
  keyHint: 'Begint met eyJ en bestaat uit drie delen gescheiden door punten.',
  activate: 'Sleutel activeren',
  replace: 'Sleutel vervangen',
  activated: 'Licentiesleutel geactiveerd.',
  remove: 'Sleutel verwijderen',
  removeConfirm:
    'De geüploade sleutel verwijderen? Betaalde functies gaan uit. Uw gegevens en alle Community-functies worden niet getroffen.',
  removeYes: 'Sleutel verwijderen',
  removeNo: 'Annuleren',
  removed: 'Licentiesleutel verwijderd.',
  managedByEnvironment:
    'De sleutel wordt ingesteld door de serveromgeving (KPIVIA_LICENSE_KEY of KPIVIA_LICENSE_FILE). Wijzig hem daar en herstart de server.',
}
