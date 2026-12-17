# Functiereferentie voor formules

Hier staan alle functies die u kunt gebruiken in de formulebalk van het analyseraster en in de stapdialogen. Namen zijn niet hoofdlettergevoelig. Kolommen worden geschreven als `revenue`, of `[Net revenue]` wanneer de naam spaties of symbolen bevat. Zie [Gegevens analyseren zoals in een spreadsheet](spreadsheet-analysis.md) voor hoe formules in een analyse passen.

::: info
Deze pagina wordt gegenereerd uit de functielijst van de draaiende engine en moet niet met de hand worden bewerkt.
:::

## Totalen en groepen

### AVERAGEIFS

`AVERAGEIFS(values, condition1, [condition2, ...])`

Gemiddelde van de waarden voor rijen die aan elke voorwaarde voldoen.

Voorbeeld: `AVERAGEIFS(values, status = "won", [condition2, ...])`

### AVG

`AVG(values [BY group, ...])`

Gemiddelde van de waarden.

Voorbeeld: `AVG(revenue)`

### COUNT

`COUNT([values] [BY group, ...])`

Aantal rijen, of aantal niet-lege waarden wanneer een kolom wordt opgegeven.

Voorbeeld: `COUNT()`

### COUNTD

`COUNTD(values [BY group, ...])`

Aantal verschillende waarden. Alleen in groepsstappen.

Voorbeeld: `COUNTD(revenue)`

### COUNTIFS

`COUNTIFS(condition1, [condition2, ...])`

Aantal rijen dat aan elke voorwaarde voldoet.

Voorbeeld: `COUNTIFS(status = "won", [condition2, ...])`

### MAX

`MAX(values [BY group, ...])`

Grootste waarde.

Voorbeeld: `MAX(revenue)`

### MAXIFS

`MAXIFS(values, condition1, [condition2, ...])`

Grootste waarde onder de rijen die aan elke voorwaarde voldoen.

Voorbeeld: `MAXIFS(values, status = "won", [condition2, ...])`

### MEDIAN

`MEDIAN(values [BY group, ...])`

Middelste waarde. Alleen in groepsstappen.

Voorbeeld: `MEDIAN(revenue)`

### MIN

`MIN(values [BY group, ...])`

Kleinste waarde.

Voorbeeld: `MIN(revenue)`

### MINIFS

`MINIFS(values, condition1, [condition2, ...])`

Kleinste waarde onder de rijen die aan elke voorwaarde voldoen.

Voorbeeld: `MINIFS(values, status = "won", [condition2, ...])`

### SUM

`SUM(values [BY group, ...])`

Totaal van de waarden.

Voorbeeld: `SUM(revenue)`

### SUMIFS

`SUMIFS(values, condition1, [condition2, ...])`

Totaal van de waarden voor rijen die aan elke voorwaarde voldoen.

Voorbeeld: `SUMIFS(values, status = "won", [condition2, ...])`

### SUMPRODUCT

`SUMPRODUCT(a, b [BY group, ...])`

Som van de producten van twee kolommen, zoals prijs maal aantal.

Voorbeeld: `SUMPRODUCT(price, qty)`

### WEIGHTED_AVG

`WEIGHTED_AVG(values, weights)`

Gemiddelde van waarden gewogen met een andere kolom. Alleen in groepsstappen.

Voorbeeld: `WEIGHTED_AVG(price, qty)`

## Datums

### DATE_TRUNC

`DATE_TRUNC(date, "month")`

Rondt een datum af naar beneden tot het begin van een dag, week (maandag), maand, kwartaal of jaar.

Voorbeeld: `DATE_TRUNC(order_date, "month")`

### DATEADD

`DATEADD(date, amount, "day")`

Telt dagen, maanden enzovoort op (of trekt ze af, met een negatief getal). Maandeinden worden gerespecteerd.

### DATEDIFF

`DATEDIFF(start, end, "day")`

Hele eenheden tussen twee datums (einde min begin). Eenheden: day, month, quarter, year.

Voorbeeld: `DATEDIFF(signup_date, order_date, "day")`

### DAY

`DAY(date)`

De dag van de maand.

### END_OF_QUARTER

`END_OF_QUARTER(date)`

De laatste dag van het kwartaal van de datum.

### END_OF_WEEK

`END_OF_WEEK(date)`

De zondag van de week van de datum.

### END_OF_YEAR

`END_OF_YEAR(date)`

De laatste dag van het jaar van de datum.

### EOMONTH

`EOMONTH(date, [months])`

