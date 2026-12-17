// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// GDPR toolkit strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

import type { SectionResources } from '../sections'

export const privacySv: SectionResources<'privacy'> = {
  title: 'Integritet (GDPR)',
  description:
    'Se vilka personuppgifter Kpivia lagrar, hantera begäran om utdrag och radering och ta fram dina register.',
  tileBody: 'Inventering av personuppgifter, dataexport, radering samt utkast till RoPA och DPIA.',
  inventory: {
    title: 'Inventering av personuppgifter',
    description:
      'Vad Kpivia lagrar om personer, varför, hur länge och vad radering gör. Rättsliga grunder är förslag: du bestämmer.',
    data: 'Uppgifter',
    purpose: 'Ändamål',
    legalBasis: 'Föreslagen rättslig grund',
    retention: 'Lagringstid',
    erasure: 'Vid radering',
    records: 'Poster',
    inExport: 'Ingår i dataexporten',
    notInExport: 'Ingår inte i dataexporten',
  },
  retention: {
    title: 'Gällande lagringsinställningar',
    description: 'Sätts med miljövariabler på servern; starta om för att ändra dem.',
    name: 'Inställning',
    value: 'Värde',
    variable: 'Variabel',
  },
  documents: {
    title: 'Register',
    description:
      'Utkast som fyllts i från inventeringen. Komplettera punkterna markerade TODO och spara resultatet bland dina register.',
    ropa: 'Ladda ner utkast till RoPA (art. 30)',
    dpia: 'Ladda ner utkast till DPIA (art. 35)',
  },
  people: {
    title: 'Begäran från personer',
    description:
      'Exportera allt som finns om en person (art. 15 och 20) eller radera personen (art. 17). Båda spåras i granskningsloggen.',
    person: 'Person',
    choose: 'Välj en person',
    export: 'Exportera data',
    erase: 'Radera…',
    unavailable: 'Inga personer att visa.',
  },
  erase: {
    title: 'Radera {{name}}?',
    description:
      'Detta tar bort kontot, sessioner, token, medlemskap och frågehistorik, och tar bort namn, IP-adress och user agent från personens granskningshändelser. Granskningsloggen förblir hel och kan verifieras. Innehåll som personen skapat finns kvar. Detta kan inte ångras.',
    confirm: 'Skriv e-postadressen {{email}} för att bekräfta',
    submit: 'Radera permanent',
    cancel: 'Avbryt',
    working: 'Arbetar…',
    done: 'Raderad. {{events}} granskningshändelser pseudonymiserade, {{queries}} frågor borttagna.',
  },
  account: {
    title: 'Dina uppgifter',
    description: 'Ladda ner allt Kpivia har om dig som en JSON-fil.',
    download: 'Ladda ner mina uppgifter',
  },
}
