# Skriva formler

Formler i analysrutnätet ser ut som de i ett kalkylblad. Den här sidan går igenom grunderna; [funktionsreferensen](function-reference.md) listar varje funktion med ett exempel.

## Grunderna

| Du vill ha         | Skriv                                                                            |
| ------------------ | -------------------------------------------------------------------------------- |
| En kolumn          | `revenue`, eller `[Net revenue]` när namnet har mellanslag, punkter eller tecken |
| Tal och text       | `12`, `0.5`, `"won"` (dubbla ett citattecken för att ta med det)                 |
| Sant, falskt, tomt | `TRUE`, `FALSE`, `NULL`                                                          |
| Räkna              | `+ - * / ^`, och `5%` för 0,05                                                   |
| Foga ihop text     | `[First] & " " & [Last]`                                                         |
| Jämföra            | `= <> < <= > >=`                                                                 |
| Kombinera test     | `AND`, `OR`, `NOT`                                                               |

Funktionsnamn är inte skiftlägeskänsliga. Division med noll ger en tom cell, inte ett fel, och jämförelse med ett tomt värde ger tomt (behandlas som falskt av filter); testa om något är tomt med `ISBLANK(x)`.

## Summor

- `SUM(revenue)` summerar hela kolumnen. `COUNT()` räknar rader.
- Lägg till **BY** för en summa per grupp med alla rader kvar: `SUM(revenue BY country)`. Det gör andelar enkla: `revenue / SUM(revenue BY country)` är varje rads andel av sitt land.
- `SUMIFS(revenue, status = "completed", country = "Sweden")` summerar bara rader som uppfyller alla villkor. `COUNTIFS`, `AVERAGEIFS`, `MAXIFS` och `MINIFS` fungerar likadant.

## Löpande summor, rangordning och föregående rader

Funktioner som beror på ordning tar **ORDER BY** och kan börja om per grupp med **BY**:

```
RUNNING_SUM(revenue ORDER BY month BY country)
RANK(revenue BY country)
LAG(revenue, 1 ORDER BY month)
```

`RANK(...) <= 3` i ett filter behåller de tre främsta per grupp.

## Skapa grupper

```
IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")
BUCKET(revenue, 0, 100, 500)
QUANTILE_BUCKET(revenue, 4)
TOP_N_OTHER(customer, 10, SUM(revenue))
```

`IFS` tar första testet som är sant; avsluta med `TRUE` för "allt annat". `BUCKET` gör band av gränser och `QUANTILE_BUCKET` delar i lika stora grupper. Dialogen **Till grupper** gör samma sak utan formel.

## Datum och perioder

`DATE_TRUNC`, `DATEADD`, `DATEDIFF`, `TODAY` samt `START_OF_*` och `END_OF_*` hanterar datum. För periodjämförelser finns `YTD`, `QTD` och `MTD` (summa sedan årets, kvartalets eller månadens början), `YOY`, `QOQ`, `MOM` och `WOW` (samma period ett år, kvartal, månad eller vecka tidigare) och deras `*_PCT`-varianter som ger förändringen som en bråkdel. På stora tabeller grupperar du först per period så att de går snabbt. Inte alla databaser stöder alla datumdelar; om en funktion saknas på din datakälla säger Kpivia det.

## Bra vanor

- Ge nya kolumner tydliga namn ("Andel av landets intäkter") så att stegen läses som en berättelse.
- Bygg i små steg: lägg till en kolumn, kontrollera den, och ta sedan nästa.
- Om en formel är långsam på en stor tabell grupperar du först och räknar på det grupperade resultatet.
