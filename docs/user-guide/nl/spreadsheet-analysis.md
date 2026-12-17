# Gegevens analyseren zoals in een spreadsheet

Met het **analyseraster** werkt u met queryresultaten zoals u in een spreadsheet zou doen: sorteren, filteren, formulekolommen toevoegen, totaliseren per groep, waarden in banden indelen en draaien. Elke actie wordt een **stap** in een zichtbare lijst, zodat u kunt zien hoe de cijfers zijn gemaakt, een stap kunt wijzigen, uitschakelen of ongedaan maken. Uw oorspronkelijke gegevens worden nooit gewijzigd.

::: tip Wat u nodig hebt
- De rol **Analyst** of hoger en minstens één [model](concepts.md#model), of gebruik de ingebouwde voorbeeldorders om te oefenen.
- Het adres van het raster: uw Kpivia-adres gevolgd door `/analysis`. In uw installatie kan het ook vanuit het menu of het commandopalet (**Ctrl K**) gekoppeld zijn.
:::

## Uw uitgangsgegevens kiezen

1. Open het analyseraster. Vink onder **Dimensies** de velden aan waarop u wilt splitsen, bijvoorbeeld **Country** en **Sales channel**. Vink onder **Metrieken** de getallen aan, bijvoorbeeld **Revenue** en **Orders**.
2. Selecteer **Openen in het raster**.

![Dimensies en metrieken kiezen om mee te beginnen](../images/en/18-analysis-start.png)

Het raster vult zich met één rij per combinatie. Kolomnamen tonen het model en het veld, zoals `orders.country`. De regel onder het raster vertelt hoeveel rijen er zijn, en een lang resultaat wordt pagina voor pagina getoond (**Vorige pagina**, **Volgende pagina**). Om dingen uit te proberen zonder gegevensbron selecteert u **De voorbeeldorders proberen**. **Gegevens wijzigen** gaat terug naar de keuze hierboven.

![Het raster met land, kanaal, omzet en orders](../images/en/19-analysis-grid.png)

Klik op een cel of sleep over meerdere cellen om ze te selecteren; de regel onder het raster toont het aantal geselecteerde rijen en hun som, en kopiëren geeft u de geselecteerde rijen om in een spreadsheet te plakken.

## Werken met stappen

De knoppen boven het raster voegen stappen toe. Elke knop opent een klein dialoogvenster; selecteer **Stap toevoegen** om het toe te passen. De lijst **Stappen** rechts legt alles vast: gebruik de pijlen om te herordenen, het selectievakje om een stap over te slaan, het potlood om hem te bewerken en de prullenbak om hem te verwijderen. **Ongedaan maken** en **Opnieuw** gaan een stap terug en vooruit.

### Filter

**Filter** behoudt alleen rijen die overeenkomen: kies een kolom, een voorwaarde (*is*, *is niet*, *is groter dan*, *is minstens*, *is kleiner dan*, *is hoogstens*, *bevat*, *is leeg*, *is niet leeg*) en een waarde. Na een groepering behoudt een filter alleen de groepen die slagen.

### Groeperen en samenvatten

**Groeperen en samenvatten** totaliseert uw gegevens per groep, als de snelle neef van een draaitabel.

1. Vink de kolom(men) aan om op te **Groeperen op**, bijvoorbeeld **orders.country**.
2. Kies onder **Berekenen** wat u totaliseert: Som, Gemiddelde, Aantal, Aantal unieke, Minimum, Maximum of Mediaan, en van welke kolom. Met **Nog een toevoegen** voegt u er meer toe.
3. Vink **Een rij met het eindtotaal toevoegen** aan als u onderaan een totaal wilt.
4. Stel onder **Alleen groepen behouden waar** een drempel in, zoals *is groter dan* 36 000, om alleen de groepen te tonen die ertoe doen.

![Omzet groeperen per land](../images/en/22-group-sum.png)

### In groepen indelen (banden en niveaus)

**In groepen indelen** maakt van een getal benoemde banden, zoals kleine, middelgrote en grote orders:

- **Bij eigen drempels**: typ grenzen zoals `100, 500` voor *onder 100*, *100 tot 500* en *500 en hoger*;
- **Intervallen van gelijke breedte**: banden van dezelfde breedte;
- **Even grote groepen (kwantielen)**: bijvoorbeeld kwartielen, elk met evenveel rijen;
- **Eigen niveaus (IF-stijl)**: schrijf elke voorwaarde zelf (`[Revenue] >= 1000`) en geef er een label aan; het eerste passende niveau wint.

U kunt de band alleen als nieuwe kolom toevoegen, of elke band meteen totaliseren. **Groepen van waarden maken** (in het menu van een kolom) combineert tekstwaarden, bijvoorbeeld meerdere landen tot "Noordse landen".

### Top N

**Top N** behoudt de hoogste of laagste rijen, over het geheel of binnen elke groep (de top drie klanten per land), en kan de rest samenvoegen als **Overig**.

### Draaitabel

**Draaitabel** zet één veld langs de zijkant en een ander bovenaan, met een samenvatting in het midden.

1. Selecteer **Draaitabel**.
2. Sleep velden naar **Rijen** en **Kolommen**, of gebruik **Toevoegen aan Rijen** en **Toevoegen aan Kolommen** als u liever menu's gebruikt.
3. Kies onder **Waarden** de samenvatting (Som, Gemiddelde, …) en of u waarden toont zoals ze zijn of als percentage van rij, kolom of totaal. **Waarde toevoegen** toont er meer dan één.
4. Laat **Totalen toevoegen** aangevinkt voor totalen per rij en kolom.

![Het dialoogvenster Draaitabel met landen verticaal en kanalen horizontaal](../images/en/20-pivot-dialog.png)

![Het resultaat van de draaitabel](../images/en/21-pivot-result.png)

Zou een draaitabel te veel kolommen krijgen, dan toont Kpivia de eerste en zegt hoeveel er zijn weggelaten; kies een veld met minder waarden.

## Een formulekolom toevoegen

Typ een naam onder **Nieuwe kolom** en een formule in het vak **Formule**, en druk daarna op **Enter** of selecteer **Kolom toevoegen**. De balk vertelt u direct als er iets mis is en waar. Bijvoorbeeld het aandeel van elk land in de totale omzet na groeperen en samenvatten:

```
[Sum orders.revenue] / SUM([Sum orders.revenue])
```

![Een formule voor het aandeel van elk land in het totaal](../images/en/23-formula.png)

**Functies** opent de lijst met alle functies met voorbeelden; de volledige lijst staat in de [functiereferentie](function-reference.md) en de regels in [Formules schrijven](writing-formulas.md). Het menu van een kolom (de pijl naast de naam) biedt ook sorteren, **Filteren…**, **Groeperen en samenvatten…**, **Snelle berekening** en **Kolom verbergen**.

### Snelle berekeningen

**Snelle berekening** in het menu van een kolom voegt veelvoorkomende berekeningen toe zonder formule: lopend totaal, percentage van het totaal, verschil met vorige, verandering ten opzichte van vorige, rangorde, voortschrijdend gemiddelde, jaar tot nu toe en verandering ten opzichte van vorig jaar. Kies bij berekeningen die van de volgorde afhangen (lopend totaal, vorige rij) waarop u **Rijen ordenen op**, bijvoorbeeld de datum, en eventueel **Opnieuw beginnen bij elke** groep.

## Zien hoe het wordt berekend

Elke stap wordt in gewone taal getoond in de lijst **Stappen**, en **SQL tonen** onder het raster toont de gecompileerde SQL en waar die is uitgevoerd. Gevoelige gegevens blijven beschermd: u ziet altijd alleen wat uw gegevensbeleid toestaat.

![Het resultaat met zijn lijst met stappen](../images/en/24-analysis-steps.png)

**Stappen kopiëren als JSON** kopieert de stappen, bijvoorbeeld om met een collega of een beheerder te delen.

## Een analyse opslaan en opnieuw openen

1. Selecteer **Opslaan**, geef de analyse een **Naam** en sla op. Dit bewaart de stappen, nooit de resultaten, en elke keer opslaan voegt een versie toe.
2. Selecteer later **Openen** om uw opgeslagen analyses te vinden en die welke met u zijn gedeeld. Kies **Opslaan als nieuwe analyse** om een kopie af te splitsen.

![Een analyse opslaan](../images/en/25-save-analysis.png)

Wie een opgeslagen analyse opent, ziet alleen de gegevens die hij of zij mag zien, dus een analyse delen onthult nooit meer dan zou moeten.

## Als er iets misgaat

| Wat u ziet | Wat u doet |
| --- | --- |
| *Er is geen kolom met de naam …* in de formulebalk | Controleer de naam aan de hand van de kolomkoppen; gebruik `[vierkante haken]` voor namen met spaties, punten of symbolen. Na groeperen en samenvatten hebben de totalen nieuwe namen zoals `Sum orders.revenue`. |
| *Stap mislukt* in de lijst | Open de stap met het potlood, corrigeer hem of schakel hem uit met het selectievakje. |
| *Nog geen modellen* | Er bestaat geen model om mee te beginnen. Gebruik de voorbeeldorders, of vraag een editor er een te maken. |
| Sommige cellen tonen fouten of zijn leeg | Delen door nul en onbekende waarden geven lege cellen, geen fouten. Gebruik `ISBLANK(x)` om op leeg te testen. |
| Draaitabelkolommen worden afgekapt | Kies een kolom met minder verschillende waarden. |
