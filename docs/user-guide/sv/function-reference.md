# Funktionsreferens för formler

Här finns alla funktioner du kan använda i analysrutnätets formelfält och i stegdialogerna. Namnen är inte skiftlägeskänsliga. Kolumner skrivs `revenue`, eller `[Net revenue]` när namnet har mellanslag eller tecken. Se [Kalkylbladsanalys](spreadsheet-analysis.md) för hur formler passar in i en analys.

::: info
Den här sidan genereras från den körande motorns funktionslista och ska inte redigeras för hand. Beskrivningar saknar ibland svensk text och visas då på engelska.
:::

## Summor och grupper

### AVERAGEIFS

`AVERAGEIFS(values, condition1, [condition2, ...])`

Medelvärde av raderna som uppfyller alla villkor. Villkor är test som region = "EU".

Exempel: `AVERAGEIFS(values, status = "won", [condition2, ...])`

### AVG

`AVG(values [BY group, ...])`

Average of the values.

Exempel: `AVG(revenue)`

### COUNT

`COUNT([values] [BY group, ...])`

Räknar värden som inte är tomma. COUNT() räknar rader.

Exempel: `COUNT()`

### COUNTD

`COUNTD(values [BY group, ...])`

Räknar de olika värdena. Lägg till BY för ett värde per grupp.

Exempel: `COUNTD(revenue)`

### COUNTIFS

`COUNTIFS(condition1, [condition2, ...])`

Räknar raderna som uppfyller alla villkor.

Exempel: `COUNTIFS(status = "won", [condition2, ...])`

### MAX

`MAX(values [BY group, ...])`

Största värdet. Lägg till BY för ett värde per grupp.

Exempel: `MAX(revenue)`

### MAXIFS

`MAXIFS(values, condition1, [condition2, ...])`

Största värdet bland raderna som uppfyller alla villkor.

Exempel: `MAXIFS(values, status = "won", [condition2, ...])`

### MEDIAN

`MEDIAN(values [BY group, ...])`

Mittenvärdet. Lägg till BY för ett värde per grupp.

Exempel: `MEDIAN(revenue)`

### MIN

`MIN(values [BY group, ...])`

Minsta värdet. Lägg till BY för ett värde per grupp.

Exempel: `MIN(revenue)`

### MINIFS

`MINIFS(values, condition1, [condition2, ...])`

Minsta värdet bland raderna som uppfyller alla villkor.

Exempel: `MINIFS(values, status = "won", [condition2, ...])`

### SUM

`SUM(values [BY group, ...])`

Summerar värdena. Lägg till BY för ett värde per grupp.

Exempel: `SUM(revenue)`

### SUMIFS

`SUMIFS(values, condition1, [condition2, ...])`

Summerar raderna som uppfyller alla villkor. Villkor är test som region = "EU".

Exempel: `SUMIFS(values, status = "won", [condition2, ...])`

### SUMPRODUCT

`SUMPRODUCT(a, b [BY group, ...])`

Sum of the products of two columns, such as price times quantity.

Exempel: `SUMPRODUCT(price, qty)`

### WEIGHTED_AVG

`WEIGHTED_AVG(values, weights)`

Average of values weighted by another column. Only in group steps.

Exempel: `WEIGHTED_AVG(price, qty)`

## Datum

### DATE_TRUNC

`DATE_TRUNC(date, "month")`

Rounds a date down to the start of a day, week (Monday), month, quarter or year.

Exempel: `DATE_TRUNC(order_date, "month")`

### DATEADD

`DATEADD(date, amount, "day")`

Adds (or subtracts, with a negative number) days, months and so on. Month ends are respected.

Exempel: `DATEADD(day, 30, invoice_date)`

### DATEDIFF

`DATEDIFF(start, end, "day")`

Antal dagar mellan två datum.

Exempel: `DATEDIFF(signup_date, order_date, "day")`

### DAY

`DAY(date)`

Dag i månaden.

Exempel: `DAY(order_date)`

### END_OF_QUARTER

