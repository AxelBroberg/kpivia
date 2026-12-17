// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Branding administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

export const brandingEn = {
  title: 'Branding',
  description: 'Make Kpivia look like your own product: name, logo, colours, font and email text.',
  tileBody: 'Product name, logo, colours, font and email text.',
  identity: 'Name and logo',
  productName: 'Product name',
  productNameHint: 'Shown in the header, the page title and emails. Empty keeps “Kpivia”.',
  logo: 'Logo',
  logoHint: 'PNG, JPEG, WebP or SVG, up to 256 KiB. Square or wide images both work.',
  logoNone: 'No logo uploaded; the Kpivia mark is shown.',
  logoUpload: 'Upload logo',
  logoReplace: 'Replace logo',
  logoRemove: 'Remove logo',
  logoUploaded: 'Logo saved.',
  logoRemoved: 'Logo removed.',
  logoAlt: 'Current logo',
  appearance: 'Colours and font',
  primaryColor: 'Brand colour',
  primaryColorHint:
    'Used for buttons, links and focus rings. Written as #rrggbb. Empty keeps the default.',
  primaryColorDark: 'Brand colour in the dark theme',
  primaryColorDarkHint: 'Empty derives a lighter shade from the brand colour.',
  font: 'Font',
  fontHint: 'Fonts come from the device, so nothing is downloaded from third parties.',
  fontDefault: 'Default (Inter)',
  fonts: {
    system: 'System',
    humanist: 'Humanist',
    serif: 'Serif',
    mono: 'Monospace',
  },
  preview: 'Preview',
  previewButton: 'Primary action',
  previewBadge: 'Badge',
  emails: 'Emails',
  emailHeader: 'Text before the message',
  emailFooter: 'Text after the message',
  emailHint:
    'Plain text added to every email Kpivia sends. The product name also replaces “Kpivia” in subjects and bodies.',
  save: 'Save branding',
  working: 'Working…',
  saved: 'Branding saved.',
  embedTitle: 'Matching a host application',
  embedBody:
    'Embedded pages use this branding. A host application can override the colour and font per frame with the accent and font parameters, for example /embed/dashboards/<id>?accent=%230a7d5a&font=system.',
}