De laatste dag van de maand, eventueel enkele maanden verderop.

### HOUR

`HOUR(date)`

Het uur (0 tot 23) van een tijdstempel.

### ISWEEKEND

`ISWEEKEND(date)`

Waar voor zaterdag en zondag.

### MONTH

`MONTH(date)`

De maand (1 tot 12) van een datum.

### QUARTER

`QUARTER(date)`

Het kwartaal (1 tot 4) van een datum.

### START_OF_MONTH

`START_OF_MONTH(date)`

De eerste dag van de maand van de datum.

### START_OF_QUARTER

`START_OF_QUARTER(date)`

De eerste dag van het kwartaal van de datum.

### START_OF_WEEK

`START_OF_WEEK(date)`

De maandag van de week van de datum.

### START_OF_YEAR

`START_OF_YEAR(date)`

De eerste dag van het jaar van de datum.

### TODAY

`TODAY()`

De datum van vandaag, genomen op het moment dat de query wordt uitgevoerd.

Voorbeeld: `DATEDIFF(order_date, TODAY(), "day")`

### WEEK

`WEEK(date)`

Het ISO-weeknummer.

### WEEKDAY

`WEEKDAY(date)`

De weekdag, maandag = 1 tot zondag = 7.

### YEAR

`YEAR(date)`

Het jaar van een datum.

## Logisch

### AND

`AND(condition1, condition2, ...)`

Waar wanneer elke voorwaarde waar is.

### BETWEEN

`BETWEEN(value, low, high)`

Waar wanneer een waarde tussen twee grenzen ligt, beide inbegrepen.

Voorbeeld: `BETWEEN(revenue, 100, 500)`

### COALESCE

`COALESCE(value1, value2, ...)`

De eerste waarde die niet leeg is.

### IF

`IF(condition, then, [else])`

Eén waarde wanneer een voorwaarde waar is, een andere wanneer niet.

Voorbeeld: `IF(revenue > 1000, "big", "small")`

### IFERROR

`IFERROR(value, fallback)`

De waarde, of een terugvalwaarde wanneer die leeg is. Deling door nul is al leeg, dus dit dekt dat ook.

Voorbeeld: `IFERROR(profit / revenue, 0)`

### IFS

`IFS(condition1, value1, [condition2, value2, ...])`

De waarde van de eerste voorwaarde die waar is. Sluit af met TRUE als vangnet.

Voorbeeld: `IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")`

### IN

`IN(value, option1, option2, ...)`

Waar wanneer de waarde gelijk is aan een van de opties.

Voorbeeld: `IN(country, "SE", "NO", "DK")`

### ISBLANK

`ISBLANK(value)`

Waar wanneer de waarde leeg is (NULL).

### ISNOTBLANK

`ISNOTBLANK(value)`

Waar wanneer de waarde niet leeg is.

### NOT

`NOT(condition)`

Keert een voorwaarde om.

### NOT_IN

`NOT_IN(value, option1, option2, ...)`

Waar wanneer de waarde aan geen van de opties gelijk is.

Voorbeeld: `NOT_IN(country, "SE", "NO", "DK")`

### NULLIF

`NULLIF(value, other)`

Leeg wanneer de twee waarden gelijk zijn, anders de eerste.

Voorbeeld: `NULLIF(status, "unknown")`

### OR

`OR(condition1, condition2, ...)`

Waar wanneer een van de voorwaarden waar is.

### SWITCH

`SWITCH(value, match1, result1, [match2, result2, ...], [default])`

Vergelijkt een waarde met een lijst en geeft het resultaat voor de eerste overeenkomst, of een standaardwaarde.

Voorbeeld: `SWITCH(country, "SE", "Nordics", "NO", "Nordics", "Other")`

### XOR

`XOR(condition1, condition2)`

Waar wanneer precies één van twee voorwaarden waar is.

## Opzoeken

### XLOOKUP

`XLOOKUP(value, keys, results, [if_missing])`

Zoekt de rij waarvan de sleutel gelijk is aan een waarde en geeft een andere kolom daarvan terug, zoals XLOOKUP in Excel over dezelfde gegevens. Komen meerdere rijen overeen, dan wordt het grootste resultaat gebruikt.

Voorbeeld: `XLOOKUP(region, region, budget)`

## Wiskunde

### ABS

`ABS(number)`

Absolute waarde.

### ACOS

`ACOS(number)`

Arccosinus, in radialen.

### ASIN

`ASIN(number)`

Arcsinus, in radialen.

### ATAN

`ATAN(number)`

Arctangens, in radialen.

### CEILING

