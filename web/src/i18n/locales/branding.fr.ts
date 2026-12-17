// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Branding administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const brandingFr: SectionResources<'branding'> = {
  title: 'Image de marque',
  description:
    'Donnez à Kpivia l’apparence de votre propre produit : nom, logo, couleurs, police et texte des e-mails.',
  tileBody: 'Nom du produit, logo, couleurs, police et texte des e-mails.',
  identity: 'Nom et logo',
  productName: 'Nom du produit',
  productNameHint:
    'Affiché dans l’en-tête, le titre de la page et les e-mails. Vide, « Kpivia » est conservé.',
  logo: 'Logo',
  logoHint: 'PNG, JPEG, WebP ou SVG, jusqu’à 256 Kio. Les images carrées comme larges conviennent.',
  logoNone: 'Aucun logo téléversé ; le symbole Kpivia est affiché.',
  logoUpload: 'Téléverser le logo',
  logoReplace: 'Remplacer le logo',
  logoRemove: 'Supprimer le logo',
  logoUploaded: 'Logo enregistré.',
  logoRemoved: 'Logo supprimé.',
  logoAlt: 'Logo actuel',
  appearance: 'Couleurs et police',
  primaryColor: 'Couleur de marque',
  primaryColorHint:
    'Utilisée pour les boutons, les liens et les contours de focus. Écrite sous la forme #rrggbb. Vide, la valeur par défaut est conservée.',
  primaryColorDark: 'Couleur de marque en thème sombre',
  primaryColorDarkHint: 'Vide, une teinte plus claire est dérivée de la couleur de marque.',
  font: 'Police',
  fontHint: 'Les polices viennent de l’appareil : rien n’est téléchargé auprès de tiers.',
  fontDefault: 'Par défaut (Inter)',
  fonts: {
    system: 'Système',
    humanist: 'Humaniste',
    serif: 'Serif',
    mono: 'Monospace',
  },
  preview: 'Aperçu',
  previewButton: 'Action principale',
  previewBadge: 'Badge',
  emails: 'E-mails',
  emailHeader: 'Texte avant le message',
  emailFooter: 'Texte après le message',
  emailHint:
    'Texte brut ajouté à chaque e-mail envoyé par Kpivia. Le nom du produit remplace aussi « Kpivia » dans les objets et les corps de message.',
  save: 'Enregistrer l’image de marque',
  working: 'En cours…',
  saved: 'Image de marque enregistrée.',
  embedTitle: 'S’accorder à une application hôte',
  embedBody:
    'Les pages intégrées utilisent cette image de marque. Une application hôte peut remplacer la couleur et la police pour chaque cadre avec les paramètres accent et font, par exemple /embed/dashboards/<id>?accent=%230a7d5a&font=system.',
}
