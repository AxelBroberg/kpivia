# Rapporten, meldingen en samenvattingen

Kpivia kan de cijfers naar u toe brengen. Een **gepland rapport** verstuurt een opgeslagen vraag volgens een tijdschema. Een **melding** houdt een opgeslagen vraag in de gaten en laat u weten wanneer er iets gebeurt. Een **gevolgde metriek** verstuurt een korte samenvatting van hoe een getal is bewogen en waarom. Alle drie staan onder **Planningen** in het menu.

::: tip Wat u nodig hebt
- Een opgeslagen vraag voor rapporten en meldingen (zie [Vragen stellen met de querybouwer](asking-questions.md)).
- Ontvangers kunnen Kpivia-gebruikers zijn. E-mailadressen en chatkanalen worden alleen aangeboden als uw beheerder e-mail, Slack of Teams heeft ingesteld.
:::

## Wie wat ontvangt

Elke ontvanger krijgt alleen wat hij of zij zelf zou kunnen openen. Kpivia voert de vraag één keer per ontvanger uit met de toegang van die persoon. Een ontvanger zonder toegang wordt overgeslagen en krijgt niets. Mensen zonder Kpivia-account, en chatkanalen, ontvangen een bericht met een link in plaats van gegevens, tenzij de eigenaar **Verzenden als eigenaar** heeft ingeschakeld: dan worden de gegevens verstuurd die de eigenaar kan zien, dus gebruik dit alleen als u zeker weet dat dat acceptabel is.

## Een rapport plannen

1. Selecteer **Planningen** en vervolgens **Nieuw rapport** op het tabblad **Rapporten**.
2. Geef het een **Naam** en kies de **Opgeslagen vraag**. Gebruik **Een vraag zoeken** om een lange lijst te beperken. De vraag kan achteraf niet worden gewijzigd.
3. Kies de **Planning**: elke dag, op werkdagen of op maandag om 08:00, elk uur, of een **Eigen cron-expressie** (vijf velden, bijvoorbeeld `0 8 * * 1` voor maandag om 08:00; uitvoeringen moeten minstens vijf minuten uit elkaar liggen). Kies uw **Tijdzone** zodat "08:00" uw 08:00 betekent, inclusief zomertijd.
4. Kies een **Bijlageformaat**: geen bijlage (alleen een link), **CSV** of **Excel (xlsx)**. Resultaten boven de groottelimiet worden als link verstuurd.
5. Voeg ontvangers toe: kies een type en een persoon (of adres of kanaal) en selecteer **Ontvanger toevoegen**. U kunt er maximaal 50 toevoegen.
6. Voeg desgewenst een **Bericht** toe en selecteer **Opslaan**.

![Een gepland rapport voor maandagochtend](../images/en/40-new-report.png)

Het rapport verschijnt in de lijst met zijn status en **Volgende uitvoering**. Elke rij heeft knoppen om het nu uit te voeren, te pauzeren of te hervatten, recente uitvoeringen te bekijken, te bewerken en te verwijderen.

![De lijst met geplande rapporten](../images/en/41-reports.png)

**Recente uitvoeringen** toont wat er voor elke ontvanger is gebeurd: *Verzonden*, *Overgeslagen* (bijvoorbeeld geen toegang) of *Mislukt*, met een korte code die uitlegt waarom. Een uitvoering is *Gedeeltelijk bezorgd* wanneer sommige ontvangers het kregen en andere niet.

## Een melding maken

Een melding controleert volgens een planning een opgeslagen vraag en waarschuwt de ontvangers wanneer de **voorwaarde** geldt.

1. Open het tabblad **Meldingen** en selecteer **Nieuwe melding**.
2. Kies de vraag en een **Type voorwaarde**:
   - **Drempel**: de waarde wordt vergeleken met een vast getal, bijvoorbeeld *Som van orders.revenue is kleiner dan 150000*. Geef de **Kolom** op, kies hoe de rijen worden samengevat (**Aggregatie**: eerste rij, som, minimum, maximum, gemiddelde of aantal), de **Operator** en de **Waarde**.
   - **Verandering**: de waarde is sinds de vorige controle met een bepaald percentage veranderd, in welke richting dan ook, een stijging of een daling. De eerste controle is de basislijn.
   - **Ontbrekende gegevens**: de vraag geeft geen rijen of een lege waarde terug, wat vaak betekent dat een gegevensfeed is gestopt.
   - **Afwijking**: het laatste punt van een tijdreeks is ongebruikelijk voor zijn weekdag of uur. De vraag moet een tijdkolom en een waardekolom teruggeven; kies een **Gevoeligheid**.
3. Stel de **Planning** en **Tijdzone** voor de controles in.
4. **Herhalen elke (minuten)** bepaalt hoe vaak u eraan herinnerd wordt zolang de melding blijft afgaan; 0 meldt één keer per wijziging. Laat **Melden wanneer weer normaal** aangevinkt om te horen wanneer het herstelt.
5. Voeg ontvangers toe en selecteer **Opslaan**.

![Een drempelmelding op omzet](../images/en/42-new-alert.png)

![De lijst met meldingen en hun toestand](../images/en/43-alerts.png)

Een melding is *OK*, *Actief* of *Geen gegevens*. Gebruik **Nu evalueren** om haar direct te controleren, **Snoozen** om meldingen een uur, een dag of een week te pauzeren terwijl u het onderzoekt, en **Geschiedenis** om toestandswijzigingen te zien en welke berichten zijn verzonden, tegengehouden of mislukt.

## Een metriek volgen

Op het tabblad **Gevolgde metrieken** verstuurt **Een metriek volgen** een regelmatige samenvatting: de waarde, de verandering sinds de vorige periode, een trend en de belangrijkste drijfveren. Kies de **Metriek** en haar **Tijddimensie**, een **Frequentie** (dagelijks, wekelijks of maandelijks) en het uur. Laat de ontvangers leeg voor een persoonlijke samenvatting. Elk bericht bevat links om de frequentie te wijzigen of u uit te schrijven.

## Kanalen en vernieuwingstaken

- **Kanalen** zijn Slack-, Microsoft Teams- of webhookbestemmingen die rapporten en meldingen kunnen gebruiken. Een beheerder of een gebruiker met het juiste recht voegt ze toe met een https-adres, dat versleuteld wordt opgeslagen en nooit meer wordt getoond.
- **Vernieuwingstaken** houden de resultaten van een vraag actueel in de cache voor gekozen gebruikers, of schrijven ze naar een tabel. Ze zijn vooral voor beheerders; zie [extracten](extracts.md) voor hoe kopieën van gegevens actueel worden gehouden.

## Als er iets misgaat

| Wat u ziet | Wat u doet |
| --- | --- |
| Geen e-mail- of kanaaltype om uit te kiezen | Uw beheerder heeft e-mail, Slack of Teams niet ingesteld. Vraag het hem of haar; gebruikers kunnen nog steeds ontvanger zijn. |
| Een ontvanger toont *Overgeslagen* | Die heeft geen toegang tot de vraag (of de gegevens ervan). Deel haar eerst met die persoon. |
| Een rapport is niet uitgevoerd | Controleer **Volgende uitvoering** en of het niet is gepauzeerd; een server die uit de lucht was, voert een gemist rapport één keer uit. |
| Een melding gaat nooit af | Controleer met **Nu evalueren** de kolomnaam en de operator, en bekijk de **Geschiedenis**. |
| U krijgt een melding te vaak | Verhoog **Herhalen elke (minuten)** of snooze haar. |