`END_OF_QUARTER(date)`

The last day of the date's quarter.

Exempel: `END_OF_QUARTER(order_date)`

### END_OF_WEEK

`END_OF_WEEK(date)`

The Sunday of the date's week.

Exempel: `END_OF_WEEK(order_date)`

### END_OF_YEAR

`END_OF_YEAR(date)`

The last day of the date's year.

Exempel: `END_OF_YEAR(order_date)`

### EOMONTH

`EOMONTH(date, [months])`

The last day of the month, optionally some months away.

Exempel: `EOMONTH(order_date)`

### HOUR

`HOUR(date)`

The hour (0 to 23) of a timestamp.

Exempel: `HOUR(created_at)`

### IS_AFTER

`IS_AFTER(date, other)`

True when the first date is later than the second.

Exempel: `IS_AFTER(shipped, due)`

### IS_BEFORE

`IS_BEFORE(date, other)`

True when the first date is earlier than the second.

Exempel: `IS_BEFORE(shipped, due)`

### ISWEEKEND

`ISWEEKEND(date)`

True for Saturday and Sunday.

Exempel: `ISWEEKEND(order_date)`

### MONTH

`MONTH(date)`

Månad 1 till 12.

Exempel: `MONTH(order_date)`

### QUARTER

`QUARTER(date)`

Kvartal 1 till 4.

Exempel: `QUARTER(order_date)`

### START_OF_MONTH

`START_OF_MONTH(date)`

The first day of the date's month.

Exempel: `START_OF_MONTH(order_date)`

### START_OF_QUARTER

`START_OF_QUARTER(date)`

The first day of the date's quarter.

Exempel: `START_OF_QUARTER(order_date)`

### START_OF_WEEK

`START_OF_WEEK(date)`

The Monday of the date's week.

Exempel: `START_OF_WEEK(order_date)`

### START_OF_YEAR

`START_OF_YEAR(date)`

The first day of the date's year.

Exempel: `START_OF_YEAR(order_date)`

### TODAY

`TODAY()`

Dagens datum.

Exempel: `DATEDIFF(order_date, TODAY(), "day")`

### WEEK

`WEEK(date)`

The ISO week number.

Exempel: `WEEK(order_date)`

### WEEKDAY

`WEEKDAY(date)`

The weekday, Monday = 1 to Sunday = 7.

Exempel: `WEEKDAY(order_date)`

### YEAR

`YEAR(date)`

Året för ett datum.

Exempel: `YEAR(order_date)`

## logical

### AND

`AND(condition1, condition2, ...)`

Sant när alla är sanna.

Exempel: `AND(revenue > 100, qty > 1)`

### BETWEEN

`BETWEEN(value, low, high)`

Sant när lågt ≤ tal ≤ högt.

Exempel: `BETWEEN(revenue, 100, 500)`

### COALESCE

`COALESCE(value1, value2, ...)`

Första värdet som inte är tomt.

Exempel: `COALESCE(mobile, phone, email)`

### FLAG

`FLAG(condition)`

1 when the condition is true, otherwise 0. Handy for counting with SUM.

Exempel: `SUM(FLAG(revenue > 100))`

### IF

`IF(condition, then, [else])`

Väljer ett värde beroende på ett test.

Exempel: `IF(revenue > 1000, "big", "small")`

### IFERROR

`IFERROR(value, fallback)`

Använder reservvärdet när värdet är tomt, till exempel efter division med noll.

Exempel: `IFERROR(profit / revenue, 0)`

### IFS

`IFS(condition1, value1, [condition2, value2, ...])`

Första träffande testet vinner. Använd TRUE som sista test för "annars".

Exempel: `IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")`

### IN

`IN(value, option1, option2, ...)`

True when the value equals any of the options.

Exempel: `IN(country, "SE", "NO", "DK")`

### ISBLANK

`ISBLANK(value)`

Sant när värdet är tomt.

Exempel: `ISBLANK(revenue)`

### ISNOTBLANK

`ISNOTBLANK(value)`

