// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Branding administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const brandingNl: SectionResources<'branding'> = {
  title: 'Huisstijl',
  description:
    'Laat Kpivia eruitzien als uw eigen product: naam, logo, kleuren, lettertype en e-mailtekst.',
  tileBody: 'Productnaam, logo, kleuren, lettertype en e-mailtekst.',
  identity: 'Naam en logo',
  productName: 'Productnaam',
  productNameHint: 'Getoond in de kop, de paginatitel en e-mails. Leeg behoudt „Kpivia”.',
  logo: 'Logo',
  logoHint: 'PNG, JPEG, WebP of SVG, tot 256 KiB. Vierkante en brede afbeeldingen werken allebei.',
  logoNone: 'Geen logo geüpload; het Kpivia-merkteken wordt getoond.',
  logoUpload: 'Logo uploaden',
  logoReplace: 'Logo vervangen',
  logoRemove: 'Logo verwijderen',
  logoUploaded: 'Logo opgeslagen.',
  logoRemoved: 'Logo verwijderd.',
  logoAlt: 'Huidig logo',
  appearance: 'Kleuren en lettertype',
  primaryColor: 'Merkkleur',
  primaryColorHint:
    'Gebruikt voor knoppen, links en focusranden. Geschreven als #rrggbb. Leeg behoudt de standaard.',
  primaryColorDark: 'Merkkleur in het donkere thema',
  primaryColorDarkHint: 'Leeg leidt een lichtere tint af van de merkkleur.',
  font: 'Lettertype',
  fontHint: 'Lettertypen komen van het apparaat, dus er wordt niets bij derden gedownload.',
  fontDefault: 'Standaard (Inter)',
  fonts: {
    system: 'Systeem',
    humanist: 'Humanistisch',
    serif: 'Serif',
    mono: 'Monospace',
  },
  preview: 'Voorbeeld',
  previewButton: 'Primaire actie',
  previewBadge: 'Badge',
  emails: 'E-mails',
  emailHeader: 'Tekst vóór het bericht',
  emailFooter: 'Tekst na het bericht',
  emailHint:
    'Platte tekst die aan elke door Kpivia verstuurde e-mail wordt toegevoegd. De productnaam vervangt ook „Kpivia” in onderwerpen en berichten.',
  save: 'Huisstijl opslaan',
  working: 'Bezig…',
  saved: 'Huisstijl opgeslagen.',
  embedTitle: 'Aansluiten op een hosttoepassing',
  embedBody:
    'Ingesloten pagina’s gebruiken deze huisstijl. Een hosttoepassing kan kleur en lettertype per frame overschrijven met de parameters accent en font, bijvoorbeeld /embed/dashboards/<id>?accent=%230a7d5a&font=system.',
}