`CEILING(number)`

Rondt naar boven af op een geheel getal.

### CLAMP

`CLAMP(number, low, high)`

Houdt een getal tussen een ondergrens en een bovengrens.

Voorbeeld: `CLAMP(score, 0, 100)`

### COS

`COS(number)`

Cosinus van een hoek in radialen.

### DEGREES

`DEGREES(number)`

Radialen naar graden.

### EXP

`EXP(number)`

e tot een macht verheven.

### FLOOR

`FLOOR(number)`

Rondt naar beneden af op een geheel getal.

### GREATEST

`GREATEST(value1, value2, ...)`

De grootste van meerdere waarden; lege waarden worden genegeerd.

Voorbeeld: `GREATEST(revenue, 100)`

### INT

`INT(number)`

Rondt naar beneden af op een geheel getal.

### ISEVEN

`ISEVEN(number)`

Waar voor even gehele getallen.

### ISODD

`ISODD(number)`

Waar voor oneven gehele getallen.

### LEAST

`LEAST(value1, value2, ...)`

De kleinste van meerdere waarden; lege waarden worden genegeerd.

Voorbeeld: `LEAST(revenue, 100)`

### LN

`LN(number)`

Natuurlijke logaritme.

### LOG

`LOG(number, [base])`

Logaritme met een grondtal (standaard 10).

### LOG10

`LOG10(number)`

Logaritme met grondtal 10.

### MOD

`MOD(number, divisor)`

De rest na deling. Leeg bij deling door nul.

Voorbeeld: `MOD(order_no, 2)`

### PI

`PI()`

Het getal pi.

### POWER

`POWER(number, exponent)`

Een getal tot een macht verheven. Hetzelfde als ^.

### RADIANS

`RADIANS(number)`

Graden naar radialen.

### ROUND

`ROUND(number, [decimals])`

Rondt af op een aantal decimalen (standaard 0).

Voorbeeld: `ROUND(revenue / orders, 2)`

### SAFE_DIVIDE

`SAFE_DIVIDE(number, divisor)`

Deelt en geeft leeg in plaats van een fout wanneer de deler nul is. De operator / doet dit al.

### SIGN

`SIGN(number)`

-1, 0 of 1, afhankelijk van het teken van het getal.

### SIN

`SIN(number)`

Sinus van een hoek in radialen.

### SQRT

`SQRT(number)`

Vierkantswortel.

### SQUARE

`SQUARE(number)`

Een getal maal zichzelf.

### TAN

`TAN(number)`

Tangens van een hoek in radialen.

### TRUNC

`TRUNC(number)`

Laat de decimalen vallen zonder af te ronden.

### ZN

`ZN(number)`

Het getal, of 0 wanneer het leeg is.

Voorbeeld: `ZN(revenue) - ZN(cost)`

## Periodeberekeningen

### COHORT_INDEX

`COHORT_INDEX(cohort_start, date, ["month"])`

Hoeveel hele perioden een datum na het begin van zijn cohort ligt. Combineer met MIN(date BY customer) om de eerste datum van elke klant te krijgen.

Voorbeeld: `COHORT_INDEX(MIN(order_date BY customer), order_date)`

### MOM

`MOM(values, date, ["month"])`

Het totaal van de vorige maand. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `MOM(revenue, order_date)`

### MOM_PCT

`MOM_PCT(values, date, ["month"])`

Verandering ten opzichte van de vorige maand, als fractie: 0.1 is 10% hoger. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `MOM_PCT(revenue, order_date)`

### MTD

`MTD(values, date [BY group, ...])`

Totaal sinds het begin van de maand, tot en met de datum van elke rij.

Voorbeeld: `MTD(revenue, order_date)`

### QOQ

`QOQ(values, date, ["quarter"])`

Het totaal van het vorige kwartaal. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `QOQ(revenue, order_date)`

### QOQ_PCT

`QOQ_PCT(values, date, ["quarter"])`

Verandering ten opzichte van het vorige kwartaal, als fractie: 0.1 is 10% hoger. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `QOQ_PCT(revenue, order_date)`

### QTD

`QTD(values, date [BY group, ...])`

Totaal sinds het begin van het kwartaal, tot en met de datum van elke rij.

Voorbeeld: `QTD(revenue, order_date)`

### WOW

`WOW(values, date, ["week"])`

Het totaal van de vorige week. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `WOW(revenue, order_date)`

### WOW_PCT

`WOW_PCT(values, date, ["week"])`

Verandering ten opzichte van de vorige week, als fractie: 0.1 is 10% hoger. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `WOW_PCT(revenue, order_date)`

