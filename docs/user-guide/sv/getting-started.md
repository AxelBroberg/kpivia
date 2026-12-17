# Kom igång

På ungefär tio minuter ansluter du en databas, ställer en fråga om den och sparar svaret. Exemplen använder en liten demo-webbutik; använd din egen datakälla i stället.

::: tip Det här behöver du
- Ett Kpivia-konto (se [logga in](signing-in.md)).
- Behörighet att lägga till datakällor, eller en datakälla som någon redan har lagt till. Om **Datakällor** inte finns i din meny ber du din administratör lägga till en och fortsätter vid [Ställ din första fråga](#stall-din-forsta-fraga).
- Ett databaskonto med **enbart läsrättigheter**. Kpivia läser bara, men ett skrivskyddat konto är säkrast.
:::

## Startsidan

När du har loggat in hamnar du på **Hem**. Där ser du guidens tre steg: anslut en datakälla, utforska dina data och bygg en instrumentpanel.

![Kpivias startsida med de tre stegen för att komma igång](../images/sv/03-home.png)

Menyn till vänster tar dig överallt annars. Tryck **Ctrl K** (**Cmd K** på Mac) för att söka eller hoppa till valfri sida.

## Anslut en datakälla

1. Välj **Datakällor** i menyn och sedan **Lägg till datakälla**.
2. Välj **Typ**, till exempel PostgreSQL. Filer som CSV, Excel och Parquet laddas upp sedan du har skapat källan.
3. Fyll i **Namn** (det dina kollegor ser), **Värd**, **Port**, **Databas**, **Användarnamn** och **Lösenord**.
4. Låt **TLS** stå på *Verifiera certifikat och värdnamn* om inte din administratör säger något annat.
5. Välj **Lägg till datakälla**.

![Formuläret Lägg till en datakälla ifyllt för demobutiken](../images/sv/04-add-data-source.png)

Lösenordet krypteras och visas aldrig igen. Du kan kontrollera inställningarna senare med **Testa anslutningen** under källans flik **Inställningar**.

Därefter läser Kpivia vilka tabeller och kolumner som finns, en så kallad **schemasynk**. Välj **Synka schemat** på källans sida om den inte har startat av sig själv. När det står *Synkad* med ett antal tabeller kan du bläddra bland dem under fliken **Schema**.

![Schemafliken med demobutikens tabeller](../images/sv/06-schema.png)

Dina källor listas under **Datakällor** med typ, plats och synkstatus.

![Listan över datakällor](../images/sv/05-data-sources.png)

## Ställ din första fråga

Välj **Dokument**, skapa ett dokument och välj **Redigera frågor…**. En fråga kan göras med två verktyg:

- **frågebyggaren**, där du väljer mått och grupperingar och får ett diagram, utan SQL;
- **SQL-redigeraren**, för dig som skriver SQL.

Utforska, den äldre skärmen för en enskild fråga, har ersatts av dokument; gamla Utforska-adresser öppnar dokumentlistan. Raderna i ett block kan sparas som CSV-fil med nedladdningsknappen på blocket, även i läsläge.

### Med frågebyggaren

1. Lägg till en fråga och välj **Visuell byggare**.
2. Under **Mått** kryssar du i **Revenue** (intäkter).
3. Under **Gruppera efter** väljer du **Order date** (orderdatum) i **Lägg till gruppering…**. Datum grupperas per månad; ändra tidsenhet (dag, vecka, kvartal, år) bredvid fältet.
4. Diagrammet visas och uppdateras när du ändrar något. Med **Visa som tabell** ser du siffrorna, och i listan **Diagramtyp** byter du diagram.

![Frågebyggaren visar intäkter per månad som linjediagram](../images/sv/08-query-builder.png)

Fältnamnen kommer från modellen och kan vara på ett annat språk än gränssnittet. Om listan **Mått** är tom finns ingen modell än: se [viktiga begrepp](concepts.md#modell).

För att avgränsa resultatet väljer du **Lägg till filter**, ett fält, ett villkor som *är* eller *är minst*, och ett värde. Med **Sortering och gräns** visar du de högsta värdena först eller begränsar antalet rader.

### Med SQL-redigeraren

1. Lägg till en fråga, byt den till **SQL** och välj **Datakälla**.
2. Skriv din fråga. Fliken **Schema** till vänster listar tabellerna så att du kan klicka dig fram, och autokomplettering föreslår namn medan du skriver.
3. Välj **Kör**, eller tryck **Ctrl Enter** (**Cmd Enter**). Bara skrivskyddade frågor körs.

![SQL-redigeraren med en fråga och dess diagram](../images/sv/10-sql-editor.png)

Dina senaste frågor finns under fliken **Historik** och färdiga startpunkter under **Snuttar**.

## Spara frågan

1. Välj **Spara** i dokumentet. Frågorna lagras i dokumentet, så det finns inget separat steg.
2. Ge dokumentet ett tydligt namn, till exempel "Intäkter per månad", när du skapar det.

Dokumentet är först privat för dig. Öppna **Dokument** för att hitta det igen. Frågor som sparats tidigare fungerar som förut och öppnas från **Samlingar**; **Öppna som dokument** på en frågesida gör ett dokument av den.

![Den sparade frågan i listan över samlingar](../images/sv/11-collections.png)

En sparad fråga behåller sin sökning och sina diagraminställningar, inte resultatet, så den visar aktuella siffror varje gång. Varje sparning skapar en ny version som du kan gå tillbaka till.

## Vart nu?

- Lär dig orden i [viktiga begrepp](concepts.md).
- Bygg [instrumentpaneler](dashboards.md), [dela dem](sharing.md) och ställ in [rapporter och larm](reports-and-alerts.md); [analysera data som i ett kalkylblad](spreadsheet-analysis.md); gör det snabbare med [extrakt](extracts.md).
- Kört fast på en vy? Knappen **Hjälp** (ett frågetecken) i toppfältet öppnar guidens sida för vyn du är på, och korta tips vid första användningen länkar hit också. Din administratör kan stänga av länkarna eller peka dem mot en kopia av guiden inne i ert nätverk.

## Om något går fel

| Det du ser | Gör så här |
| --- | --- |
| *Kunde inte ansluta* när du testar en datakälla | Kontrollera värd, port, användarnamn och lösenord. Fråga din administratör om Kpivias server når databasen och om TLS krävs. |
| *Synken misslyckades* | Läs meddelandet under statusen, rätta inställningarna och välj **Synka schemat** igen. |
| *Inga modeller att utforska ännu* | Använd SQL-redigeraren, eller be någon med redigeringsrollen definiera en modell. |
| *Du behöver behörigheten …* | Be din administratör om rollen som innehåller den. |
