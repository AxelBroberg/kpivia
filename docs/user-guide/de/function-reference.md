# Funktionsreferenz für Formeln

Hier stehen alle Funktionen, die Sie in der Formelleiste des Analyse-Grids und in den Schritt-Dialogen verwenden können. Bei den Namen wird nicht zwischen Groß- und Kleinschreibung unterschieden. Spalten werden als `revenue` geschrieben, oder als `[Net revenue]`, wenn der Name Leerzeichen oder Symbole enthält. Wie Formeln in eine Analyse passen, steht unter [Analyse wie in einer Tabellenkalkulation](spreadsheet-analysis.md).

::: info
Diese Seite wird aus der Funktionsliste der laufenden Engine erzeugt; bearbeiten Sie sie nicht von Hand. Die Parameternamen in den Signaturen und die Beispiele bleiben unübersetzt.
:::

## Summen und Gruppen

### AVERAGEIFS

`AVERAGEIFS(values, condition1, [condition2, ...])`

Durchschnitt der Werte für Zeilen, die jede Bedingung erfüllen.

Beispiel: `AVERAGEIFS(values, status = "won", [condition2, ...])`

### AVG

`AVG(values [BY group, ...])`

Durchschnitt der Werte.

Beispiel: `AVG(revenue)`

### COUNT

`COUNT([values] [BY group, ...])`

Anzahl der Zeilen oder, wenn eine Spalte angegeben wird, der nicht leeren Werte.

Beispiel: `COUNT()`

### COUNTD

`COUNTD(values [BY group, ...])`

Anzahl der verschiedenen Werte. Nur in Gruppierungsschritten.

Beispiel: `COUNTD(revenue)`

### COUNTIFS

`COUNTIFS(condition1, [condition2, ...])`

Anzahl der Zeilen, die jede Bedingung erfüllen.

Beispiel: `COUNTIFS(status = "won", [condition2, ...])`

### MAX

`MAX(values [BY group, ...])`

Größter Wert.

Beispiel: `MAX(revenue)`

### MAXIFS

`MAXIFS(values, condition1, [condition2, ...])`

Größter Wert unter den Zeilen, die jede Bedingung erfüllen.

Beispiel: `MAXIFS(values, status = "won", [condition2, ...])`

### MEDIAN

`MEDIAN(values [BY group, ...])`

Mittlerer Wert. Nur in Gruppierungsschritten.

Beispiel: `MEDIAN(revenue)`

### MIN

`MIN(values [BY group, ...])`

Kleinster Wert.

Beispiel: `MIN(revenue)`

### MINIFS

`MINIFS(values, condition1, [condition2, ...])`

Kleinster Wert unter den Zeilen, die jede Bedingung erfüllen.

Beispiel: `MINIFS(values, status = "won", [condition2, ...])`

### SUM

`SUM(values [BY group, ...])`

Summe der Werte.

Beispiel: `SUM(revenue)`

### SUMIFS

`SUMIFS(values, condition1, [condition2, ...])`

Summe der Werte für Zeilen, die jede Bedingung erfüllen.

Beispiel: `SUMIFS(values, status = "won", [condition2, ...])`

### SUMPRODUCT

`SUMPRODUCT(a, b [BY group, ...])`

Summe der Produkte zweier Spalten, etwa Preis mal Menge.

Beispiel: `SUMPRODUCT(price, qty)`

### WEIGHTED_AVG

`WEIGHTED_AVG(values, weights)`

Durchschnitt der Werte, gewichtet mit einer anderen Spalte. Nur in Gruppierungsschritten.

Beispiel: `WEIGHTED_AVG(price, qty)`

## Datum

### DATE_TRUNC

`DATE_TRUNC(date, "month")`

Rundet ein Datum ab auf den Beginn eines Tages, einer Woche (Montag), eines Monats, Quartals oder Jahres.

Beispiel: `DATE_TRUNC(order_date, "month")`

### DATEADD

`DATEADD(date, amount, "day")`

