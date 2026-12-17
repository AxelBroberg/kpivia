// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SAML sign-in administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { PartialSectionResources } from '../sections'

export const samlFr: PartialSectionResources<'saml'> = {
  admin: {
    title: 'Authentification unique SAML',
    description:
      'Permettez aux utilisateurs de se connecter avec votre fournisseur d’identité (SAML 2.0).',
    policyLink:
      'L’application obligatoire et les comptes de secours se règlent sous Authentification unique.',
    spTitle: 'Kpivia en tant que fournisseur de services',
    spDescription:
      'Communiquez ces valeurs au fournisseur d’identité, ou donnez-lui l’adresse des métadonnées.',
    spEntityId: 'ID d’entité (audience)',
    acsUrl: 'URL du service de consommation d’assertions (HTTP-POST)',
    metadataUrl: 'Métadonnées du fournisseur de services',
    metadataHint:
      'Identiques pour tous les fournisseurs d’identité. Les assertions doivent être signées.',
    noPublicUrl:
      'KPIVIA_PUBLIC_URL n’est pas défini sur le serveur, la connexion SAML est donc indisponible. Définissez-la avec l’adresse que les utilisateurs emploient pour joindre Kpivia.',
    add: 'Ajouter un fournisseur SAML',
    empty: 'Aucun fournisseur SAML pour l’instant',
    emptyBody:
      'Ajoutez-en un pour permettre la connexion avec Microsoft Entra ID, ADFS, Okta, Keycloak ou un autre fournisseur d’identité SAML 2.0.',
    name: 'Nom',
    idpEntityId: 'ID d’entité du fournisseur d’identité',
    idpEntityIdHint: 'L’émetteur indiqué dans ses réponses.',
    certificates: 'Certificats de signature',
    certSummary_one: '{{count}} certificat, expire le {{date}}',
    certSummary_other: '{{count}} certificats, le premier expire le {{date}}',
    status: 'Statut',
    enabled: 'Activé',
    disabled: 'Désactivé',
    jit: 'Crée des comptes',
    actions: 'Actions pour {{name}}',
    edit: 'Modifier',
    delete: 'Supprimer',
    deleteTitle: 'Supprimer {{name}} ?',
    deleteBody:
      'Les utilisateurs ne pourront plus se connecter avec ce fournisseur. Leurs comptes et leurs rôles sont conservés. Cette action est irréversible.',
    deleted: '{{name}} supprimé.',
    created: '{{name}} ajouté.',
    saved: '{{name}} enregistré.',
    createTitle: 'Ajouter un fournisseur SAML',
    editTitle: 'Modifier {{name}}',
    formDescription:
      'Enregistrez d’abord Kpivia auprès du fournisseur d’identité (voir les valeurs sur cette page). Les assertions doivent être signées par l’un des certificats ci-dessous.',
    importTitle: 'Importer les métadonnées',
    importHint:
      'Renseigne l’ID d’entité, l’URL de connexion et les certificats à partir des métadonnées du fournisseur d’identité. Les certificats sont ajoutés à la liste ; rien n’est enregistré tant que vous n’avez pas cliqué sur Enregistrer.',
    metadataUrlInput: 'URL des métadonnées',
    metadataXml: 'Ou collez le XML des métadonnées',
    importUrl: 'Importer depuis l’URL',
    importXml: 'Importer le XML',
    importing: 'Importation…',
    import_ok: 'Les métadonnées ont été lues. Vérifiez les valeurs, puis enregistrez.',
    import_invalid_url:
      'L’URL des métadonnées doit être une URL https (http n’est autorisé que pour localhost).',
    import_unreachable:
      'Impossible de récupérer les métadonnées. Vérifiez l’adresse et l’accès réseau.',
    import_invalid_metadata:
      'Il ne s’agit pas de métadonnées de fournisseur d’identité SAML exploitables.',
    import_no_redirect_binding:
      'Le fournisseur d’identité ne propose aucun point de connexion HTTP-Redirect.',
    import_no_certificate:
      'Les métadonnées ne contiennent aucun certificat de signature exploitable.',
    ssoUrl: 'URL d’authentification unique (HTTP-Redirect)',
    ssoUrlHint: 'Les utilisateurs sont envoyés ici pour se connecter. https uniquement.',
    certificatesHint:
      'Seuls ces certificats peuvent signer des assertions. Lors d’une rotation de clés, conservez l’ancien et le nouveau, puis retirez l’ancien ensuite. Les certificats expirés cessent de fonctionner.',
    noCertificates: 'Aucun certificat pour l’instant.',
    certNew: 'Nouveau certificat (détails après l’enregistrement)',
    certExpires: 'Expire le {{date}}',
    removeCertificate: 'Retirer le certificat {{name}}',
    addCertificate: 'Ajouter un certificat (PEM)',
    addCertificateButton: 'Ajouter le certificat',
    nameIdFormat: 'Format du NameID',
    nameId_unspecified: 'Non spécifié (utiliser ce que le fournisseur envoie)',
    nameId_emailAddress: 'Adresse e-mail',
    nameId_persistent: 'Persistant (identifiant opaque)',
    nameIdHint:
      'Les identifiants transitoires sont toujours refusés : ils ne permettent pas d’identifier une personne.',
    enabledLabel: 'Activé',
    jitLabel: 'Créer les comptes à la première connexion',
    jitHint: 'Désactivé : seules les personnes disposant déjà d’un compte peuvent se connecter.',
    trustEmail: 'Le fournisseur d’identité vérifie les adresses e-mail',
    trustEmailHint:
      'Nécessaire pour associer une connexion à un compte existant par e-mail. Activez cette option uniquement si les utilisateurs ne peuvent pas choisir leur propre adresse chez le fournisseur.',
    trustMfa: 'Faire confiance à l’authentification multifacteur du fournisseur d’identité',
    trustMfaHint:
      'Désactivé : la politique de vérification en deux étapes de Kpivia s’applique toujours après la connexion SAML.',
    allowPrivilegedLinking: 'Autoriser l’association des comptes administrateurs par e-mail',
    allowPrivilegedLinkingHint:
      'Désactivé : les comptes disposant de permissions d’administration ne sont jamais associés automatiquement, même avec une adresse de confiance. Activez cette option uniquement pendant la première connexion d’un administrateur.',
    defaultRole: 'Rôle des nouveaux comptes',
    noRole: 'Aucun rôle',
    attributesHint:
      'Noms d’attributs (Name ou FriendlyName) dans l’assertion. Laissez vide pour utiliser le NameID et les noms courants tels que email, mail, displayName et groups.',
    emailAttribute: 'Attribut e-mail',
    nameAttribute: 'Attribut nom',
    groupsAttribute: 'Attribut groupes',
    subjectAttribute: 'Attribut sujet',
    subjectAttributeHint: 'Identifie la personne à la place du NameID, par exemple un ID d’objet.',
    cancel: 'Annuler',
    save: 'Enregistrer',
    working: 'Veuillez patienter…',
  },
}
