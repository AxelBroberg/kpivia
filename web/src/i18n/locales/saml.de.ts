// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SAML sign-in administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { PartialSectionResources } from '../sections'

export const samlDe: PartialSectionResources<'saml'> = {
  admin: {
    title: 'SAML Single Sign-on',
    description: 'Lassen Sie Benutzer sich mit Ihrem Identitätsanbieter anmelden (SAML 2.0).',
    policyLink: 'Erzwingung und Notfallkonten (Break-Glass) legen Sie unter Single Sign-on fest.',
    spTitle: 'Kpivia als Service Provider',
    spDescription:
      'Geben Sie diese Werte an den Identitätsanbieter weiter oder nennen Sie ihm die Metadaten-Adresse.',
    spEntityId: 'Entitäts-ID (Audience)',
    acsUrl: 'Assertion-Consumer-Service-URL (HTTP-POST)',
    metadataUrl: 'Service-Provider-Metadaten',
    metadataHint: 'Für alle Identitätsanbieter gleich. Assertions müssen signiert sein.',
    noPublicUrl:
      'KPIVIA_PUBLIC_URL ist auf dem Server nicht gesetzt, daher ist die SAML-Anmeldung nicht verfügbar. Setzen Sie sie auf die Adresse, unter der Benutzer Kpivia erreichen.',
    add: 'SAML-Anbieter hinzufügen',
    empty: 'Noch keine SAML-Anbieter',
    emptyBody:
      'Fügen Sie einen hinzu, damit sich Benutzer mit Microsoft Entra ID, ADFS, Okta, Keycloak oder einem anderen SAML-2.0-Identitätsanbieter anmelden können.',
    name: 'Name',
    idpEntityId: 'Entitäts-ID des Identitätsanbieters',
    idpEntityIdHint: 'Der Aussteller (Issuer) in seinen Antworten.',
    certificates: 'Signaturzertifikate',
    certSummary_one: '{{count}} Zertifikat, läuft am {{date}} ab',
    certSummary_other: '{{count}} Zertifikate, das erste läuft am {{date}} ab',
    status: 'Status',
    enabled: 'Aktiviert',
    disabled: 'Deaktiviert',
    jit: 'Erstellt Konten',
    actions: 'Aktionen für {{name}}',
    edit: 'Bearbeiten',
    delete: 'Löschen',
    deleteTitle: '{{name}} löschen?',
    deleteBody:
      'Benutzer können sich mit diesem Anbieter nicht mehr anmelden. Ihre Konten und Rollen bleiben bestehen. Das kann nicht rückgängig gemacht werden.',
    deleted: '{{name}} gelöscht.',
    created: '{{name}} hinzugefügt.',
    saved: '{{name}} gespeichert.',
    createTitle: 'SAML-Anbieter hinzufügen',
    editTitle: '{{name}} bearbeiten',
    formDescription:
      'Registrieren Sie Kpivia zuerst beim Identitätsanbieter (siehe die Werte auf dieser Seite). Assertions müssen mit einem der unten aufgeführten Zertifikate signiert sein.',
    importTitle: 'Metadaten importieren',
    importHint:
      'Übernehmen Sie Entitäts-ID, Anmelde-URL und Zertifikate aus den Metadaten des Identitätsanbieters. Zertifikate werden der Liste hinzugefügt; erst mit Speichern wird etwas gesichert.',
    metadataUrlInput: 'Metadaten-URL',
    metadataXml: 'Oder die Metadaten-XML einfügen',
    importUrl: 'Von URL importieren',
    importXml: 'XML importieren',
    importing: 'Import läuft…',
    import_ok: 'Die Metadaten wurden gelesen. Prüfen Sie die Werte und speichern Sie.',
    import_invalid_url:
      'Die Metadaten-URL muss eine https-URL sein (http ist nur für localhost erlaubt).',
    import_unreachable:
      'Die Metadaten konnten nicht abgerufen werden. Prüfen Sie die Adresse und den Netzwerkzugriff.',
    import_invalid_metadata:
      'Das sind keine verwendbaren SAML-Metadaten eines Identitätsanbieters.',
    import_no_redirect_binding:
      'Der Identitätsanbieter bietet keinen Anmelde-Endpunkt mit HTTP-Redirect.',
    import_no_certificate: 'Die Metadaten enthalten kein verwendbares Signaturzertifikat.',
    ssoUrl: 'Single-Sign-on-URL (HTTP-Redirect)',
    ssoUrlHint: 'Benutzer werden zur Anmeldung hierher geleitet. Nur https.',
    certificatesHint:
      'Nur diese Zertifikate dürfen Assertions signieren. Behalten Sie bei einem Schlüsselwechsel das alte und das neue Zertifikat und entfernen Sie das alte anschließend. Abgelaufene Zertifikate funktionieren nicht mehr.',
    noCertificates: 'Noch keine Zertifikate.',
    certNew: 'Neues Zertifikat (Details nach dem Speichern)',
    certExpires: 'Läuft am {{date}} ab',
    removeCertificate: 'Zertifikat {{name}} entfernen',
    addCertificate: 'Zertifikat hinzufügen (PEM)',
    addCertificateButton: 'Zertifikat hinzufügen',
    nameIdFormat: 'NameID-Format',
    nameId_unspecified: 'Nicht angegeben (verwendet, was der Anbieter sendet)',
    nameId_emailAddress: 'E-Mail-Adresse',
    nameId_persistent: 'Persistent (undurchsichtige Kennung)',
    nameIdHint:
      'Transiente Kennungen werden stets abgelehnt: Sie können keine Person identifizieren.',
    enabledLabel: 'Aktiviert',
    jitLabel: 'Konten bei der ersten Anmeldung erstellen',
    jitHint: 'Aus: Nur Benutzer, die bereits ein Konto haben, können sich anmelden.',
    trustEmail: 'Der Identitätsanbieter verifiziert E-Mail-Adressen',
    trustEmailHint:
      'Erforderlich, um eine Anmeldung per E-Mail mit einem bestehenden Konto zu verknüpfen. Aktivieren Sie dies nur, wenn Benutzer ihre Adresse beim Anbieter nicht selbst wählen können.',
    trustMfa: 'Der Multi-Faktor-Authentifizierung des Identitätsanbieters vertrauen',
    trustMfaHint:
      'Aus: Die eigene Zwei-Schritt-Richtlinie von Kpivia gilt nach der SAML-Anmeldung weiterhin.',
    allowPrivilegedLinking: 'Verknüpfung von Administratorkonten per E-Mail erlauben',
    allowPrivilegedLinkingHint:
      'Aus: Konten mit administrativen Berechtigungen werden nie automatisch verknüpft, auch nicht mit einer vertrauenswürdigen Adresse. Aktivieren Sie dies nur, solange sich ein Administrator zum ersten Mal anmeldet.',
    defaultRole: 'Rolle für neue Konten',
    noRole: 'Keine Rolle',
    attributesHint:
      'Attributnamen (Name oder FriendlyName) in der Assertion. Leer lassen, um die NameID und gängige Namen wie email, mail, displayName und groups zu verwenden.',
    emailAttribute: 'E-Mail-Attribut',
    nameAttribute: 'Namensattribut',
    groupsAttribute: 'Gruppenattribut',
    subjectAttribute: 'Subject-Attribut',
    subjectAttributeHint:
      'Identifiziert die Person anstelle der NameID, zum Beispiel eine Objekt-ID.',
    cancel: 'Abbrechen',
    save: 'Speichern',
    working: 'Bitte warten…',
  },
}
