# Ladda upp filer

Du kan analysera ett kalkylblad eller en dataexport utan databas. Ladda upp en fil så gör Kpivia den till en tabell som du utforskar som vilken annan som helst.

::: tip Det här behöver du

- En datakälla av typen **Uploaded files** (uppladdade filer). Saknar du en skapar du den en gång: se nedan.
- En CSV-, TSV-, Excel- eller Parquet-fil. För Excel används första bladet.
  :::

## Skapa en källa för uppladdade filer

1. Välj **Datakällor** och sedan **Lägg till datakälla**.
2. Välj typen **Uploaded files** och ge den ett **Namn**, till exempel "Uppladdade filer" eller "Marknadsblad".
3. Välj **Lägg till datakälla**.

![Att lägga till en datakälla av typen uppladdade filer](../images/sv/15-upload-source.png)

Din administratör måste ha aktiverat lagring av uppladdade filer på servern. Om uppladdningen ger ett serverfel direkt ber du dem kontrollera att en datakatalog är konfigurerad.

## Ladda upp en fil

1. Öppna källan. Fliken **Filer** visas.
2. Välj filen på din dator under **Fil**.
3. Kontrollera **Tabell**-namnet. Kpivia föreslår ett från filnamnet. Använd små bokstäver, siffror och understreck, med en bokstav först.
4. Välj vad som händer **Om tabellen finns**:
   - **Avbryt**: ingenting ändras om det redan finns en tabell med det namnet (det säkra standardvalet);
   - **Ersätt den**: den nya filen tar tabellens plats;
   - **Lägg till raderna**: raderna läggs till, till exempel nästa månads export.
5. Ange gärna **Behåll i dagar**. Efter så många dagar tas tabellen bort automatiskt. Tomt eller 0 behåller den.
6. Välj **Förhandsvisa** för att se de första raderna och de kolumntyper Kpivia hittade.

![Förhandsvisning av customers.csv med upptäckta kolumntyper](../images/sv/16-upload-preview.png)

7. Ser det rätt ut väljer du **Ladda upp**.

Den nya tabellen visas i listan med antal rader och när den uppdaterades.

![Listan över uppladdade tabeller](../images/sv/17-uploaded-tables.png)

## Använd tabellen

Öppna [SQL-redigeraren](sql-editor.md), välj den uppladdade källan och fråga tabellen med dess namn. För att använda den i frågebyggaren beskriver någon med redigeringsrollen först tabellen i en [modell](concepts.md#modell).

## Tips för bra filer

- Ha kolumnnamnen på första raden och ingenting ovanför. Undvik sammanslagna celler och summarader längst ned.
- Ha en sorts värden per kolumn: alla datum i samma format, tal utan enheter eller tusentalsavgränsare.
- Vill du ta bort en tabell väljer du dess borttagningsknapp i listan. Det tar också bort de lagrade data.
