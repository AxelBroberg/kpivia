# Gepagineerde rapporten

Een **gepagineerd rapport** is een afdrukklaar document: een titel, pagina-kop- en voetteksten, rijen gegroepeerd met subtotalen, paginanummers en totalen. Gebruik het voor facturen, afschriften, lijsten die u aan een klant overhandigt of alles wat er op papier hetzelfde uit moet zien als op het scherm. U ontwerpt het één keer en Kpivia vult het met de gegevens die u mag zien. Het doet hetzelfde werk als de rapportontwerper in oudere rapportagetools, met de eigen opmaak van Kpivia.

::: tip Wat u nodig hebt

- Een gegevensmodel in de semantische laag waaruit de rijen komen (zie [Vragen stellen met de querybouwer](asking-questions.md)).
- Om een rapport als bestand te downloaden of te versturen hebt u het recht nodig om gegevens te exporteren.
  :::

## Een rapport maken

1. Selecteer **Rapporten** in het menu en vervolgens **Nieuw rapport**.
2. Kies onder **Gegevens** de maten, groeperingen en filters met dezelfde besturingselementen als de querybouwer, of zoek een opgeslagen vraag en selecteer **De query van … gebruiken** om ermee te beginnen. **Geavanceerd** toont de query als JSON.
3. Voeg banden en elementen toe (zie hieronder) en selecteer **Opslaan**.
4. Selecteer **Voorbeeld met echte gegevens** om de pagina's te zien. Het voorbeeld toont de eerste 500 rijen. **Pdf downloaden**, **Excel downloaden** en **CSV downloaden** voeren het hele rapport uit (tot 100.000 rijen).

De ontwerper werkt met aanraking en pen op een tablet en met muis en toetsenbord. Sleep een element om het te verplaatsen, sleep de hoek om het formaat te wijzigen, of gebruik de pijltoetsen (1 mm; houd Shift ingedrukt voor 5 mm).

## Banden

Een rapport is een stapel **banden**, die in deze volgorde worden afgedrukt:

| Band          | Afgedrukt                                          |
| ------------- | -------------------------------------------------- |
| Rapportkop    | Eén keer, als eerste                               |
| Paginakop     | Bovenaan elke pagina                               |
| Groepskop     | Vóór elke groep (kan op elke pagina herhalen)      |
| Detail        | Eén keer per rij                                   |
| Groepsvoet    | Na elke groep, voor subtotalen                     |
| Paginavoet    | Onderaan elke pagina                               |
| Rapportvoet   | Eén keer, als laatste, voor eindtotalen            |

**Groepen** splitsen de rijen in volgorde op een veld, bijvoorbeeld klant en dan maand. Elke groep kan voor of na zich een nieuwe pagina beginnen en zijn kop herhalen op elke pagina die hij beslaat.

## Elementen

Voeg elementen toe aan de geselecteerde band: **Tekst**, **Veld** (een waarde uit de rij), **Formule**, **Totaal** (som, aantal, gemiddelde, minimum of maximum voor de groep of het hele rapport), **Lijn**, **Kader** en **Subrapport**. Tekst kan `{page}` en `{pages}` bevatten voor paginanummers.

Een **Formule** wordt voor elke rij berekend, bijvoorbeeld `[price] * [quantity]` of `if([amount] > 1000, 'Large', '')`. Velden worden geschreven als `[name]`, parameters als `@name`. **Zichtbaar als** verbergt een band of een element wanneer de formule onwaar is.

## Parameters

Voeg **Parameters** toe (tekst, getal, datum of ja/nee, met een optionele standaardwaarde) onder **Gegevens**. Gebruik `@name` als waarde in de datasetquery, bijvoorbeeld in een filter, en in formules. De rapportpagina toont voor elke parameter een veld. De ingevoerde waarden worden gebruikt voor het voorbeeld en voor elke download. Waarden worden gecontroleerd op het type en als waarden aan de query doorgegeven, nooit in SQL geplakt.

## Subrapporten

Een **Subrapport** toont een ander rapport onder een rij, bijvoorbeeld de factuurregels onder elke factuur. Kies het rapport, de parameter van dat rapport die moet worden gevuld en het veld van de huidige rij dat de waarde levert. Het subrapport wordt uitgevoerd met uw toegang: u moet het kunnen openen en de gegevens ervan volgen dezelfde regels als al het andere dat u ziet. Een subrapport kan geen subrapporten bevatten en een rapport kan er maximaal 1.000 uitvoeren.

## Een rapport volgens een planning versturen

Selecteer **Planningen** en vervolgens **Nieuw rapport**. Kies het doel **Gepagineerd rapport**, kies het rapport en een **Bijlageformaat**: **PDF**, **Excel (xlsx)** of **CSV** (alleen de rijen, zonder de paginaopmaak). Ontvangers en timing werken zoals bij elk gepland rapport: zie [Rapporten, meldingen en samenvattingen](reports-and-alerts.md). Elke ontvanger krijgt alleen wat hij of zij mag zien en een ontvanger zonder toegang wordt overgeslagen.

## Goed om te weten

- Het rapportontwerp bevat geen gegevens. Een rapport delen deelt nooit gegevens: elke persoon ziet de rijen die de eigen rechten toestaan.
- Een resultaat van meer dan 100.000 rijen wordt geweigerd in plaats van gedeeltelijk afgedrukt; beperk de dataset.
- PDF-tekst gebruikt een ingebouwd lettertype dat West-Europese talen dekt, waaronder Zweeds.