True when the value is not empty.

Exempel: `ISNOTBLANK(revenue)`

### NOT

`NOT(condition)`

Vänder sant och falskt.

Exempel: `NOT(region = "North")`

### NOT_IN

`NOT_IN(value, option1, option2, ...)`

True when the value equals none of the options.

Exempel: `NOT_IN(country, "SE", "NO", "DK")`

### NULLIF

`NULLIF(value, other)`

Empty when the two values are equal, otherwise the first.

Exempel: `NULLIF(status, "unknown")`

### OR

`OR(condition1, condition2, ...)`

Sant när någon är sann.

Exempel: `OR(region = "North", region = "South")`

### SWITCH

`SWITCH(value, match1, result1, [match2, result2, ...], [default])`

Översätter exakta värden till resultat.

Exempel: `SWITCH(country, "SE", "Nordics", "NO", "Nordics", "Other")`

### XOR

`XOR(condition1, condition2)`

True when exactly one of two conditions is true.

Exempel: `XOR(revenue > 100, qty > 1)`

## Uppslag

### XLOOKUP

`XLOOKUP(value, keys, results, [if_missing])`

Finds the row whose key equals a value and returns another column from it, like Excel's XLOOKUP over the same data. If several rows match, the largest result is used.

Exempel: `XLOOKUP(region, region, budget)`

## Matematik

### ABS

`ABS(number)`

Absolutbelopp.

Exempel: `ABS(balance)`

### ABS_DIFF

`ABS_DIFF(a, b)`

The distance between two numbers, never negative.

Exempel: `ABS_DIFF(actual, budget)`

### ACOS

`ACOS(number)`

Arccosine, in radians.

Exempel: `ACOS(0.5)`

### ASIN

`ASIN(number)`

Arcsine, in radians.

Exempel: `ASIN(0.5)`

### ATAN

`ATAN(number)`

Arctangent, in radians.

Exempel: `ATAN(1)`

### CEILING

`CEILING(number)`

Avrundar uppåt.

Exempel: `CEILING(qty / 12)`

### CLAMP

`CLAMP(number, low, high)`

Keeps a number between a low and a high limit.

Exempel: `CLAMP(score, 0, 100)`

### COS

`COS(number)`

Cosine of an angle in radians.

Exempel: `COS(angle)`

### CUBE

`CUBE(number)`

A number times itself twice.

Exempel: `CUBE(side)`

### DEGREES

`DEGREES(number)`

Radians to degrees.

Exempel: `DEGREES(angle)`

### EXP

`EXP(number)`

e raised to a power.

Exempel: `EXP(rate)`

### FLOOR

`FLOOR(number)`

Avrundar nedåt.

Exempel: `FLOOR(revenue)`

### GREATEST

`GREATEST(value1, value2, ...)`

Största av flera värden på en rad.

Exempel: `GREATEST(revenue, 100)`

### INT

`INT(number)`

Rounds down to a whole number.

Exempel: `INT(revenue)`

### ISEVEN

`ISEVEN(number)`

True for even whole numbers.

Exempel: `ISEVEN(qty)`

### ISNEGATIVE

`ISNEGATIVE(number)`

True when the number is below zero.

Exempel: `ISNEGATIVE(balance)`

### ISODD

`ISODD(number)`

True for odd whole numbers.

Exempel: `ISODD(qty)`

### ISPOSITIVE

`ISPOSITIVE(number)`

True when the number is above zero.

Exempel: `ISPOSITIVE(balance)`

### ISZERO

`ISZERO(number)`

True when the number is exactly zero.

Exempel: `ISZERO(balance)`

### LEAST

`LEAST(value1, value2, ...)`

Minsta av flera värden på en rad.

Exempel: `LEAST(revenue, 100)`

### LN

`LN(number)`

Naturlig logaritm.

Exempel: `LN(revenue)`

### LOG

`LOG(number, [base])`

Logarithm to a base (10 by default).

Exempel: `LOG(revenue, 2)`

### LOG10

`LOG10(number)`