### YOY

`YOY(values, date, ["month"])`

Het totaal van dezelfde periode een jaar eerder. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `YOY(revenue, order_date)`

### YOY_PCT

`YOY_PCT(values, date, ["month"])`

Verandering ten opzichte van dezelfde periode een jaar eerder, als fractie: 0.1 is 10% hoger. Rijen worden op periode gekoppeld, dus groepeer eerst op die periode voor het snelste resultaat.

Voorbeeld: `YOY_PCT(revenue, order_date)`

### YTD

`YTD(values, date [BY group, ...])`

Totaal sinds het begin van het jaar, tot en met de datum van elke rij.

Voorbeeld: `YTD(revenue, order_date)`

## Statistiek

### COEFFICIENT_OF_VARIATION

`COEFFICIENT_OF_VARIATION(values)`

Standaardafwijking gedeeld door het gemiddelde. Alleen in groepsstappen.

Voorbeeld: `COEFFICIENT_OF_VARIATION(revenue)`

### CORREL

`CORREL(y, x)`

Correlatie van twee kolommen, van -1 tot 1. Alleen in groepsstappen.

Voorbeeld: `CORREL(revenue, ad_spend)`

### COUNTBLANK

`COUNTBLANK(values)`

Aantal lege waarden. Alleen in groepsstappen.

Voorbeeld: `COUNTBLANK(revenue)`

### COVAR

`COVAR(y, x)`

Steekproefcovariantie van twee kolommen. Alleen in groepsstappen.

Voorbeeld: `COVAR(revenue, ad_spend)`

### INTERCEPT

`INTERCEPT(y, x)`

Waar de best passende rechte lijn van y op x de y-as snijdt bij x = 0. Alleen in groepsstappen.

Voorbeeld: `INTERCEPT(revenue, ad_spend)`

### RSQ

`RSQ(y, x)`

R-kwadraat: hoeveel van y een rechte lijn op x verklaart, van 0 tot 1. Alleen in groepsstappen.

Voorbeeld: `RSQ(revenue, ad_spend)`

### SLOPE

`SLOPE(y, x)`

Helling van de best passende rechte lijn van y op x. Alleen in groepsstappen.

Voorbeeld: `SLOPE(revenue, ad_spend)`

### SPREAD

`SPREAD(values)`

Grootste min kleinste waarde. Alleen in groepsstappen.

Voorbeeld: `SPREAD(revenue)`

### STDEV

`STDEV(values)`

Steekproefstandaardafwijking: hoe verspreid de waarden zijn. Alleen in groepsstappen.

Voorbeeld: `STDEV(revenue)`

### STDEVP

`STDEVP(values)`

Standaardafwijking van de hele populatie. Alleen in groepsstappen.

Voorbeeld: `STDEVP(revenue)`

### VAR

`VAR(values)`

Steekproefvariantie. Alleen in groepsstappen.

Voorbeeld: `VAR(revenue)`

### VARP

`VARP(values)`

Populatievariantie. Alleen in groepsstappen.

Voorbeeld: `VARP(revenue)`

## Tekst

### CONCAT

`CONCAT(value1, value2, ...)`

Voegt waarden samen als tekst. Lege waarden tellen als lege tekst. Hetzelfde als &.

Voorbeeld: `CONCAT(first_name, " ", last_name)`

### CONTAINS

`CONTAINS(text, "search")`

Waar wanneer de tekst de vaste tekst bevat, hoofdletters genegeerd.

Voorbeeld: `CONTAINS(product, "pro")`

### ENDSWITH

`ENDSWITH(text, "fixed text")`

Waar wanneer de tekst eindigt op de vaste tekst, hoofdletters genegeerd.

### EXACT

`EXACT(text1, text2)`

Waar wanneer twee teksten identiek zijn, hoofdletters inbegrepen.

### FIND

`FIND(search, text)`

Positie van de eerste overeenkomst met de zoektekst, geteld vanaf 1. 0 wanneer niet gevonden.

Voorbeeld: `FIND("@", email)`

### LEFT

`LEFT(text, count)`

De eerste tekens van de tekst.

Voorbeeld: `LEFT(sku, 3)`

### LEN

`LEN(text)`

Aantal tekens.

### LOWER

`LOWER(text)`

Tekst in kleine letters.

### LTRIM

`LTRIM(text)`

Verwijdert spaties aan het begin.

### MID

`MID(text, start, count)`

Tekens uit het midden van de tekst. Het eerste teken heeft positie 1.