Addiert (oder subtrahiert, mit einer negativen Zahl) Tage, Monate und so weiter. Monatsenden werden berücksichtigt.

### DATEDIFF

`DATEDIFF(start, end, "day")`

Ganze Einheiten zwischen zwei Datumswerten (Ende minus Start). Einheiten: day, month, quarter, year.

Beispiel: `DATEDIFF(signup_date, order_date, "day")`

### DAY

`DAY(date)`

Der Tag des Monats.

### END_OF_QUARTER

`END_OF_QUARTER(date)`

Der letzte Tag des Quartals des Datums.

### END_OF_WEEK

`END_OF_WEEK(date)`

Der Sonntag der Woche des Datums.

### END_OF_YEAR

`END_OF_YEAR(date)`

Der letzte Tag des Jahres des Datums.

### EOMONTH

`EOMONTH(date, [months])`

Der letzte Tag des Monats, optional einige Monate entfernt.

### HOUR

`HOUR(date)`

Die Stunde (0 bis 23) eines Zeitstempels.

### ISWEEKEND

`ISWEEKEND(date)`

Wahr für Samstag und Sonntag.

### MONTH

`MONTH(date)`

Der Monat (1 bis 12) eines Datums.

### QUARTER

`QUARTER(date)`

Das Quartal (1 bis 4) eines Datums.

### START_OF_MONTH

`START_OF_MONTH(date)`

Der erste Tag des Monats des Datums.

### START_OF_QUARTER

`START_OF_QUARTER(date)`

Der erste Tag des Quartals des Datums.

### START_OF_WEEK

`START_OF_WEEK(date)`

Der Montag der Woche des Datums.

### START_OF_YEAR

`START_OF_YEAR(date)`

Der erste Tag des Jahres des Datums.

### TODAY

`TODAY()`

Das heutige Datum, genommen beim Ausführen der Abfrage.

Beispiel: `DATEDIFF(order_date, TODAY(), "day")`

### WEEK

`WEEK(date)`

Die ISO-Wochennummer.

### WEEKDAY

`WEEKDAY(date)`

Der Wochentag, Montag = 1 bis Sonntag = 7.

### YEAR

`YEAR(date)`

Das Jahr eines Datums.

## Logik

### AND

`AND(condition1, condition2, ...)`

Wahr, wenn jede Bedingung wahr ist.

### BETWEEN

`BETWEEN(value, low, high)`

Wahr, wenn ein Wert zwischen zwei Grenzen liegt, beide eingeschlossen.

Beispiel: `BETWEEN(revenue, 100, 500)`

### COALESCE

`COALESCE(value1, value2, ...)`

Der erste Wert, der nicht leer ist.

### IF

`IF(condition, then, [else])`

Ein Wert, wenn eine Bedingung wahr ist, ein anderer, wenn nicht.

Beispiel: `IF(revenue > 1000, "big", "small")`

### IFERROR

`IFERROR(value, fallback)`

Der Wert oder ein Ersatzwert, wenn er leer ist. Eine Division durch null ist bereits leer, daher deckt dies sie ebenfalls ab.

Beispiel: `IFERROR(profit / revenue, 0)`

### IFS

`IFS(condition1, value1, [condition2, value2, ...])`

Der Wert der ersten Bedingung, die wahr ist. Mit TRUE abschließen für „alles andere“.

Beispiel: `IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")`

### IN

`IN(value, option1, option2, ...)`

Wahr, wenn der Wert einer der Optionen entspricht.

Beispiel: `IN(country, "SE", "NO", "DK")`

### ISBLANK

`ISBLANK(value)`

Wahr, wenn der Wert leer (NULL) ist.

### ISNOTBLANK

`ISNOTBLANK(value)`

Wahr, wenn der Wert nicht leer ist.

### NOT

`NOT(condition)`

Kehrt eine Bedingung um.

### NOT_IN

`NOT_IN(value, option1, option2, ...)`

Wahr, wenn der Wert keiner der Optionen entspricht.

