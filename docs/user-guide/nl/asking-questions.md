# Vragen stellen met de querybouwer

Met de querybouwer stelt u vragen aan uw gegevens door te kiezen in plaats van te typen. U kiest **metrieken** (wat u telt of optelt), **groeperingen** (hoe u ze splitst) en **filters** (welke rijen meedoen), en Kpivia tekent de grafiek. Er is een [model](concepts.md#model) nodig dat de gegevens beschrijft; is de lijst **Metrieken** leeg, vraag dan een collega met de editorrol er een te maken, of gebruik [de SQL-editor](sql-editor.md).

::: tip Wat u nodig hebt
De rol **Analyst** of hoger, en minstens één model.
:::

## Een vraag opbouwen

1. Selecteer **Documenten**, maak een document (of open er een) en kies **Query’s bewerken…**. Voeg een query toe en kies **Visuele bouwer**.
2. Vink onder **Metrieken** een of meer metrieken aan, bijvoorbeeld **Revenue**.
3. Kies onder **Groeperen op** een veld via **Groepering toevoegen…**, bijvoorbeeld **Order date**.
4. De grafiek wordt bij elke wijziging bijgewerkt. Een knop "Uitvoeren" is niet nodig.

![De querybouwer met de omzet per maand](../images/en/08-query-builder.png)

De regel boven de grafiek geeft aan hoeveel rijen er terugkwamen en hoe lang dat duurde. Selecteer **Als tabel tonen** om de getallen te zien in plaats van de grafiek.

### Datums: kies het tijdsinterval

Groepeert u op een datum, dan kiest u in een lijst ernaast het interval: seconde, minuut, uur, dag, week, maand, kwartaal of jaar. **Exacte waarde** houdt elk tijdstip apart. Maanden zijn de standaard omdat ze goed werken in grafieken.

### Meer dan één groepering

Voeg een tweede groepering toe, bijvoorbeeld **Sales channel** na **Order date**, om elke maand te splitsen in lijnen of balken per kanaal. Verwijder een groepering met de bijbehorende **×**.

## Filteren

1. Selecteer **Filter toevoegen**.
2. Kies het **Veld om op te filteren**, een voorwaarde en een waarde.
3. Selecteer opnieuw **Filter toevoegen** om er meer toe te voegen. Alle filters gelden tegelijk.

De voorwaarden zijn *is*, *is niet*, *is een van*, *is geen van*, *is groter dan*, *is minstens*, *is kleiner dan*, *is hoogstens*, *ligt tussen*, *bevat*, *bevat niet*, *begint met*, *is leeg* en *is niet leeg*. Scheid bij "is een van" de waarden met komma's.

## Sorteren en beperken

Kies onder **Sorteren en beperken** bij **Sorteren op** een metriek of groepering en de richting, **Hoog naar laag** of **Laag naar hoog**. **Maximaal aantal rijen** beperkt hoeveel rijen worden teruggegeven; de standaardwaarde is 1000.

![De bouwer met een landfilter en sortering op omzet](../images/en/12-builder-filter.png)

## Een grafiek kiezen

Kpivia kiest een grafiek die past bij de vorm van het resultaat (**Automatische grafiek**). Wilt u zelf kiezen, open dan de lijst **Grafiektype**: tabel, draaitabel, staaf, lijn, vlak, combinatie, cirkel, spreiding, getal, meter, trechter, heatmap, kaart, Sankey, waterval of boomstructuurkaart (treemap). Alleen typen die bij uw resultaat passen zijn bruikbaar; probeer een ander type als de grafiek er leeg uitziet.

## Inzoomen op een waarde

Is het resultaat gegroepeerd, dan verschijnt onder de grafiek een besturingselement **Inzoomen op deze …**. Kies één waarde van de eerste groepering, kies een veld onder **en uitsplitsen naar** en selecteer **Inzoomen**. De bouwer filtert dan op die waarde en groepeert op het nieuwe veld. Zo beantwoordt u snel "waarom ging maart omhoog?" zonder de vraag opnieuw op te bouwen.

## De vraag opslaan

Selecteer **Opslaan** in het document. Het document bewaart zijn queries (metrieken, groeperingen en filters), niet de getallen, dus het is altijd actueel. Het is privé voor u totdat u het deelt. Zie [Aan de slag](getting-started.md#de-vraag-opslaan).

## Als er iets misgaat

| Wat u ziet | Wat u doet |
| --- | --- |
| *Nog geen modellen om te verkennen* | Er ontbreekt een model. Vraag het een editor, of gebruik de SQL-editor. |
| *Kies iets om een grafiek te zien* | Kies minstens één metriek of groepering. |
| De grafiek is leeg | Mogelijk sluit een filter alles uit. Verwijder de filters een voor een. |
| *Rijlimiet bereikt* | Het resultaat is afgekapt bij **Maximaal aantal rijen**. Voeg een filter toe of verhoog de limiet. |
| Een veld dat u verwacht ontbreekt | Het kan verborgen zijn door een gegevensbeleid, of niet in het model zitten. Vraag het uw beheerder. |