### RIGHT

`RIGHT(text, count)`

De laatste tekens van de tekst.

### RTRIM

`RTRIM(text)`

Verwijdert spaties aan het eind.

### STARTSWITH

`STARTSWITH(text, "fixed text")`

Waar wanneer de tekst begint met de vaste tekst, hoofdletters genegeerd.

### SUBSTITUTE

`SUBSTITUTE(text, old, new)`

Vervangt tekst.

### TEXT

`TEXT(value)`

Zet een willekeurige waarde om in tekst.

### TRIM

`TRIM(text)`

Verwijdert spaties aan beide uiteinden.

### UPPER

`UPPER(text)`

Tekst in hoofdletters.

### VALUE

`VALUE(text)`

Zet tekst zoals "12.5" om in een getal. Leeg wanneer het geen getal is.

## Lopende totalen en vorige rijen

### CHANGE

`CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Verschil met de rij een aantal rijen eerder. Gaat uit van één rij per periode, zonder hiaten.

Voorbeeld: `CHANGE(revenue ORDER BY month)`

### DENSE_RANK

`DENSE_RANK(values [BY group, ...])`

Positie op grootte, waarbij gelijke waarden een rang delen en er geen hiaten ontstaan (1, 2, 2, 3).

Voorbeeld: `DENSE_RANK(revenue BY region) <= 3`

### LAG

`LAG(values, [rows] ORDER BY order [BY group, ...])`

De waarde een aantal rijen vóór deze in de volgorde, of leeg aan het begin.

Voorbeeld: `LAG(revenue ORDER BY month)`

### LEAD

`LEAD(values, [rows] ORDER BY order [BY group, ...])`

De waarde een aantal rijen na deze in de volgorde, of leeg aan het eind.

Voorbeeld: `LEAD(revenue ORDER BY month)`

### MOVING_AVG

`MOVING_AVG(values, rows ORDER BY order [BY group, ...])`

Gemiddelde over het laatste aantal rijen, de huidige meegerekend.

Voorbeeld: `MOVING_AVG(revenue, 3 ORDER BY month)`

### MOVING_SUM

`MOVING_SUM(values, rows ORDER BY order [BY group, ...])`

Totaal over het laatste aantal rijen, de huidige meegerekend.

Voorbeeld: `MOVING_SUM(revenue, 3 ORDER BY month)`

### NTILE

`NTILE(values, groups [BY group, ...])`

Verdeelt de rijen in groepen met een gelijk aantal rijen (4 is kwartielen) en geeft het groepsnummer terug.

### PCT_CHANGE

`PCT_CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Verandering ten opzichte van de rij een aantal rijen eerder, als fractie (0.1 is 10 procent). Gaat uit van één rij per periode, zonder hiaten.

Voorbeeld: `PCT_CHANGE(revenue ORDER BY month)`

### PERCENT_OF_TOTAL

`PERCENT_OF_TOTAL(values [BY group, ...])`

Elke waarde als fractie van het totaal, over alle rijen of per groep.

Voorbeeld: `PERCENT_OF_TOTAL(revenue BY region)`

### RANK

`RANK(values [BY group, ...])`

Positie op grootte, waarbij gelijke waarden een rang delen en er hiaten ontstaan (1, 2, 2, 4).

Voorbeeld: `RANK(revenue BY region) <= 3`

### ROW_NUMBER

`ROW_NUMBER(ORDER BY order [BY group, ...])`

Nummert de rijen 1, 2, 3 in de opgegeven volgorde.

### RUNNING_AVG

`RUNNING_AVG(values ORDER BY order [BY group, ...])`

Gemiddelde van alle rijen tot en met elke rij.

Voorbeeld: `RUNNING_AVG(revenue ORDER BY month)`

### RUNNING_COUNT

`RUNNING_COUNT(ORDER BY order [BY group, ...])`

Aantal rijen tot nu toe.

### RUNNING_MAX

`RUNNING_MAX(values ORDER BY order [BY group, ...])`

Grootste waarde tot nu toe.

Voorbeeld: `RUNNING_MAX(revenue ORDER BY month)`

### RUNNING_MIN

`RUNNING_MIN(values ORDER BY order [BY group, ...])`

Kleinste waarde tot nu toe.

Voorbeeld: `RUNNING_MIN(revenue ORDER BY month)`

### RUNNING_SUM

`RUNNING_SUM(values ORDER BY order [BY group, ...])`

Cumulatief totaal tot en met elke rij.

Voorbeeld: `RUNNING_SUM(revenue ORDER BY month)`