Beispiel: `NOT_IN(country, "SE", "NO", "DK")`

### NULLIF

`NULLIF(value, other)`

Leer, wenn die beiden Werte gleich sind, sonst der erste.

Beispiel: `NULLIF(status, "unknown")`

### OR

`OR(condition1, condition2, ...)`

Wahr, wenn irgendeine Bedingung wahr ist.

### SWITCH

`SWITCH(value, match1, result1, [match2, result2, ...], [default])`

Gleicht einen Wert mit einer Liste ab und liefert das Ergebnis des ersten Treffers oder einen Standardwert.

Beispiel: `SWITCH(country, "SE", "Nordics", "NO", "Nordics", "Other")`

### XOR

`XOR(condition1, condition2)`

Wahr, wenn genau eine von zwei Bedingungen wahr ist.

## Nachschlagen

### XLOOKUP

`XLOOKUP(value, keys, results, [if_missing])`

Findet die Zeile, deren Schlüssel einem Wert entspricht, und liefert daraus eine andere Spalte, wie XLOOKUP in Excel über dieselben Daten. Passen mehrere Zeilen, wird das größte Ergebnis verwendet.

Beispiel: `XLOOKUP(region, region, budget)`

## Mathematik

### ABS

`ABS(number)`

Absolutwert.

### ACOS

`ACOS(number)`

Arkuskosinus, in Bogenmaß.

### ASIN

`ASIN(number)`

Arkussinus, in Bogenmaß.

### ATAN

`ATAN(number)`

Arkustangens, in Bogenmaß.

### CEILING

`CEILING(number)`

Rundet auf eine ganze Zahl auf.

### CLAMP

`CLAMP(number, low, high)`

Hält eine Zahl zwischen einer unteren und einer oberen Grenze.

Beispiel: `CLAMP(score, 0, 100)`

### COS

`COS(number)`

Kosinus eines Winkels im Bogenmaß.

### DEGREES

`DEGREES(number)`

Bogenmaß in Grad.

### EXP

`EXP(number)`

e hoch einer Potenz.

### FLOOR

`FLOOR(number)`

Rundet auf eine ganze Zahl ab.

### GREATEST

`GREATEST(value1, value2, ...)`

Der größte von mehreren Werten; leere Werte werden ignoriert.

Beispiel: `GREATEST(revenue, 100)`

### INT

`INT(number)`

Rundet auf eine ganze Zahl ab.

### ISEVEN

`ISEVEN(number)`

Wahr für gerade ganze Zahlen.

### ISODD

`ISODD(number)`

Wahr für ungerade ganze Zahlen.

### LEAST

`LEAST(value1, value2, ...)`

Der kleinste von mehreren Werten; leere Werte werden ignoriert.

Beispiel: `LEAST(revenue, 100)`

### LN

`LN(number)`

Natürlicher Logarithmus.

### LOG

`LOG(number, [base])`

Logarithmus zu einer Basis (standardmäßig 10).

### LOG10

`LOG10(number)`

Logarithmus zur Basis 10.

### MOD

`MOD(number, divisor)`

Der Rest nach der Division. Leer bei Division durch null.

Beispiel: `MOD(order_no, 2)`

### PI

`PI()`

Die Zahl Pi.

### POWER

`POWER(number, exponent)`

Eine Zahl hoch einer Potenz. Dasselbe wie ^.

### RADIANS

`RADIANS(number)`

Grad in Bogenmaß.

### ROUND

`ROUND(number, [decimals])`

Rundet auf eine Anzahl von Dezimalstellen (standardmäßig 0).

Beispiel: `ROUND(revenue / orders, 2)`

### SAFE_DIVIDE

`SAFE_DIVIDE(number, divisor)`

Dividiert und liefert leer statt eines Fehlers, wenn der Divisor null ist. Der Operator / tut dies bereits.

### SIGN

`SIGN(number)`

-1, 0 oder 1 je nach Vorzeichen der Zahl.

### SIN