Base-10 logarithm.

Exempel: `LOG10(revenue)`

### MARGIN

`MARGIN(revenue, cost)`

Profit as a fraction of revenue; empty when revenue is zero.

Exempel: `MARGIN(revenue, cost)`

### MOD

`MOD(number, divisor)`

Resten efter division.

Exempel: `MOD(order_no, 2)`

### PERCENT_DIFF

`PERCENT_DIFF(a, b)`

How far a is from b as a fraction of b; empty when b is zero.

Exempel: `PERCENT_DIFF(actual, budget)`

### PI

`PI()`

The number pi.

Exempel: `PI() * radius * radius`

### POWER

`POWER(number, exponent)`

Upphöjt till.

Exempel: `POWER(1 + rate, years)`

### RADIANS

`RADIANS(number)`

Degrees to radians.

Exempel: `RADIANS(degrees)`

### RECIPROCAL

`RECIPROCAL(number)`

One divided by the number; empty when it is zero.

Exempel: `RECIPROCAL(price)`

### ROUND

`ROUND(number, [decimals])`

Avrundar till ett antal decimaler.

Exempel: `ROUND(revenue / orders, 2)`

### SAFE_DIVIDE

`SAFE_DIVIDE(number, divisor)`

Divides, giving empty instead of an error when the divisor is zero. The / operator already does this.

Exempel: `SAFE_DIVIDE(revenue, qty)`

### SIGN

`SIGN(number)`

-1, 0 or 1 by the sign of the number.

Exempel: `SIGN(revenue - budget)`

### SIN

`SIN(number)`

Sine of an angle in radians.

Exempel: `SIN(angle)`

### SQRT

`SQRT(number)`

Kvadratrot.

Exempel: `SQRT(area)`

### SQUARE

`SQUARE(number)`

A number times itself.

Exempel: `SQUARE(side)`

### TAN

`TAN(number)`

Tangent of an angle in radians.

Exempel: `TAN(angle)`

### TRUNC

`TRUNC(number)`

Drops the decimals without rounding.

Exempel: `TRUNC(revenue / 7)`

### ZN

`ZN(number)`

The number, or 0 when it is empty.

Exempel: `ZN(revenue) - ZN(cost)`

## Periodberäkningar

### COHORT_INDEX

`COHORT_INDEX(cohort_start, date, ["month"])`

How many whole periods a date is after its cohort's start. Pair with MIN(date BY customer) to get each customer's first date.

Exempel: `COHORT_INDEX(MIN(order_date BY customer), order_date)`

### MOM

`MOM(values, date, ["month"])`

The total for the previous month. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `MOM(revenue, order_date)`

### MOM_PCT

`MOM_PCT(values, date, ["month"])`

Change against the previous month, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `MOM_PCT(revenue, order_date)`

### MTD

`MTD(values, date [BY group, ...])`

Total since the start of the month, up to and including each row's date.

Exempel: `MTD(revenue, order_date)`

### QOQ

`QOQ(values, date, ["quarter"])`

The total for the previous quarter. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `QOQ(revenue, order_date)`

### QOQ_PCT

`QOQ_PCT(values, date, ["quarter"])`

Change against the previous quarter, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `QOQ_PCT(revenue, order_date)`

### QTD

`QTD(values, date [BY group, ...])`

Total since the start of the quarter, up to and including each row's date.

Exempel: `QTD(revenue, order_date)`

### WOW

`WOW(values, date, ["week"])`

The total for the previous week. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `WOW(revenue, order_date)`

### WOW_PCT

`WOW_PCT(values, date, ["week"])`

Change against the previous week, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `WOW_PCT(revenue, order_date)`

### YOY

`YOY(values, date, ["month"])`

The total for the same period a year earlier. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `YOY(revenue, order_date)`

### YOY_PCT

`YOY_PCT(values, date, ["month"])`

Change against the same period a year earlier, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Exempel: `YOY_PCT(revenue, order_date)`

### YTD

`YTD(values, date [BY group, ...])`

