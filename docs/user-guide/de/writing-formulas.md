# Formeln schreiben

Formeln im Analyse-Grid sehen aus wie die in einer Tabellenkalkulation. Diese Seite behandelt die Grundlagen; die [Funktionsreferenz](function-reference.md) listet jede Funktion mit einem Beispiel auf.

## Die Grundlagen

| Sie möchten | Schreiben Sie |
| --- | --- |
| Eine Spalte | `revenue`, oder `[Net revenue]`, wenn der Name Leerzeichen, Punkte oder Symbole enthält |
| Zahlen und Text | `12`, `0.5`, `"won"` (ein Anführungszeichen verdoppeln, um eines einzuschließen) |
| Wahr, falsch, leer | `TRUE`, `FALSE`, `NULL` |
| Rechnen | `+ - * / ^`, und `5%` für 0.05 |
| Text verbinden | `[First] & " " & [Last]` |
| Vergleichen | `= <> < <= > >=` |
| Tests kombinieren | `AND`, `OR`, `NOT` |

Bei Funktionsnamen wird nicht zwischen Groß- und Kleinschreibung unterschieden. Eine Division durch null ergibt eine leere Zelle, keinen Fehler, und der Vergleich mit einem leeren Wert ergibt leer (von Filtern als falsch behandelt); auf leer prüfen Sie mit `ISBLANK(x)`.

## Summen

- `SUM(revenue)` summiert die ganze Spalte. `COUNT()` zählt Zeilen.
- Fügen Sie **BY** hinzu, um eine Summe pro Gruppe zu erhalten und dabei jede Zeile zu behalten: `SUM(revenue BY country)`. Das macht Anteile einfach: `revenue / SUM(revenue BY country)` ist der Anteil jeder Zeile an ihrem Land.
- `SUMIFS(revenue, status = "completed", country = "Sweden")` summiert nur die Zeilen, die jede Bedingung erfüllen. `COUNTIFS`, `AVERAGEIFS`, `MAXIFS` und `MINIFS` funktionieren genauso.

## Laufende Summen, Ränge und vorherige Zeilen

Funktionen, die von der Reihenfolge abhängen, nehmen **ORDER BY** und können mit **BY** pro Gruppe neu beginnen:

```
RUNNING_SUM(revenue ORDER BY month BY country)
RANK(revenue BY country)
LAG(revenue, 1 ORDER BY month)
```

`RANK(...) <= 3` behält in einem Filter die besten drei pro Gruppe.

## Gruppen bilden

```
IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")
BUCKET(revenue, 0, 100, 500)
QUANTILE_BUCKET(revenue, 4)
TOP_N_OTHER(customer, 10, SUM(revenue))
```

`IFS` nimmt den ersten Test, der wahr ist; schließen Sie mit `TRUE` für „alles andere“. `BUCKET` bildet Klassen aus Grenzwerten, und `QUANTILE_BUCKET` teilt in gleich große Gruppen. Der Dialog **In Gruppen einteilen** macht dasselbe ohne Formel.

## Datumswerte und Zeiträume

`DATE_TRUNC`, `DATEADD`, `DATEDIFF`, `TODAY` und die Funktionen `START_OF_*` und `END_OF_*` behandeln Datumswerte. Für Zeitraumvergleiche gibt es `YTD`, `QTD` und `MTD` (Summe seit Beginn des Jahres, Quartals oder Monats), `YOY`, `QOQ`, `MOM` und `WOW` (derselbe Zeitraum ein Jahr, Quartal, Monat oder eine Woche früher) und ihre `*_PCT`-Versionen, die die Veränderung als Bruchteil angeben. Gruppieren Sie bei großen Tabellen zuerst nach dem Zeitraum, damit diese schnell bleiben. Nicht jede Datenbank unterstützt jeden Datumsteil; ist eine Funktion für Ihre Datenquelle nicht verfügbar, sagt Kpivia das.

## Gute Gewohnheiten

- Benennen Sie neue Spalten klar („Anteil am Umsatz des Landes“), damit die Schrittliste sich wie eine Geschichte liest.
- Arbeiten Sie in kleinen Schritten: eine Spalte hinzufügen, prüfen, dann die nächste.
- Ist eine Formel bei einer großen Tabelle langsam, gruppieren Sie zuerst und rechnen Sie auf dem gruppierten Ergebnis.
