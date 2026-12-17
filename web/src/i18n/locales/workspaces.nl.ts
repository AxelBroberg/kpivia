// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Workspace administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const workspacesNl: SectionResources<'workspaces'> = {
  title: 'Werkruimtes',
  description:
    'Verdeel deze instantie in werkruimtes. Mensen zien alleen de gebruikers en inhoud van hun eigen werkruimte.',
  tileBody: 'Houd teams of klanten gescheiden op één instantie.',
  disabledTitle: 'Isolatie van werkruimtes staat uit',
  disabledBody:
    'Stel KPIVIA_WORKSPACES_ENABLED=true in en start opnieuw op om mensen tot hun werkruimte te beperken. Tot die tijd staat alles in de standaardwerkruimte en kunnen er geen werkruimtes worden aangemaakt.',
  enabledNote:
    'Isolatie staat aan. Beheerders met de machtiging voor werkruimtes zien alle werkruimtes; alle anderen alleen hun eigen.',
  listTitle: 'Werkruimtes',
  name: 'Naam',
  slug: 'Korte naam',
  slugHint: 'Kleine letters, cijfers en koppeltekens.',
  users: 'Gebruikers',
  created: 'Aangemaakt',
  actions: 'Acties',
  defaultBadge: 'Standaard',
  create: 'Werkruimte aanmaken',
  creating: 'Aanmaken…',
  created_toast: 'Werkruimte aangemaakt.',
  delete: 'Verwijderen',
  deleteLabel: 'Werkruimte {{name}} verwijderen',
  deleted: 'Werkruimte verwijderd.',
  deleteHint: 'Alleen lege werkruimtes kunnen worden verwijderd.',
  moveTitle: 'Een persoon verplaatsen',
  moveHint:
    'Groepen en inhoud van de persoon blijven staan. Vanaf het volgende verzoek ziet de persoon alleen de doelwerkruimte.',
  user: 'Persoon',
  target: 'Werkruimte',
  choose: 'Kiezen…',
  move: 'Verplaatsen',
  moving: 'Verplaatsen…',
  moved: 'Persoon verplaatst.',
}