Total since the start of the year, up to and including each row's date.

Exempel: `YTD(revenue, order_date)`

## Statistik

### COEFFICIENT_OF_VARIATION

`COEFFICIENT_OF_VARIATION(values)`

Standard deviation divided by the mean. Only in group steps.

Exempel: `COEFFICIENT_OF_VARIATION(revenue)`

### CORREL

`CORREL(y, x)`

Correlation of two columns, from -1 to 1. Only in group steps.

Exempel: `CORREL(revenue, ad_spend)`

### COUNTBLANK

`COUNTBLANK(values)`

Number of empty values. Only in group steps.

Exempel: `COUNTBLANK(revenue)`

### COVAR

`COVAR(y, x)`

Sample covariance of two columns. Only in group steps.

Exempel: `COVAR(revenue, ad_spend)`

### INTERCEPT

`INTERCEPT(y, x)`

Where the best straight line of y on x crosses y at x = 0. Only in group steps.

Exempel: `INTERCEPT(revenue, ad_spend)`

### RSQ

`RSQ(y, x)`

R squared: how much of y a straight line on x explains, 0 to 1. Only in group steps.

Exempel: `RSQ(revenue, ad_spend)`

### SLOPE

`SLOPE(y, x)`

Slope of the best straight line of y on x. Only in group steps.

Exempel: `SLOPE(revenue, ad_spend)`

### SPREAD

`SPREAD(values)`

Largest minus smallest value. Only in group steps.

Exempel: `SPREAD(revenue)`

### STDEV

`STDEV(values)`

Sample standard deviation: how spread out the values are. Only in group steps.

Exempel: `STDEV(revenue)`

### STDEVP

`STDEVP(values)`

Standard deviation of the whole population. Only in group steps.

Exempel: `STDEVP(revenue)`

### VAR

`VAR(values)`

Sample variance. Only in group steps.

Exempel: `VAR(revenue)`

### VARP

`VARP(values)`

Population variance. Only in group steps.

Exempel: `VARP(revenue)`

## Text

### CONCAT

`CONCAT(value1, value2, ...)`

Slår ihop värden till text. Operatorn & gör detsamma.

Exempel: `CONCAT(first_name, " ", last_name)`

### CONTAINS

`CONTAINS(text, "search")`

Sant när texten innehåller delen (skiftlägesokänsligt).

Exempel: `CONTAINS(product, "pro")`

### ENDSWITH

`ENDSWITH(text, "fixed text")`

True when the text ends with the fixed text, ignoring capitals.

Exempel: `ENDSWITH(email, "@example.com")`

### EXACT

`EXACT(text1, text2)`

True when two texts are identical, capitals included.

Exempel: `EXACT(code, "aB1")`

### FIND

`FIND(search, text)`

Position of the first match of the search text, counting from 1. 0 when not found.

Exempel: `FIND("@", email)`

### ISEMPTY

`ISEMPTY(text)`

True when the text is missing or has no characters.

Exempel: `ISEMPTY(comment)`

### ISNOTEMPTY

`ISNOTEMPTY(text)`

True when the text has at least one character.

Exempel: `ISNOTEMPTY(comment)`

### LEFT

`LEFT(text, count)`

De första tecknen.

Exempel: `LEFT(sku, 3)`

### LEN

`LEN(text)`

Antal tecken.

Exempel: `LEN(sku)`

### LOWER

`LOWER(text)`

Gemener.

Exempel: `LOWER(email)`

### LTRIM

`LTRIM(text)`

Removes spaces at the start.

Exempel: `LTRIM(name)`

### MID

`MID(text, start, count)`

Characters from the middle of the text. The first character is position 1.

Exempel: `MID(sku, 2, 3)`

### RIGHT

`RIGHT(text, count)`

De sista tecknen.

Exempel: `RIGHT(sku, 2)`

### RTRIM

`RTRIM(text)`

Removes spaces at the end.

Exempel: `RTRIM(name)`

### STARTSWITH

`STARTSWITH(text, "fixed text")`

