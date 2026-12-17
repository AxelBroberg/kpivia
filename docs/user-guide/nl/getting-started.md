# Aan de slag

In ongeveer tien minuten koppelt u een database, stelt u er een vraag over en slaat u het antwoord op. De voorbeelden gebruiken een kleine demo-webwinkel; gebruik in plaats daarvan uw eigen gegevensbron.

::: tip Wat u nodig hebt
- Een Kpivia-account (zie [aanmelden](signing-in.md)).
- Het recht om gegevensbronnen toe te voegen, of een gegevensbron die al door iemand is toegevoegd. Staat **Gegevensbronnen** niet in uw menu, vraag dan uw beheerder er een toe te voegen en ga verder bij [Stel uw eerste vraag](#stel-uw-eerste-vraag).
- Een databaseaccount met **alleen-lezenrechten**. Kpivia leest alleen, maar een alleen-lezenaccount is het veiligst.
:::

## De startpagina

Na het aanmelden komt u op **Start** uit. Daar staan de drie stappen van deze gids: een gegevensbron koppelen, uw gegevens verkennen en een dashboard bouwen.

![De Kpivia-startpagina met de drie stappen om aan de slag te gaan](../images/en/03-home.png)

Via het menu links komt u overal anders. Druk op **Ctrl K** (**Cmd K** op een Mac) om te zoeken of naar een willekeurige pagina te springen.

## Een gegevensbron koppelen

1. Selecteer **Gegevensbronnen** in het menu en vervolgens **Gegevensbron toevoegen**.
2. Kies het **Type**, bijvoorbeeld PostgreSQL. Bestanden zoals CSV, Excel en Parquet uploadt u nadat u de bron hebt gemaakt.
3. Vul **Naam** in (wat uw collega's zien), **Host**, **Poort**, **Database**, **Gebruikersnaam** en **Wachtwoord**.
4. Laat **TLS** op *Certificaat en hostnaam controleren* staan, tenzij uw beheerder anders zegt.
5. Selecteer **Gegevensbron toevoegen**.

![Het formulier Gegevensbron toevoegen, ingevuld voor de demowebwinkel](../images/en/04-add-data-source.png)

Het wachtwoord wordt versleuteld en nooit meer getoond. U kunt de instellingen later controleren met **Verbinding testen** op het tabblad **Instellingen** van de bron.

Daarna leest Kpivia welke tabellen en kolommen er zijn: de **schemasynchronisatie**. Selecteer **Schema synchroniseren** op de pagina van de bron als die niet vanzelf is gestart. Staat er *Gesynchroniseerd* met een aantal tabellen, dan kunt u die bekijken op het tabblad **Schema**.

![Het tabblad Schema met de tabellen van de demowebwinkel](../images/en/06-schema.png)

Uw bronnen staan onder **Gegevensbronnen** met hun type, locatie en synchronisatiestatus.

![De lijst met gegevensbronnen](../images/en/05-data-sources.png)

## Stel uw eerste vraag

Selecteer **Documenten**, maak een document en kies **Query’s bewerken…**. Een query kunt u met twee hulpmiddelen maken:

- de **querybouwer**, waarmee u metrieken en groeperingen kiest en een grafiek krijgt, zonder SQL;
- de **SQL-editor**, voor wie SQL schrijft.

Verkennen, het oudere scherm voor één query, is vervangen door documenten; oude Verkennen-adressen openen de documentenlijst. De rijen van elk blok kunt u als CSV-bestand opslaan met de downloadknop op het blok, ook in de leesmodus.

### Met de querybouwer

1. Voeg een query toe en kies **Visuele bouwer**.
2. Vink onder **Metrieken** **Revenue** aan.
3. Kies onder **Groeperen op** via **Groepering toevoegen…** de optie **Order date**. Datums worden per maand gegroepeerd; wijzig het interval (dag, week, kwartaal, jaar) naast het veld.
4. De grafiek verschijnt en wordt bijgewerkt bij elke wijziging. Met **Als tabel tonen** ziet u de getallen en met de lijst **Grafiektype** wijzigt u de grafiek.

![De querybouwer met de omzet per maand als lijngrafiek](../images/en/08-query-builder.png)

Is de lijst **Metrieken** leeg, dan bestaat er nog geen model: zie [belangrijkste begrippen](concepts.md#model).

Om het resultaat te beperken selecteert u **Filter toevoegen**, kiest u een veld, een voorwaarde zoals *is* of *is minstens* en een waarde. Met **Sorteren en beperken** toont u de hoogste waarden eerst of beperkt u het aantal rijen.

### Met de SQL-editor

1. Voeg een query toe, schakel die over naar **SQL** en kies de **Gegevensbron**.
2. Typ uw query. Het tabblad **Schema** links toont de tabellen om doorheen te klikken en automatisch aanvullen stelt namen voor terwijl u typt.
3. Selecteer **Uitvoeren** of druk op **Ctrl Enter** (**Cmd Enter**). Alleen alleen-lezenqueries worden uitgevoerd.

![De SQL-editor met een query en bijbehorende grafiek](../images/en/10-sql-editor.png)

Uw recente queries staan op het tabblad **Geschiedenis** en kant-en-klare beginpunten op **Fragmenten**.

## De vraag opslaan

1. Selecteer **Opslaan** in het document. De queries worden in het document bewaard, dus er is geen aparte stap.
2. Geef het document bij het aanmaken een duidelijke naam, bijvoorbeeld "Omzet per maand".

Het document is eerst privé voor u. Open **Documenten** om het terug te vinden. Eerder opgeslagen vragen blijven werken en openen vanuit **Verzamelingen**; met **Openen als document** op een vraagpagina maakt u er een document van.

![De opgeslagen vraag in de lijst met verzamelingen](../images/en/11-collections.png)

Een opgeslagen vraag bewaart haar query en grafiekinstellingen, niet de resultaten, zodat ze elke keer actuele cijfers toont. Elke keer opslaan maakt een nieuwe versie waarnaar u kunt teruggaan.

## Waar u daarna heen kunt

- Maak kennis met de woorden in [belangrijkste begrippen](concepts.md).
- Bouw [dashboards](dashboards.md), [deel ze](sharing.md) en stel [rapporten en meldingen](reports-and-alerts.md) in; [analyseer gegevens zoals in een spreadsheet](spreadsheet-analysis.md); maak dingen sneller met [extracten](extracts.md).
- Zit u vast op een scherm? De knop **Help** (een vraagteken) in de bovenbalk opent de gidspagina voor het scherm waarop u zit, en korte tips bij eerste gebruik verwijzen ook hierheen. Uw beheerder kan deze links uitschakelen of laten verwijzen naar een kopie van deze gids binnen uw netwerk.

## Als er iets misgaat

| Wat u ziet | Wat u doet |
| --- | --- |
| *Verbinden is mislukt* bij het testen van een gegevensbron | Controleer host, poort, gebruikersnaam en wachtwoord. Vraag uw beheerder of de server van Kpivia de database kan bereiken en of TLS vereist is. |
| *Synchronisatie mislukt* | Lees de melding onder de status, corrigeer de instellingen en selecteer opnieuw **Schema synchroniseren**. |
| *Nog geen modellen om te verkennen* | Gebruik de SQL-editor, of vraag iemand met de editorrol een model te definiëren. |
| *U hebt het recht … nodig* | Vraag uw beheerder om de rol die dat recht bevat. |
