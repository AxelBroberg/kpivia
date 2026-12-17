// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SCIM provisioning administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { PartialSectionResources } from '../sections'

export const scimFr: PartialSectionResources<'scim'> = {
  title: 'Provisionnement SCIM',
  description:
    'Laissez votre fournisseur d’identité créer, mettre à jour et désactiver automatiquement les personnes et les groupes (SCIM 2.0).',
  connection: 'Connexion',
  connectionDescription:
    'Donnez au fournisseur d’identité l’URL de base et le jeton ci-dessous. Les personnes sont créées sans mot de passe et se connectent par authentification unique.',
  baseUrl: 'URL de base SCIM',
  baseUrlHint: 'Saisissez-la comme URL du locataire chez le fournisseur d’identité.',
  noBaseUrl:
    'KPIVIA_PUBLIC_URL n’est pas défini sur le serveur, l’URL de base est donc inconnue. Définissez-la avec l’adresse que les utilisateurs emploient pour joindre Kpivia ; l’URL de base SCIM est cette adresse suivie de /scim/v2.',
  enabled: 'Activer le provisionnement SCIM',
  enabledHint:
    'Désactivé par défaut. Tant qu’il est désactivé, le fournisseur d’identité est refusé, quel que soit son jeton.',
  provider: 'Fournisseur d’authentification unique',
  noProvider: 'Aucun',
  providerHint:
    'Le fournisseur auquel appartient votre annuaire SCIM. Les personnes qu’il provisionne peuvent alors se connecter par son intermédiaire, même s’il ne vérifie pas les adresses e-mail (Microsoft Entra ID ne le fait jamais). Sans cela, elles ne peuvent pas se connecter.',
  adminGroups: 'Autoriser l’ajout de personnes à des groupes aux rôles d’administration',
  adminGroupsHint:
    'Désactivé : le fournisseur d’identité ne peut placer personne dans un groupe disposant de permissions d’administration. Activez cette option uniquement si vous faites confiance à toutes les personnes qui peuvent gérer ce groupe chez le fournisseur d’identité.',
  save: 'Enregistrer les paramètres',
  saved: 'Paramètres SCIM enregistrés.',
  working: 'En cours…',
  cancel: 'Annuler',
  tokenTitle: 'Jeton',
  tokenDescription:
    'Le fournisseur d’identité envoie ce jeton avec chaque requête. Il ne fonctionne que pour SCIM, et Kpivia n’en conserve qu’une empreinte.',
  noToken: 'Aucun jeton pour l’instant. Générez-en un pour connecter le fournisseur d’identité.',
  tokenPrefix: 'Jeton',
  tokenCreated: 'Créé',
  tokenLastUsed: 'Dernière utilisation',
  tokenNeverUsed: 'Jamais',
  tokenExpires: 'Expire',
  tokenExpired: 'Expiré. Renouvelez le jeton.',
  tokenExpiresSoon: 'Expire bientôt. Renouvelez le jeton avant cette date.',
  tokenDays: 'Validité (jours)',
  tokenDaysHint:
    'S’applique lorsque vous générez ou renouvelez le jeton : de 1 à 730 jours. Une fois le jeton expiré, le fournisseur d’identité est refusé tant que vous ne l’avez pas renouvelé.',
  generate: 'Générer un jeton',
  rotate: 'Renouveler le jeton',
  revoke: 'Révoquer le jeton',
  tokenShownTitle: 'Jeton SCIM',
  tokenShownBody:
    'Copiez ce jeton dans le fournisseur d’identité maintenant. Il n’est affiché qu’une seule fois et ne pourra pas être récupéré plus tard.',
  rotateTitle: 'Renouveler le jeton ?',
  rotateBody:
    'Le jeton actuel cesse de fonctionner immédiatement. Le provisionnement échoue tant que vous n’avez pas saisi le nouveau jeton chez le fournisseur d’identité.',
  revokeTitle: 'Révoquer le jeton ?',
  revokeBody:
    'Le provisionnement s’arrête jusqu’à ce que vous génériez un nouveau jeton. Les personnes et les groupes déjà provisionnés restent tels quels.',
  revoked: 'Jeton révoqué.',
}