True when the text starts with the fixed text, ignoring capitals.

Exempel: `STARTSWITH(sku, "AB")`

### SUBSTITUTE

`SUBSTITUTE(text, old, new)`

Byter ut text.

Exempel: `SUBSTITUTE(phone, "-", "")`

### TEXT

`TEXT(value)`

Gör om till text.

Exempel: `TEXT(qty) & " pcs"`

### TRIM

`TRIM(text)`

Tar bort mellanslag i båda ändar.

Exempel: `TRIM(name)`

### UPPER

`UPPER(text)`

Versaler.

Exempel: `UPPER(country)`

### VALUE

`VALUE(text)`

Gör om text till ett tal.

Exempel: `VALUE("12.5") + 1`

## Löpande summor och föregående rader

### CHANGE

`CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Difference from the row some rows before. Assumes one row per period, with no gaps.

Exempel: `CHANGE(revenue ORDER BY month)`

### DENSE_RANK

`DENSE_RANK(values [BY group, ...])`

Position by size, with ties sharing a rank and no gaps (1, 2, 2, 3).

Exempel: `DENSE_RANK(revenue BY region) <= 3`

### LAG

`LAG(values, [rows] ORDER BY order [BY group, ...])`

Värdet från en tidigare rad (1 rad bakåt som standard). Tomt före gruppens första rad.

Exempel: `LAG(revenue ORDER BY month)`

### LEAD

`LEAD(values, [rows] ORDER BY order [BY group, ...])`

The value some rows after this one in the order, or empty at the end.

Exempel: `LEAD(revenue ORDER BY month)`

### MOVING_AVG

`MOVING_AVG(values, rows ORDER BY order [BY group, ...])`

Medelvärde av nuvarande och föregående rader.

Exempel: `MOVING_AVG(revenue, 3 ORDER BY month)`

### MOVING_SUM

`MOVING_SUM(values, rows ORDER BY order [BY group, ...])`

Total over the last number of rows, the current one included.

Exempel: `MOVING_SUM(revenue, 3 ORDER BY month)`

### NTILE

`NTILE(values, groups [BY group, ...])`

Splits the rows into equal-count groups (4 is quartiles) and returns the group number.

### PCT_CHANGE

`PCT_CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Change from the row some rows before, as a fraction (0.1 is 10 percent). Assumes one row per period, with no gaps.

Exempel: `PCT_CHANGE(revenue ORDER BY month)`

### PERCENT_OF_TOTAL

`PERCENT_OF_TOTAL(values [BY group, ...])`

Each value as a fraction of the total, over all rows or per group.

Exempel: `PERCENT_OF_TOTAL(revenue BY region)`

### RANK

`RANK(values [BY group, ...])`

Placering inom gruppen, 1 är störst. Använd RANK(...) <= 3 för de tre största per grupp.

Exempel: `RANK(revenue BY region) <= 3`

### ROW_NUMBER

`ROW_NUMBER(ORDER BY order [BY group, ...])`

Number the rows 1, 2, 3 in the given order.

### RUNNING_AVG

`RUNNING_AVG(values ORDER BY order [BY group, ...])`

Average of all rows up to and including each row.

Exempel: `RUNNING_AVG(revenue ORDER BY month)`

### RUNNING_COUNT

`RUNNING_COUNT(ORDER BY order [BY group, ...])`

Number of rows so far.

### RUNNING_MAX

`RUNNING_MAX(values ORDER BY order [BY group, ...])`

Largest value so far.

Exempel: `RUNNING_MAX(revenue ORDER BY month)`

### RUNNING_MIN

`RUNNING_MIN(values ORDER BY order [BY group, ...])`

Smallest value so far.

Exempel: `RUNNING_MIN(revenue ORDER BY month)`

### RUNNING_SUM

`RUNNING_SUM(values ORDER BY order [BY group, ...])`

Löpande summa i ORDER BY-ordning (radordning utan), omstartad i varje grupp.

Exempel: `RUNNING_SUM(revenue ORDER BY month)`
