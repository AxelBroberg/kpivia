// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Workspace administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const workspacesDe: SectionResources<'workspaces'> = {
  title: 'Arbeitsbereiche',
  description:
    'Teilen Sie diese Instanz in Arbeitsbereiche auf. Personen sehen nur die Benutzer und Inhalte ihres eigenen Arbeitsbereichs.',
  tileBody: 'Teams oder Kunden auf einer Instanz trennen.',
  disabledTitle: 'Die Isolierung von Arbeitsbereichen ist aus',
  disabledBody:
    'Setzen Sie KPIVIA_WORKSPACES_ENABLED=true und starten Sie neu, um Personen auf ihren Arbeitsbereich zu beschränken. Bis dahin liegt alles im Standard-Arbeitsbereich, und es können keine Arbeitsbereiche angelegt werden.',
  enabledNote:
    'Die Isolierung ist an. Administratoren mit der Berechtigung für Arbeitsbereiche sehen alle Arbeitsbereiche, alle anderen nur ihren eigenen.',
  listTitle: 'Arbeitsbereiche',
  name: 'Name',
  slug: 'Kurzname',
  slugHint: 'Kleinbuchstaben, Ziffern und Bindestriche.',
  users: 'Benutzer',
  created: 'Erstellt',
  actions: 'Aktionen',
  defaultBadge: 'Standard',
  create: 'Arbeitsbereich erstellen',
  creating: 'Wird erstellt…',
  created_toast: 'Arbeitsbereich erstellt.',
  delete: 'Löschen',
  deleteLabel: 'Arbeitsbereich {{name}} löschen',
  deleted: 'Arbeitsbereich gelöscht.',
  deleteHint: 'Nur leere Arbeitsbereiche können gelöscht werden.',
  moveTitle: 'Person verschieben',
  moveHint:
    'Gruppen und Inhalte der Person bleiben, wo sie sind. Ab der nächsten Anfrage sieht die Person nur noch den Ziel-Arbeitsbereich.',
  user: 'Person',
  target: 'Arbeitsbereich',
  choose: 'Auswählen…',
  move: 'Verschieben',
  moving: 'Wird verschoben…',
  moved: 'Person verschoben.',
}
