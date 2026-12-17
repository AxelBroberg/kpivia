// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Branding administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const brandingSv: SectionResources<'branding'> = {
  title: 'Varumärke',
  description:
    'Låt Kpivia se ut som din egen produkt: namn, logotyp, färger, typsnitt och e-posttext.',
  tileBody: 'Produktnamn, logotyp, färger, typsnitt och e-posttext.',
  identity: 'Namn och logotyp',
  productName: 'Produktnamn',
  productNameHint: 'Visas i sidhuvudet, sidtiteln och i e-post. Tomt behåller ”Kpivia”.',
  logo: 'Logotyp',
  logoHint: 'PNG, JPEG, WebP eller SVG, högst 256 KiB. Både kvadratiska och breda bilder fungerar.',
  logoNone: 'Ingen logotyp uppladdad; Kpivia-märket visas.',
  logoUpload: 'Ladda upp logotyp',
  logoReplace: 'Byt logotyp',
  logoRemove: 'Ta bort logotyp',
  logoUploaded: 'Logotypen sparades.',
  logoRemoved: 'Logotypen togs bort.',
  logoAlt: 'Nuvarande logotyp',
  appearance: 'Färger och typsnitt',
  primaryColor: 'Varumärkesfärg',
  primaryColorHint:
    'Används för knappar, länkar och fokusramar. Skrivs som #rrggbb. Tomt behåller standardfärgen.',
  primaryColorDark: 'Varumärkesfärg i mörkt tema',
  primaryColorDarkHint: 'Tomt ger en ljusare nyans av varumärkesfärgen.',
  font: 'Typsnitt',
  fontHint: 'Typsnitten kommer från enheten, så inget laddas ner från tredje part.',
  fontDefault: 'Standard (Inter)',
  fonts: {
    system: 'System',
    humanist: 'Humanistiskt',
    serif: 'Serif',
    mono: 'Monospace',
  },
  preview: 'Förhandsvisning',
  previewButton: 'Primär åtgärd',
  previewBadge: 'Märke',
  emails: 'E-post',
  emailHeader: 'Text före meddelandet',
  emailFooter: 'Text efter meddelandet',
  emailHint:
    'Ren text som läggs till i all e-post från Kpivia. Produktnamnet ersätter också ”Kpivia” i ämnesrader och texter.',
  save: 'Spara varumärke',
  working: 'Arbetar…',
  saved: 'Varumärket sparades.',
  embedTitle: 'Matcha en värdapplikation',
  embedBody:
    'Inbäddade sidor använder det här varumärket. En värdapplikation kan åsidosätta färg och typsnitt per ram med parametrarna accent och font, till exempel /embed/dashboards/<id>?accent=%230a7d5a&font=system.',
}
