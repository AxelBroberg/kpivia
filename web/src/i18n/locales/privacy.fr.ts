// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Privacy administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const privacyFr: SectionResources<'privacy'> = {
  title: 'Confidentialité (RGPD)',
  description:
    'Voyez quelles données personnelles Kpivia conserve, répondez aux demandes d’accès et d’effacement et préparez vos registres.',
  tileBody:
    'Inventaire des données personnelles, export de données, effacement, brouillons de registre des traitements et d’AIPD.',
  inventory: {
    title: 'Inventaire des données personnelles',
    description:
      'Ce que Kpivia conserve sur les personnes, pourquoi, pendant combien de temps et ce que fait l’effacement. Les bases légales sont des suggestions : vous décidez.',
    data: 'Données',
    purpose: 'Finalité',
    legalBasis: 'Base légale suggérée',
    retention: 'Conservation',
    erasure: 'À l’effacement',
    records: 'Enregistrements',
    inExport: 'Incluses dans l’export de données',
    notInExport: 'Absentes de l’export de données',
  },
  retention: {
    title: 'Paramètres de conservation en vigueur',
    description:
      'Définis par des variables d’environnement sur le serveur ; redémarrez pour les modifier.',
    name: 'Paramètre',
    value: 'Valeur',
    variable: 'Variable',
  },
  documents: {
    title: 'Registres',
    description:
      'Brouillons remplis à partir de l’inventaire. Complétez les points marqués TODO et conservez le résultat avec vos registres.',
    ropa: 'Télécharger le brouillon du registre des traitements (art. 30)',
    dpia: 'Télécharger le brouillon d’AIPD (art. 35)',
  },
  people: {
    title: 'Demandes des personnes',
    description:
      'Exportez tout ce qui est conservé sur une personne (art. 15 et 20) ou effacez-la (art. 17). Les deux sont journalisés.',
    person: 'Personne',
    choose: 'Choisir une personne',
    export: 'Exporter les données',
    erase: 'Effacer…',
    unavailable: 'Aucune personne à afficher.',
  },
  erase: {
    title: 'Effacer {{name}} ?',
    description:
      'Cela supprime le compte, les sessions, les jetons, les appartenances et l’historique des requêtes, et retire le nom, l’adresse IP et l’agent utilisateur de ses événements d’audit. Le journal d’audit reste intact et vérifiable. Le contenu qu’elle a créé est conservé. Cette action est irréversible.',
    confirm: 'Saisissez l’adresse e-mail {{email}} pour confirmer',
    submit: 'Effacer définitivement',
    cancel: 'Annuler',
    working: 'En cours…',
    done: 'Effacé. {{events}} événements d’audit pseudonymisés, {{queries}} requêtes supprimées.',
  },
  account: {
    title: 'Vos données',
    description: 'Téléchargez, dans un fichier JSON, tout ce que Kpivia conserve sur vous.',
    download: 'Télécharger mes données',
  },
}
