// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SAML sign-in administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const samlSv: SectionResources<'saml'> = {
  admin: {
    title: 'SAML-inloggning (SSO)',
    description: 'Låt människor logga in med er identitetsleverantör (SAML 2.0).',
    policyLink: 'Tvingande SSO och nödkonton ställs in under Enkel inloggning (SSO).',
    spTitle: 'Kpivia som tjänsteleverantör',
    spDescription: 'Ge de här värdena till identitetsleverantören, eller ge den metadataadressen.',
    spEntityId: 'Entitets-ID (audience)',
    acsUrl: 'Assertion consumer service-URL (HTTP-POST)',
    metadataUrl: 'Metadata för tjänsteleverantören',
    metadataHint: 'Densamma för alla identitetsleverantörer. Assertions måste vara signerade.',
    noPublicUrl:
      'KPIVIA_PUBLIC_URL är inte satt på servern, så SAML-inloggning är inte tillgänglig. Ange adressen som människor använder för att nå Kpivia.',
    add: 'Lägg till SAML-leverantör',
    empty: 'Inga SAML-leverantörer än',
    emptyBody:
      'Lägg till en för att låta människor logga in med Microsoft Entra ID, ADFS, Okta, Keycloak eller en annan SAML 2.0-identitetsleverantör.',
    name: 'Namn',
    idpEntityId: 'Identitetsleverantörens entitets-ID',
    idpEntityIdHint: 'Utfärdaren i dess svar.',
    certificates: 'Signeringscertifikat',
    certSummary_one: '{{count}} certifikat, går ut {{date}}',
    certSummary_other: '{{count}} certifikat, första går ut {{date}}',
    status: 'Status',
    enabled: 'Aktiverad',
    disabled: 'Inaktiverad',
    jit: 'Skapar konton',
    actions: 'Åtgärder för {{name}}',
    edit: 'Redigera',
    delete: 'Ta bort',
    deleteTitle: 'Ta bort {{name}}?',
    deleteBody:
      'Människor kan inte längre logga in med den här leverantören. Deras konton och roller finns kvar. Det går inte att ångra.',
    deleted: '{{name}} togs bort.',
    created: '{{name}} lades till.',
    saved: '{{name}} sparades.',
    createTitle: 'Lägg till SAML-leverantör',
    editTitle: 'Redigera {{name}}',
    formDescription:
      'Registrera först Kpivia hos identitetsleverantören (se värdena på sidan). Assertions måste vara signerade med något av certifikaten nedan.',
    importTitle: 'Importera metadata',
    importHint:
      'Fyll i entitets-ID, inloggnings-URL och certifikat från identitetsleverantörens metadata. Certifikat läggs till i listan; inget sparas förrän du trycker på Spara.',
    metadataUrlInput: 'Metadata-URL',
    metadataXml: 'Eller klistra in metadata-XML',
    importUrl: 'Importera från URL',
    importXml: 'Importera XML',
    importing: 'Importerar…',
    import_ok: 'Metadatan lästes. Granska värdena och spara.',
    import_invalid_url:
      'Metadata-URL:en måste vara en https-URL (http tillåts bara för localhost).',
    import_unreachable: 'Metadatan kunde inte hämtas. Kontrollera adressen och nätverksåtkomsten.',
    import_invalid_metadata: 'Det där är inte användbar SAML-metadata för en identitetsleverantör.',
    import_no_redirect_binding:
      'Identitetsleverantören erbjuder ingen inloggningsändpunkt för HTTP-Redirect.',
    import_no_certificate: 'Metadatan innehåller inget användbart signeringscertifikat.',
    ssoUrl: 'Inloggnings-URL (HTTP-Redirect)',
    ssoUrlHint: 'Människor skickas hit för att logga in. Endast https.',
    certificatesHint:
      'Bara dessa certifikat kan signera assertions. Behåll det gamla och det nya under en nyckelrotation och ta bort det gamla efteråt. Utgångna certifikat slutar fungera.',
    noCertificates: 'Inga certifikat än.',
    certNew: 'Nytt certifikat (detaljer efter sparande)',
    certExpires: 'Går ut {{date}}',
    removeCertificate: 'Ta bort certifikatet {{name}}',
    addCertificate: 'Lägg till ett certifikat (PEM)',
    addCertificateButton: 'Lägg till certifikat',
    nameIdFormat: 'NameID-format',
    nameId_unspecified: 'Ospecificerat (använd det leverantören skickar)',
    nameId_emailAddress: 'E-postadress',
    nameId_persistent: 'Beständigt (ogenomskinlig identifierare)',
    nameIdHint: 'Tillfälliga identifierare nekas alltid: de kan inte identifiera en person.',
    enabledLabel: 'Aktiverad',
    jitLabel: 'Skapa konton vid första inloggningen',
    jitHint: 'Av: bara de som redan har ett konto kan logga in.',
    trustEmail: 'Identitetsleverantören verifierar e-postadresser',
    trustEmailHint:
      'Krävs för att länka en inloggning till ett befintligt konto via e-post. Slå på bara om användare inte kan välja sin egen adress hos leverantören.',
    trustMfa: 'Lita på identitetsleverantörens flerstegsverifiering',
    trustMfaHint: 'Av: Kpivias egen tvåstegspolicy gäller även efter SAML-inloggningen.',
    allowPrivilegedLinking: 'Tillåt länkning av administratörskonton via e-post',
    allowPrivilegedLinkingHint:
      'Av: konton med administrativa behörigheter länkas aldrig automatiskt, inte ens med betrodd adress. Slå på bara medan en administratör loggar in första gången.',
    defaultRole: 'Roll för nya konton',
    noRole: 'Ingen roll',
    attributesHint:
      'Attributnamn (Name eller FriendlyName) i assertionen. Lämna tomt för att använda NameID och vanliga namn som email, mail, displayName och groups.',
    emailAttribute: 'E-postattribut',
    nameAttribute: 'Namnattribut',
    groupsAttribute: 'Gruppattribut',
    subjectAttribute: 'Ämnesattribut',
    subjectAttributeHint: 'Identifierar personen i stället för NameID, till exempel ett objekt-ID.',
    cancel: 'Avbryt',
    save: 'Spara',
    working: 'Vänta…',
  },
}
