// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Workspace administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const workspacesFr: SectionResources<'workspaces'> = {
  title: 'Espaces de travail',
  description:
    'Divisez cette instance en espaces de travail. Les personnes ne voient que les utilisateurs et le contenu de leur propre espace.',
  tileBody: 'Séparer des équipes ou des clients sur une même instance.',
  disabledTitle: "L'isolation des espaces de travail est désactivée",
  disabledBody:
    "Définissez KPIVIA_WORKSPACES_ENABLED=true et redémarrez pour limiter chacun à son espace de travail. D'ici là, tout se trouve dans l'espace par défaut et aucun espace ne peut être créé.",
  enabledNote:
    "L'isolation est activée. Les administrateurs disposant de l'autorisation sur les espaces voient tous les espaces ; les autres ne voient que le leur.",
  listTitle: 'Espaces de travail',
  name: 'Nom',
  slug: 'Identifiant',
  slugHint: 'Lettres minuscules, chiffres et tirets.',
  users: 'Utilisateurs',
  created: 'Créé le',
  actions: 'Actions',
  defaultBadge: 'Par défaut',
  create: 'Créer un espace de travail',
  creating: 'Création…',
  created_toast: 'Espace de travail créé.',
  delete: 'Supprimer',
  deleteLabel: "Supprimer l'espace de travail {{name}}",
  deleted: 'Espace de travail supprimé.',
  deleteHint: 'Seuls les espaces vides peuvent être supprimés.',
  moveTitle: 'Déplacer une personne',
  moveHint:
    "Ses groupes et son contenu restent en place. À sa prochaine requête, elle ne voit plus que l'espace cible.",
  user: 'Personne',
  target: 'Espace de travail',
  choose: 'Choisir…',
  move: 'Déplacer',
  moving: 'Déplacement…',
  moved: 'Personne déplacée.',
}
