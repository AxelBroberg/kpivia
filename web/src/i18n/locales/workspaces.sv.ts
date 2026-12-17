// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Workspace administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const workspacesSv: SectionResources<'workspaces'> = {
  title: 'Arbetsytor',
  description:
    'Dela upp installationen i arbetsytor. Människor ser bara användare och innehåll i sin egen arbetsyta.',
  tileBody: 'Håll team eller kunder isär på en installation.',
  disabledTitle: 'Isolering av arbetsytor är av',
  disabledBody:
    'Sätt KPIVIA_WORKSPACES_ENABLED=true och starta om för att begränsa människor till sin arbetsyta. Tills dess finns allt i standardarbetsytan och arbetsytor kan inte skapas.',
  enabledNote:
    'Isoleringen är på. Administratörer med behörigheten för arbetsytor ser alla arbetsytor, alla andra ser bara sin egen.',
  listTitle: 'Arbetsytor',
  name: 'Namn',
  slug: 'Kortnamn',
  slugHint: 'Små bokstäver, siffror och bindestreck.',
  users: 'Användare',
  created: 'Skapad',
  actions: 'Åtgärder',
  defaultBadge: 'Standard',
  create: 'Skapa arbetsyta',
  creating: 'Skapar…',
  created_toast: 'Arbetsytan skapades.',
  delete: 'Ta bort',
  deleteLabel: 'Ta bort arbetsytan {{name}}',
  deleted: 'Arbetsytan togs bort.',
  deleteHint: 'Bara tomma arbetsytor kan tas bort.',
  moveTitle: 'Flytta en person',
  moveHint:
    'Personens grupper och innehåll stannar kvar. Från nästa anrop ser personen bara målarbetsytan.',
  user: 'Person',
  target: 'Arbetsyta',
  choose: 'Välj…',
  move: 'Flytta',
  moving: 'Flyttar…',
  moved: 'Personen flyttades.',
}
