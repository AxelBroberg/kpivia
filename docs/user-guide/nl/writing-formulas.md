# Formules schrijven

Formules in het analyseraster lijken op die in een spreadsheet. Deze pagina behandelt de basis; de [functiereferentie](function-reference.md) toont elke functie met een voorbeeld.

## De basis

| U wilt | Schrijf |
| --- | --- |
| Een kolom | `revenue`, of `[Net revenue]` wanneer de naam spaties, punten of symbolen bevat |
| Getallen en tekst | `12`, `0.5`, `"won"` (verdubbel een aanhalingsteken om er een op te nemen) |
| Waar, onwaar, leeg | `TRUE`, `FALSE`, `NULL` |
| Rekenen | `+ - * / ^`, en `5%` voor 0.05 |
| Tekst samenvoegen | `[First] & " " & [Last]` |
| Vergelijken | `= <> < <= > >=` |
| Tests combineren | `AND`, `OR`, `NOT` |

Functienamen zijn niet hoofdlettergevoelig. Delen door nul geeft een lege cel, geen fout, en vergelijken met een lege waarde geeft leeg (door filters als onwaar behandeld); test op leeg met `ISBLANK(x)`.

## Totalen

- `SUM(revenue)` telt de hele kolom op. `COUNT()` telt rijen.
- Voeg **BY** toe om een totaal per groep te krijgen terwijl elke rij behouden blijft: `SUM(revenue BY country)`. Dat maakt aandelen eenvoudig: `revenue / SUM(revenue BY country)` is het aandeel van elke rij in zijn land.
- `SUMIFS(revenue, status = "completed", country = "Sweden")` telt alleen de rijen op die aan elke voorwaarde voldoen. `COUNTIFS`, `AVERAGEIFS`, `MAXIFS` en `MINIFS` werken op dezelfde manier.

## Lopende totalen, rangen en vorige rijen

Functies die van de volgorde afhangen nemen **ORDER BY** en kunnen per groep opnieuw beginnen met **BY**:

```
RUNNING_SUM(revenue ORDER BY month BY country)
RANK(revenue BY country)
LAG(revenue, 1 ORDER BY month)
```

`RANK(...) <= 3` behoudt de top drie per groep wanneer het in een filter wordt gebruikt.

## Groepen maken

```
IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")
BUCKET(revenue, 0, 100, 500)
QUANTILE_BUCKET(revenue, 4)
TOP_N_OTHER(customer, 10, SUM(revenue))
```

`IFS` neemt de eerste test die waar is; sluit af met `TRUE` voor "al het overige". `BUCKET` maakt banden uit grenswaarden en `QUANTILE_BUCKET` splitst in even grote groepen. Het dialoogvenster **In groepen indelen** doet hetzelfde zonder formule.

## Datums en perioden

`DATE_TRUNC`, `DATEADD`, `DATEDIFF`, `TODAY` en de functies `START_OF_*` en `END_OF_*` verwerken datums. Voor periodevergelijkingen zijn er `YTD`, `QTD` en `MTD` (totaal sinds het begin van het jaar, kwartaal of de maand), `YOY`, `QOQ`, `MOM` en `WOW` (dezelfde periode een jaar, kwartaal, maand of week eerder) en hun `*_PCT`-versies die de verandering als fractie geven. Groepeer bij grote tabellen eerst per periode zodat ze snel blijven. Niet elke database ondersteunt elk datumonderdeel; is een functie niet beschikbaar op uw gegevensbron, dan meldt Kpivia dat.

## Goede gewoonten

- Geef nieuwe kolommen een duidelijke naam ("Aandeel van omzet per land") zodat de stappenlijst als een verhaal leest.
- Bouw in kleine stappen: voeg één kolom toe, controleer die en ga dan naar de volgende.
- Is een formule traag op een grote tabel, groepeer dan eerst en reken op het gegroepeerde resultaat.
