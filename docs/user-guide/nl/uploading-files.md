# Bestanden uploaden

U kunt een spreadsheet of een gegevensexport analyseren zonder database. Upload een bestand en Kpivia maakt er een tabel van die u kunt verkennen zoals elke andere.

::: tip Wat u nodig hebt
- Een gegevensbron van het type **Uploaded files** (geüploade bestanden). Hebt u er geen, maak er dan eenmalig een: zie hieronder.
- Een CSV-, TSV-, Excel- of Parquet-bestand. Bij Excel wordt het eerste werkblad gebruikt.
:::

## Een bron voor geüploade bestanden maken

1. Selecteer **Gegevensbronnen** en vervolgens **Gegevensbron toevoegen**.
2. Kies het type **Uploaded files** en geef het een **Naam**, bijvoorbeeld "Geüploade bestanden" of "Marketingbladen".
3. Selecteer **Gegevensbron toevoegen**.

![Een gegevensbron van het type Uploaded files toevoegen](../images/en/15-upload-source.png)

Uw beheerder moet opslag voor geüploade bestanden op de server hebben ingeschakeld. Mislukt het uploaden meteen met een serverfout, vraag hem of haar dan te controleren of er een gegevensmap is geconfigureerd.

## Een bestand uploaden

1. Open de bron. Het tabblad **Bestanden** wordt getoond.
2. Kies onder **Bestand** het bestand op uw computer.
3. Controleer de naam van de **Tabel**. Kpivia stelt er een voor op basis van de bestandsnaam. Gebruik kleine letters, cijfers en underscores, beginnend met een letter.
4. Kies wat er gebeurt **Als de tabel al bestaat**:
   - **Stoppen**: er verandert niets als er al een tabel met deze naam bestaat (de veilige standaard);
   - **Vervangen**: het nieuwe bestand neemt de plaats van de tabel in;
   - **Rijen toevoegen**: de rijen worden toegevoegd, bijvoorbeeld de export van de volgende maand.
5. Stel eventueel **Bewaren (dagen)** in. Na dat aantal dagen wordt de tabel automatisch verwijderd. Leeg of 0 bewaart hem.
6. Selecteer **Voorbeeld** om de eerste rijen en de door Kpivia herkende kolomtypen te zien.

![Het voorbeeld van customers.csv met herkende kolomtypen](../images/en/16-upload-preview.png)

7. Ziet het er goed uit, selecteer dan **Uploaden**.

De nieuwe tabel verschijnt in de lijst met zijn aantal rijen en wanneer hij is bijgewerkt.

![De lijst met geüploade tabellen](../images/en/17-uploaded-tables.png)

## De tabel gebruiken

Open [de SQL-editor](sql-editor.md), kies de geüploade bron en bevraag de tabel met zijn naam. Om hem in de querybouwer te gebruiken, beschrijft iemand met de editorrol hem eerst in een [model](concepts.md#model).

## Tips voor goede bestanden

- Zet kolomnamen in de eerste rij en niets erboven. Vermijd samengevoegde cellen en totaalrijen onderaan.
- Houd per kolom één soort waarde aan: alle datums in hetzelfde formaat, getallen zonder eenheden of duizendtalscheidingstekens.
- Om een tabel te verwijderen selecteert u zijn verwijderknop in de lijst. Hiermee worden ook de opgeslagen gegevens verwijderd.
