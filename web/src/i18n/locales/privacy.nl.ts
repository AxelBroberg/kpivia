// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Privacy administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const privacyNl: SectionResources<'privacy'> = {
  title: 'Privacy (AVG)',
  description:
    'Zie welke persoonsgegevens Kpivia opslaat, beantwoord verzoeken om inzage en verwijdering en stel uw registers op.',
  tileBody:
    'Inventaris van persoonsgegevens, gegevensexport, verwijdering en concepten voor verwerkingsregister en DPIA.',
  inventory: {
    title: 'Inventaris van persoonsgegevens',
    description:
      'Wat Kpivia over mensen opslaat, waarom, hoe lang en wat verwijdering doet. Rechtsgronden zijn suggesties: u beslist.',
    data: 'Gegevens',
    purpose: 'Doel',
    legalBasis: 'Voorgestelde rechtsgrond',
    retention: 'Bewaartermijn',
    erasure: 'Bij verwijdering',
    records: 'Records',
    inExport: 'Opgenomen in de gegevensexport',
    notInExport: 'Niet in de gegevensexport',
  },
  retention: {
    title: 'Geldende bewaarinstellingen',
    description:
      'Ingesteld met omgevingsvariabelen op de server; start opnieuw op om ze te wijzigen.',
    name: 'Instelling',
    value: 'Waarde',
    variable: 'Variabele',
  },
  documents: {
    title: 'Registers',
    description:
      'Concepten ingevuld op basis van de inventaris. Vul de met TODO gemarkeerde punten aan en bewaar het resultaat bij uw registers.',
    ropa: 'Concept verwerkingsregister downloaden (art. 30)',
    dpia: 'Concept DPIA downloaden (art. 35)',
  },
  people: {
    title: 'Verzoeken van mensen',
    description:
      'Exporteer alles wat over een persoon is opgeslagen (art. 15 en 20) of verwijder de persoon (art. 17). Beide worden vastgelegd.',
    person: 'Persoon',
    choose: 'Kies een persoon',
    export: 'Gegevens exporteren',
    erase: 'Verwijderen…',
    unavailable: 'Geen mensen om te tonen.',
  },
  erase: {
    title: '{{name}} verwijderen?',
    description:
      'Dit verwijdert het account, sessies, tokens, lidmaatschappen en querygeschiedenis en haalt naam, IP-adres en user agent uit de auditgebeurtenissen van de persoon. Het auditlogboek blijft intact en controleerbaar. Door de persoon gemaakte inhoud blijft bestaan. Dit kan niet ongedaan worden gemaakt.',
    confirm: 'Typ het e-mailadres {{email}} ter bevestiging',
    submit: 'Definitief verwijderen',
    cancel: 'Annuleren',
    working: 'Bezig…',
    done: 'Verwijderd. {{events}} auditgebeurtenissen gepseudonimiseerd, {{queries}} query’s verwijderd.',
  },
  account: {
    title: 'Uw gegevens',
    description: 'Download alles wat Kpivia over u bewaart als JSON-bestand.',
    download: 'Mijn gegevens downloaden',
  },
}
