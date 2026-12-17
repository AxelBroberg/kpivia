// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Governance administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const governanceFr: SectionResources<'governance'> = {
  title: 'Utilisation et revue des accès',
  description:
    'Voyez comment Kpivia est utilisé, repérez les contenus obsolètes et vérifiez qui a accès à quoi.',
  tileBody: 'Analyse d’utilisation, contenus obsolètes et rapport de revue des accès.',
  period: 'Période',
  periodDays_one: '{{count}} dernier jour',
  periodDays_other: '{{count}} derniers jours',
  usage: {
    title: 'Utilisation',
    activePeople: 'Personnes actives',
    activePeopleHint: '{{count}} connectées pendant la période',
    queries: 'Requêtes',
    queriesHint: '{{count}} en échec',
    queriers: 'Personnes exécutant des requêtes',
    neverSignedIn: 'Jamais connectées',
    disabled: 'Comptes désactivés',
    serviceAccounts: 'Comptes de service',
    daily: 'Requêtes par jour',
    dailyLabel: '{{day}} : {{count}} requêtes, {{failed}} en échec',
    topQueriers: 'Les plus actives',
    anonymous: 'Anonyme',
    queriesCount_one: '{{count}} requête',
    queriesCount_other: '{{count}} requêtes',
    noQueries: 'Aucune requête pendant cette période.',
  },
  stale: {
    title: 'Contenus obsolètes',
    description: 'Éléments que personne n’a modifiés depuis {{count}} jours.',
    none: 'Aucun contenu obsolète.',
    kind: 'Type',
    name: 'Nom',
    updated: 'Dernière modification',
    more: 'et {{count}} autres non affichés',
    total_one: '{{count}} élément obsolète sur {{all}}',
    total_other: '{{count}} éléments obsolètes sur {{all}}',
  },
  review: {
    title: 'Revue des accès',
    description:
      'Chaque compte avec ses rôles, groupes et autorisations. Passez-la en revue régulièrement et retirez les accès dont personne n’a besoin (ISO 27001 A.5.18).',
    download: 'Télécharger le CSV',
    inactiveAfter: 'Inactif après',
    inactiveDays_one: '{{count}} jour',
    inactiveDays_other: '{{count}} jours',
    flagged_one: '{{count}} compte demande de l’attention',
    flagged_other: '{{count}} comptes demandent de l’attention',
    allClear: 'Aucun compte ne demande d’attention.',
    account: 'Compte',
    status: 'Statut',
    lastSignIn: 'Dernière connexion',
    never: 'Jamais',
    mfa: 'Double authentification',
    roles: 'Rôles',
    groups: 'Groupes',
    grants: 'Autorisations',
    flags: 'Signalements',
    yes: 'Oui',
    no: 'Non',
    none: 'Aucun',
    viaGroup: '{{role}} (via un groupe)',
    serviceAccount: 'Compte de service',
    empty: 'Il n’y a aucun compte.',
  },
  flag: {
    never_signed_in: 'Jamais connecté',
    inactive: 'Inactif',
    no_roles: 'Aucun rôle',
    disabled_with_access: 'Désactivé, a encore accès',
    admin_without_mfa: 'Admin sans double authentification',
  },
  status: {
    active: 'Actif',
    disabled: 'Désactivé',
    invited: 'Invité',
  },
}