`SIN(number)`

Sinus eines Winkels im Bogenmaß.

### SQRT

`SQRT(number)`

Quadratwurzel.

### SQUARE

`SQUARE(number)`

Eine Zahl mal sich selbst.

### TAN

`TAN(number)`

Tangens eines Winkels im Bogenmaß.

### TRUNC

`TRUNC(number)`

Schneidet die Dezimalstellen ab, ohne zu runden.

### ZN

`ZN(number)`

Die Zahl oder 0, wenn sie leer ist.

Beispiel: `ZN(revenue) - ZN(cost)`

## Zeitraumberechnungen

### COHORT_INDEX

`COHORT_INDEX(cohort_start, date, ["month"])`

Wie viele volle Zeiträume ein Datum nach dem Start seiner Kohorte liegt. Kombinieren Sie es mit MIN(date BY customer), um das erste Datum jedes Kunden zu erhalten.

Beispiel: `COHORT_INDEX(MIN(order_date BY customer), order_date)`

### MOM

`MOM(values, date, ["month"])`

Die Summe für den Vormonat. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `MOM(revenue, order_date)`

### MOM_PCT

`MOM_PCT(values, date, ["month"])`

Veränderung gegenüber dem Vormonat als Bruchteil: 0,1 bedeutet 10 % mehr. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `MOM_PCT(revenue, order_date)`

### MTD

`MTD(values, date [BY group, ...])`

Summe seit Monatsbeginn, bis einschließlich des Datums jeder Zeile.

Beispiel: `MTD(revenue, order_date)`

### QOQ

`QOQ(values, date, ["quarter"])`

Die Summe für das Vorquartal. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `QOQ(revenue, order_date)`

### QOQ_PCT

`QOQ_PCT(values, date, ["quarter"])`

Veränderung gegenüber dem Vorquartal als Bruchteil: 0,1 bedeutet 10 % mehr. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `QOQ_PCT(revenue, order_date)`

### QTD

`QTD(values, date [BY group, ...])`

Summe seit Quartalsbeginn, bis einschließlich des Datums jeder Zeile.

Beispiel: `QTD(revenue, order_date)`

### WOW

`WOW(values, date, ["week"])`

Die Summe für die Vorwoche. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `WOW(revenue, order_date)`

### WOW_PCT

`WOW_PCT(values, date, ["week"])`

Veränderung gegenüber der Vorwoche als Bruchteil: 0,1 bedeutet 10 % mehr. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `WOW_PCT(revenue, order_date)`

### YOY

`YOY(values, date, ["month"])`

Die Summe für denselben Zeitraum ein Jahr zuvor. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `YOY(revenue, order_date)`

### YOY_PCT

`YOY_PCT(values, date, ["month"])`

Veränderung gegenüber demselben Zeitraum ein Jahr zuvor als Bruchteil: 0,1 bedeutet 10 % mehr. Zeilen werden nach Zeitraum zugeordnet; gruppieren Sie daher zuerst nach diesem Zeitraum, um das schnellste Ergebnis zu erhalten.

Beispiel: `YOY_PCT(revenue, order_date)`

### YTD

`YTD(values, date [BY group, ...])`

Summe seit Jahresbeginn, bis einschließlich des Datums jeder Zeile.

Beispiel: `YTD(revenue, order_date)`

## Statistik

### COEFFICIENT_OF_VARIATION

`COEFFICIENT_OF_VARIATION(values)`

Standardabweichung geteilt durch den Mittelwert. Nur in Gruppierungsschritten.

Beispiel: `COEFFICIENT_OF_VARIATION(revenue)`

### CORREL

`CORREL(y, x)`

Korrelation zweier Spalten, von -1 bis 1. Nur in Gruppierungsschritten.

Beispiel: `CORREL(revenue, ad_spend)`

### COUNTBLANK

`COUNTBLANK(values)`

Anzahl der leeren Werte. Nur in Gruppierungsschritten.

Beispiel: `COUNTBLANK(revenue)`

