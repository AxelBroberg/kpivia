// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// SAML sign-in administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { PartialSectionResources } from '../sections'

export const samlNl: PartialSectionResources<'saml'> = {
  admin: {
    title: 'SAML single sign-on',
    description: 'Laat mensen zich aanmelden met uw identiteitsprovider (SAML 2.0).',
    policyLink: 'Afdwingen en noodtoegangsaccounts stelt u in onder Single sign-on.',
    spTitle: 'Kpivia als serviceprovider',
    spDescription: 'Geef deze waarden aan de identiteitsprovider, of geef het metadata-adres door.',
    spEntityId: 'Entiteits-ID (audience)',
    acsUrl: 'URL van de assertion consumer service (HTTP-POST)',
    metadataUrl: 'Metadata van de serviceprovider',
    metadataHint: 'Hetzelfde voor elke identiteitsprovider. Assertions moeten zijn ondertekend.',
    noPublicUrl:
      'KPIVIA_PUBLIC_URL is niet ingesteld op de server, dus aanmelden via SAML is niet beschikbaar. Stel dit in op het adres waarmee mensen Kpivia bereiken.',
    add: 'SAML-provider toevoegen',
    empty: 'Nog geen SAML-providers',
    emptyBody:
      'Voeg er een toe zodat mensen zich kunnen aanmelden met Microsoft Entra ID, ADFS, Okta, Keycloak of een andere SAML 2.0-identiteitsprovider.',
    name: 'Naam',
    idpEntityId: 'Entiteits-ID van de identiteitsprovider',
    idpEntityIdHint: 'De uitgever in de antwoorden.',
    certificates: 'Ondertekeningscertificaten',
    certSummary_one: '{{count}} certificaat, verloopt op {{date}}',
    certSummary_other: '{{count}} certificaten, het eerste verloopt op {{date}}',
    status: 'Status',
    enabled: 'Ingeschakeld',
    disabled: 'Uitgeschakeld',
    jit: 'Maakt accounts aan',
    actions: 'Acties voor {{name}}',
    edit: 'Bewerken',
    delete: 'Verwijderen',
    deleteTitle: '{{name}} verwijderen?',
    deleteBody:
      'Mensen kunnen zich niet meer aanmelden met deze provider. Hun accounts en rollen blijven bestaan. Dit kan niet ongedaan worden gemaakt.',
    deleted: '{{name}} verwijderd.',
    created: '{{name}} toegevoegd.',
    saved: '{{name}} opgeslagen.',
    createTitle: 'SAML-provider toevoegen',
    editTitle: '{{name}} bewerken',
    formDescription:
      'Registreer Kpivia eerst bij de identiteitsprovider (zie de waarden op deze pagina). Assertions moeten zijn ondertekend met een van de certificaten hieronder.',
    importTitle: 'Metadata importeren',
    importHint:
      'Vul het entiteits-ID, de aanmeld-URL en de certificaten in vanuit de metadata van de identiteitsprovider. Certificaten worden aan de lijst toegevoegd; er wordt niets opgeslagen totdat u op Opslaan drukt.',
    metadataUrlInput: 'Metadata-URL',
    metadataXml: 'Of plak de metadata-XML',
    importUrl: 'Importeren vanaf URL',
    importXml: 'XML importeren',
    importing: 'Importeren…',
    import_ok: 'De metadata is gelezen. Controleer de waarden en sla op.',
    import_invalid_url:
      'De metadata-URL moet een https-URL zijn (http is alleen toegestaan voor localhost).',
    import_unreachable:
      'De metadata kon niet worden opgehaald. Controleer het adres en de netwerktoegang.',
    import_invalid_metadata: 'Dit is geen bruikbare metadata van een SAML-identiteitsprovider.',
    import_no_redirect_binding:
      'De identiteitsprovider biedt geen HTTP-Redirect-aanmeldendpoint aan.',
    import_no_certificate: 'De metadata bevat geen bruikbaar ondertekeningscertificaat.',
    ssoUrl: 'Single sign-on-URL (HTTP-Redirect)',
    ssoUrlHint: 'Mensen worden hierheen gestuurd om zich aan te melden. Alleen https.',
    certificatesHint:
      'Alleen deze certificaten mogen assertions ondertekenen. Houd tijdens een sleutelrotatie het oude en het nieuwe certificaat aan en verwijder daarna het oude. Verlopen certificaten werken niet meer.',
    noCertificates: 'Nog geen certificaten.',
    certNew: 'Nieuw certificaat (details na het opslaan)',
    certExpires: 'Verloopt op {{date}}',
    removeCertificate: 'Certificaat {{name}} verwijderen',
    addCertificate: 'Certificaat toevoegen (PEM)',
    addCertificateButton: 'Certificaat toevoegen',
    nameIdFormat: 'NameID-indeling',
    nameId_unspecified: 'Niet gespecificeerd (gebruik wat de provider stuurt)',
    nameId_emailAddress: 'E-mailadres',
    nameId_persistent: 'Persistent (ondoorzichtige identificatie)',
    nameIdHint:
      'Tijdelijke identificaties worden altijd geweigerd: ze kunnen geen persoon identificeren.',
    enabledLabel: 'Ingeschakeld',
    jitLabel: 'Accounts aanmaken bij de eerste aanmelding',
    jitHint: 'Uit: alleen mensen die al een account hebben kunnen zich aanmelden.',
    trustEmail: 'De identiteitsprovider verifieert e-mailadressen',
    trustEmailHint:
      'Nodig om een aanmelding via e-mail aan een bestaand account te koppelen. Zet dit alleen aan als gebruikers hun eigen adres bij de provider niet zelf kunnen kiezen.',
    trustMfa: 'Vertrouw de meervoudige verificatie van de identiteitsprovider',
    trustMfaHint:
      'Uit: het eigen tweestapsbeleid van Kpivia blijft ook na de SAML-aanmelding van kracht.',
    allowPrivilegedLinking: 'Toestaan beheerdersaccounts via e-mail te koppelen',
    allowPrivilegedLinkingHint:
      'Uit: accounts met beheerdersmachtigingen worden nooit automatisch gekoppeld, ook niet met een vertrouwd adres. Zet dit alleen aan zolang een beheerder zich voor het eerst aanmeldt.',
    defaultRole: 'Rol voor nieuwe accounts',
    noRole: 'Geen rol',
    attributesHint:
      'Attribuutnamen (Name of FriendlyName) in de assertion. Laat leeg om de NameID en gangbare namen zoals email, mail, displayName en groups te gebruiken.',
    emailAttribute: 'E-mailattribuut',
    nameAttribute: 'Naamattribuut',
    groupsAttribute: 'Groepenattribuut',
    subjectAttribute: 'Subjectattribuut',
    subjectAttributeHint:
      'Identificeert de persoon in plaats van de NameID, bijvoorbeeld een object-ID.',
    cancel: 'Annuleren',
    save: 'Opslaan',
    working: 'Een ogenblik…',
  },
}
