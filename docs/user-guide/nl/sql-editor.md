# SQL schrijven in de SQL-editor

De SQL-editor is voor mensen die SQL kennen. U schrijft een query tegen een gegevensbron, voert die uit en ziet het resultaat als grafiek of tabel. Queries kunnen alleen lezen: alles wat gegevens zou wijzigen, wordt geweigerd.

::: tip Wat u nodig hebt
De rol **Editor** (het recht om SQL uit te voeren) en toegang tot minstens één gegevensbron. Ontbreekt de optie **SQL**, vraag het dan uw beheerder.
:::

## Een query uitvoeren

1. Selecteer **Documenten**, maak een document (of open er een) en kies **Query’s bewerken…**. Voeg een query toe en schakel die over naar **SQL**.
2. Kies de **Gegevensbron**.
3. Typ uw query. Het tabblad **Schema** links toont de tabellen; vouw er een uit om de kolommen te zien. Automatisch aanvullen stelt tabel- en kolomnamen voor terwijl u typt.
4. Selecteer **Uitvoeren** of druk op **Ctrl Enter** (**Cmd Enter** op een Mac). Om slechts een deel van de tekst uit te voeren, selecteert u dat eerst en kiest u **Selectie uitvoeren**.
5. Selecteer **Annuleren** om een query te stoppen die te lang duurt. **Opmaken** maakt de SQL netjes.

![De SQL-editor met een query en bijbehorende grafiek](../images/en/10-sql-editor.png)

Onder de editor ziet u het aantal rijen en de verstreken tijd. *Uit cache* betekent dat het antwoord afkomstig is van een recente identieke query. *Rijlimiet bereikt* betekent dat het resultaat is afgekapt: voeg een `LIMIT` of een strengere `WHERE` toe.

De editor werkt met alleen het toetsenbord: druk op **Escape** en daarna op **Tab** om hem te verlaten.

## Variabelen

Zet een naam tussen dubbele accolades om van een waarde een invoer te maken, bijvoorbeeld `WHERE country = {{country}}`. Onder de editor verschijnt een vak **Variabelen** met één veld per variabele. Kies het type (**Tekst**, **Getal** of **Datum**), voer een waarde in en voer de query opnieuw uit met een andere waarde wanneer u wilt.

![Een query met een variabele voor land, ingesteld op Noorwegen](../images/en/13-sql-variables.png)

Waarden worden veilig ingevoegd als één literal van het gekozen type, zodat een waarde nooit de structuur van de query kan wijzigen. Laat u een variabele leeg, dan wordt u gevraagd die in te vullen.

## Geschiedenis

Het tabblad **Geschiedenis** toont de queries die u hebt uitgevoerd, de nieuwste eerst, met of elke query is geslaagd, mislukt, geannuleerd of op een time-out is uitgelopen. Selecteer een item om de SQL ervan opnieuw in de editor te laden.

![De geschiedenis van uw queries](../images/en/14-sql-history.png)

## Fragmenten

Het tabblad **Fragmenten** bevat beginpunten zoals *Aantal rijen*, *Groeperen en tellen* en *Nieuwste rijen*. Om een eigen query te bewaren typt u een naam en selecteert u **De query als fragment opslaan**. Fragmenten worden in uw browser bewaard, dus ze worden niet met collega's gedeeld en blijven achter als u van computer wisselt. Verwijder er een met de verwijderknop.

## Goede gewoonten

- Filter en beperk altijd. Grote tabellen zijn traag en de editor stopt toch bij de rijlimiet.
- Om een antwoord te delen bouwt u het in de [querybouwer](asking-questions.md) en slaat u het op als vraag; de SQL-editor is om te verkennen.
- Geef de voorkeur aan de [querybouwer](asking-questions.md) als er een model is: definities zoals "omzet" blijven voor iedereen hetzelfde.
- Zet nooit wachtwoorden of persoonsgegevens in een query of fragment; de geschiedenis wordt bewaard.

## Als er iets misgaat

| Wat u ziet | Wat u doet |
| --- | --- |
| *U hebt geen toestemming om SQL uit te voeren* | Vraag om de rol Editor. |
| *Geen tabellen gevonden* | Het schema is niet gesynchroniseerd. Vraag een bronbeheerder **Schema synchroniseren** te selecteren. |
| Een fout waarin een kolom of tabel wordt genoemd | Controleer de spelling aan de hand van het tabblad **Schema**; namen kunnen in uw database hoofdlettergevoelig zijn. |
| *De query is geannuleerd* of een time-out | Beperk de query, of vraag uw beheerder of een [extract](concepts.md) haar snel kan maken. |