### COVAR

`COVAR(y, x)`

Stichprobenkovarianz zweier Spalten. Nur in Gruppierungsschritten.

Beispiel: `COVAR(revenue, ad_spend)`

### INTERCEPT

`INTERCEPT(y, x)`

Wo die beste Gerade von y über x die y-Achse bei x = 0 schneidet. Nur in Gruppierungsschritten.

Beispiel: `INTERCEPT(revenue, ad_spend)`

### RSQ

`RSQ(y, x)`

R-Quadrat: wie viel von y eine Gerade über x erklärt, 0 bis 1. Nur in Gruppierungsschritten.

Beispiel: `RSQ(revenue, ad_spend)`

### SLOPE

`SLOPE(y, x)`

Steigung der besten Geraden von y über x. Nur in Gruppierungsschritten.

Beispiel: `SLOPE(revenue, ad_spend)`

### SPREAD

`SPREAD(values)`

Größter minus kleinster Wert. Nur in Gruppierungsschritten.

Beispiel: `SPREAD(revenue)`

### STDEV

`STDEV(values)`

Stichproben-Standardabweichung: wie stark die Werte streuen. Nur in Gruppierungsschritten.

Beispiel: `STDEV(revenue)`

### STDEVP

`STDEVP(values)`

Standardabweichung der gesamten Grundgesamtheit. Nur in Gruppierungsschritten.

Beispiel: `STDEVP(revenue)`

### VAR

`VAR(values)`

Stichprobenvarianz. Nur in Gruppierungsschritten.

Beispiel: `VAR(revenue)`

### VARP

`VARP(values)`

Varianz der Grundgesamtheit. Nur in Gruppierungsschritten.

Beispiel: `VARP(revenue)`

## Text

### CONCAT

`CONCAT(value1, value2, ...)`

Verbindet Werte als Text. Leere Werte zählen als leerer Text. Dasselbe wie &.

Beispiel: `CONCAT(first_name, " ", last_name)`

### CONTAINS

`CONTAINS(text, "search")`

Wahr, wenn der Text den festen Text enthält, ohne Beachtung der Groß- und Kleinschreibung.

Beispiel: `CONTAINS(product, "pro")`

### ENDSWITH

`ENDSWITH(text, "fixed text")`

Wahr, wenn der Text mit dem festen Text endet, ohne Beachtung der Groß- und Kleinschreibung.

### EXACT

`EXACT(text1, text2)`

Wahr, wenn zwei Texte identisch sind, Groß- und Kleinschreibung eingeschlossen.

### FIND

`FIND(search, text)`

Position des ersten Treffers des Suchtexts, ab 1 gezählt. 0, wenn nicht gefunden.

Beispiel: `FIND("@", email)`

### LEFT

`LEFT(text, count)`

Die ersten Zeichen des Textes.

Beispiel: `LEFT(sku, 3)`

### LEN

`LEN(text)`

Anzahl der Zeichen.

### LOWER

`LOWER(text)`

Text in Kleinbuchstaben.

### LTRIM

`LTRIM(text)`

Entfernt Leerzeichen am Anfang.

### MID

`MID(text, start, count)`

Zeichen aus der Mitte des Textes. Das erste Zeichen hat die Position 1.

### RIGHT

`RIGHT(text, count)`

Die letzten Zeichen des Textes.

### RTRIM

`RTRIM(text)`

Entfernt Leerzeichen am Ende.

### STARTSWITH

`STARTSWITH(text, "fixed text")`

Wahr, wenn der Text mit dem festen Text beginnt, ohne Beachtung der Groß- und Kleinschreibung.

### SUBSTITUTE

`SUBSTITUTE(text, old, new)`

Ersetzt Text.

### TEXT

`TEXT(value)`

Macht aus jedem Wert Text.

### TRIM

`TRIM(text)`

Entfernt Leerzeichen an beiden Enden.

### UPPER

`UPPER(text)`

Text in Großbuchstaben.

### VALUE

