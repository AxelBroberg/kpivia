// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// License administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const licenseAdminFr: SectionResources<'licenseAdmin'> = {
  title: 'Licence',
  description:
    'L’édition, la validité et les postes de cette installation, et l’endroit où téléverser une clé de licence. La clé est vérifiée sur ce serveur ; rien n’est envoyé.',
  tileBody: 'Consultez l’édition, la validité et les postes, et téléversez une clé de licence.',
  edition: 'Édition',
  editionBody: 'Ce pour quoi cette installation est sous licence.',
  plan: 'Édition',
  plans: {
    community: 'Community',
    business: 'Business',
    enterprise: 'Enterprise',
  },
  statusLabel: 'État',
  statuses: {
    community: 'Community, aucune clé de licence',
    active: 'Active',
    grace: 'Expirée, en période de grâce',
    expired: 'Expirée',
    not_yet_valid: 'Pas encore valide',
    invalid: 'Clé non valide',
  },
  company: 'Licence accordée à',
  licenseId: 'Identifiant de licence',
  expires: 'Expire le',
  graceEnds: 'Fin des fonctions payantes',
  instanceId: 'Identifiant d’instance',
  instanceIdHint:
    'Indiquez cet identifiant quand vous demandez une licence liée à cette installation.',
  copy: 'Copier l’identifiant d’instance',
  copied: 'Identifiant d’instance copié',
  source: 'Clé définie par',
  sources: {
    none: 'Aucune clé',
    environment: 'L’environnement du serveur',
    uploaded: 'Téléversée ici',
  },
  none: 'Aucune',
  graceNotice:
    'Cette licence a expiré. Les fonctions payantes cessent de fonctionner le {{date}} ; renouvelez la clé avant. Vos données et toutes les fonctions Community ne sont pas affectées.',
  expiredNotice:
    'Cette licence a expiré et sa période de grâce est terminée. Les fonctions payantes sont désactivées. Vos données et toutes les fonctions Community ne sont pas affectées.',
  notYetValidNotice:
    'Cette licence n’est pas encore valide. Vérifiez la date du serveur ou demandez à l’émetteur de la clé.',
  invalidNotice:
    'La clé de licence de ce serveur n’a pas pu être vérifiée ({{reason}}). L’installation fonctionne en Community.',
  reasons: {
    malformed: 'ce n’est pas une clé de licence',
    unknown_key: 'elle a été signée avec une clé à laquelle cette version ne fait pas confiance',
    bad_signature: 'la signature ne correspond pas',
    invalid_claims: 'son contenu n’est pas valide',
    other_instance: 'elle a été émise pour une autre installation',
  },
  seatsTitle: 'Postes',
  seatsBody:
    'Personnes actives ces {{days}} derniers jours. Dépasser les postes est toléré pendant 14 jours ; ensuite, seules les nouvelles personnes ne peuvent plus être activées. Personne ayant déjà accès n’est jamais bloqué.',
  named: 'Utilisateurs complets',
  viewers: 'Lecteurs',
  usage: '{{used}} sur {{limit}}',
  usageUnlimited: '{{used}}, sans limite',
  overNotice:
    'Vous dépassez les postes de votre licence. Jusqu’au {{date}}, rien ne change ; ensuite, aucune nouvelle personne ne pourra être activée.',
  blockingNotice:
    'Vous dépassez les postes de votre licence et le délai de grâce est écoulé : aucune nouvelle personne ne peut être activée. Les utilisateurs existants ne sont pas concernés.',
  atLimitNotice: 'Tous les postes de votre licence sont utilisés.',
  noSeats: 'Il n’y a pas de clé de licence, donc aucun poste n’est compté.',
  reportTitle: 'Rapport d’utilisation',
  reportBody:
    'Un rapport signé du nombre de postes pour une facturation à l’usage. Il ne contient ni noms ni adresses e-mail. Ne l’envoyez au fournisseur que si vous le décidez ; Kpivia ne l’envoie jamais.',
  download: 'Télécharger le rapport',
  keyTitle: 'Clé de licence',
  keyBody:
    'Collez une clé de licence pour l’activer aussitôt, sans redémarrage. Elle est vérifiée sur ce serveur et stockée chiffrée.',
  keyLabel: 'Clé de licence',
  keyHint: 'Commence par eyJ et comporte trois parties séparées par des points.',
  activate: 'Activer la clé',
  replace: 'Remplacer la clé',
  activated: 'Clé de licence activée.',
  remove: 'Supprimer la clé',
  removeConfirm:
    'Supprimer la clé téléversée ? Les fonctions payantes seront désactivées. Vos données et toutes les fonctions Community ne sont pas affectées.',
  removeYes: 'Supprimer la clé',
  removeNo: 'Annuler',
  removed: 'Clé de licence supprimée.',
  managedByEnvironment:
    'La clé est définie par l’environnement du serveur (KPIVIA_LICENSE_KEY ou KPIVIA_LICENSE_FILE). Modifiez-la là et redémarrez le serveur.',
}
