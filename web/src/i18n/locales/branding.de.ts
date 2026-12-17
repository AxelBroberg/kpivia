// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Branding administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const brandingDe: SectionResources<'branding'> = {
  title: 'Markenauftritt',
  description:
    'Lassen Sie Kpivia wie Ihr eigenes Produkt aussehen: Name, Logo, Farben, Schrift und E-Mail-Text.',
  tileBody: 'Produktname, Logo, Farben, Schrift und E-Mail-Text.',
  identity: 'Name und Logo',
  productName: 'Produktname',
  productNameHint:
    'Wird in der Kopfzeile, im Seitentitel und in E-Mails angezeigt. Leer behält „Kpivia“.',
  logo: 'Logo',
  logoHint:
    'PNG, JPEG, WebP oder SVG, bis zu 256 KiB. Quadratische und breite Bilder funktionieren beide.',
  logoNone: 'Kein Logo hochgeladen; das Kpivia-Zeichen wird angezeigt.',
  logoUpload: 'Logo hochladen',
  logoReplace: 'Logo ersetzen',
  logoRemove: 'Logo entfernen',
  logoUploaded: 'Logo gespeichert.',
  logoRemoved: 'Logo entfernt.',
  logoAlt: 'Aktuelles Logo',
  appearance: 'Farben und Schrift',
  primaryColor: 'Markenfarbe',
  primaryColorHint:
    'Für Schaltflächen, Links und Fokusrahmen. Geschrieben als #rrggbb. Leer behält den Standard.',
  primaryColorDark: 'Markenfarbe im dunklen Design',
  primaryColorDarkHint: 'Leer leitet einen helleren Ton aus der Markenfarbe ab.',
  font: 'Schrift',
  fontHint: 'Schriften stammen vom Gerät, es wird also nichts von Dritten heruntergeladen.',
  fontDefault: 'Standard (Inter)',
  fonts: {
    system: 'System',
    humanist: 'Humanistisch',
    serif: 'Serif',
    mono: 'Monospace',
  },
  preview: 'Vorschau',
  previewButton: 'Primäre Aktion',
  previewBadge: 'Badge',
  emails: 'E-Mails',
  emailHeader: 'Text vor der Nachricht',
  emailFooter: 'Text nach der Nachricht',
  emailHint:
    'Reiner Text, der jeder von Kpivia gesendeten E-Mail hinzugefügt wird. Der Produktname ersetzt außerdem „Kpivia“ in Betreffs und Texten.',
  save: 'Markenauftritt speichern',
  working: 'Wird bearbeitet…',
  saved: 'Markenauftritt gespeichert.',
  embedTitle: 'Anpassung an eine Host-Anwendung',
  embedBody:
    'Eingebettete Seiten verwenden diesen Markenauftritt. Eine Host-Anwendung kann Farbe und Schrift pro Frame mit den Parametern accent und font überschreiben, zum Beispiel /embed/dashboards/<id>?accent=%230a7d5a&font=system.',
}