`VALUE(text)`

Macht aus Text wie „12.5“ eine Zahl. Leer, wenn es keine Zahl ist.

## Laufende Summen und vorherige Zeilen

### CHANGE

`CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Differenz zur Zeile einige Zeilen davor. Setzt eine Zeile pro Zeitraum ohne Lücken voraus.

Beispiel: `CHANGE(revenue ORDER BY month)`

### DENSE_RANK

`DENSE_RANK(values [BY group, ...])`

Position nach Größe, wobei gleiche Werte denselben Rang teilen und keine Lücken entstehen (1, 2, 2, 3).

Beispiel: `DENSE_RANK(revenue BY region) <= 3`

### LAG

`LAG(values, [rows] ORDER BY order [BY group, ...])`

Der Wert einige Zeilen vor dieser in der Reihenfolge oder leer am Anfang.

Beispiel: `LAG(revenue ORDER BY month)`

### LEAD

`LEAD(values, [rows] ORDER BY order [BY group, ...])`

Der Wert einige Zeilen nach dieser in der Reihenfolge oder leer am Ende.

Beispiel: `LEAD(revenue ORDER BY month)`

### MOVING_AVG

`MOVING_AVG(values, rows ORDER BY order [BY group, ...])`

Durchschnitt über die letzte Anzahl von Zeilen, die aktuelle eingeschlossen.

Beispiel: `MOVING_AVG(revenue, 3 ORDER BY month)`

### MOVING_SUM

`MOVING_SUM(values, rows ORDER BY order [BY group, ...])`

Summe über die letzte Anzahl von Zeilen, die aktuelle eingeschlossen.

Beispiel: `MOVING_SUM(revenue, 3 ORDER BY month)`

### NTILE

`NTILE(values, groups [BY group, ...])`

Teilt die Zeilen in Gruppen gleicher Anzahl (4 sind Quartile) und liefert die Gruppennummer.

### PCT_CHANGE

`PCT_CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Veränderung gegenüber der Zeile einige Zeilen davor als Bruchteil (0,1 sind 10 Prozent). Setzt eine Zeile pro Zeitraum ohne Lücken voraus.

Beispiel: `PCT_CHANGE(revenue ORDER BY month)`

### PERCENT_OF_TOTAL

`PERCENT_OF_TOTAL(values [BY group, ...])`

Jeder Wert als Bruchteil der Summe, über alle Zeilen oder pro Gruppe.

Beispiel: `PERCENT_OF_TOTAL(revenue BY region)`

### RANK

`RANK(values [BY group, ...])`

Position nach Größe, wobei gleiche Werte denselben Rang teilen und Lücken lassen (1, 2, 2, 4).

Beispiel: `RANK(revenue BY region) <= 3`

### ROW_NUMBER

`ROW_NUMBER(ORDER BY order [BY group, ...])`

Nummeriert die Zeilen 1, 2, 3 in der angegebenen Reihenfolge.

### RUNNING_AVG

`RUNNING_AVG(values ORDER BY order [BY group, ...])`

Durchschnitt aller Zeilen bis einschließlich jeder Zeile.

Beispiel: `RUNNING_AVG(revenue ORDER BY month)`

### RUNNING_COUNT

`RUNNING_COUNT(ORDER BY order [BY group, ...])`

Bisherige Anzahl der Zeilen.

### RUNNING_MAX

`RUNNING_MAX(values ORDER BY order [BY group, ...])`

Bisher größter Wert.

Beispiel: `RUNNING_MAX(revenue ORDER BY month)`

### RUNNING_MIN

`RUNNING_MIN(values ORDER BY order [BY group, ...])`

Bisher kleinster Wert.

Beispiel: `RUNNING_MIN(revenue ORDER BY month)`

### RUNNING_SUM

`RUNNING_SUM(values ORDER BY order [BY group, ...])`

Kumulierte Summe bis einschließlich jeder Zeile.

Beispiel: `RUNNING_SUM(revenue ORDER BY month)`
