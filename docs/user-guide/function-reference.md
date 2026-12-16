# Formula function reference

These are all functions you can use in the analysis grid's formula bar and in step dialogs. Names are not case-sensitive. Columns are written as `revenue`, or `[Net revenue]` when the name has spaces or symbols. See [Spreadsheet analysis](spreadsheet-analysis.md) for how formulas fit into an analysis.

::: info
This page is generated from the function list of the running engine; do not edit it by hand.
:::

## Totals and groups

### AVERAGEIFS

`AVERAGEIFS(values, condition1, [condition2, ...])`

Average of the values for rows that meet every condition.

Example: `AVERAGEIFS(values, status = "won", [condition2, ...])`

### AVG

`AVG(values [BY group, ...])`

Average of the values.

Example: `AVG(revenue)`

### COUNT

`COUNT([values] [BY group, ...])`

Number of rows, or of non-empty values when given a column.

Example: `COUNT()`

### COUNTD

`COUNTD(values [BY group, ...])`

Number of different values. Only in group steps.

Example: `COUNTD(revenue)`

### COUNTIFS

`COUNTIFS(condition1, [condition2, ...])`

Number of rows that meet every condition.

Example: `COUNTIFS(status = "won", [condition2, ...])`

### MAX

`MAX(values [BY group, ...])`

Largest value.

Example: `MAX(revenue)`

### MAXIFS

`MAXIFS(values, condition1, [condition2, ...])`

Largest value among rows that meet every condition.

Example: `MAXIFS(values, status = "won", [condition2, ...])`

### MEDIAN

`MEDIAN(values [BY group, ...])`

Middle value. Only in group steps.

Example: `MEDIAN(revenue)`

### MIN

`MIN(values [BY group, ...])`

Smallest value.

Example: `MIN(revenue)`

### MINIFS

`MINIFS(values, condition1, [condition2, ...])`

Smallest value among rows that meet every condition.

Example: `MINIFS(values, status = "won", [condition2, ...])`

### SUM

`SUM(values [BY group, ...])`

Total of the values.

Example: `SUM(revenue)`

### SUMIFS

`SUMIFS(values, condition1, [condition2, ...])`

Total of the values for rows that meet every condition.

Example: `SUMIFS(values, status = "won", [condition2, ...])`

### SUMPRODUCT

`SUMPRODUCT(a, b [BY group, ...])`

Sum of the products of two columns, such as price times quantity.

Example: `SUMPRODUCT(price, qty)`

### WEIGHTED_AVG

`WEIGHTED_AVG(values, weights)`

Average of values weighted by another column. Only in group steps.

Example: `WEIGHTED_AVG(price, qty)`

## Dates

### DATE_TRUNC

`DATE_TRUNC(date, "month")`

Rounds a date down to the start of a day, week (Monday), month, quarter or year.

Example: `DATE_TRUNC(order_date, "month")`

### DATEADD

`DATEADD(date, amount, "day")`

Adds (or subtracts, with a negative number) days, months and so on. Month ends are respected.

### DATEDIFF

`DATEDIFF(start, end, "day")`

Whole units between two dates (end minus start). Units: day, month, quarter, year.

Example: `DATEDIFF(signup_date, order_date, "day")`

### DAY

`DAY(date)`

The day of the month.

### END_OF_QUARTER

`END_OF_QUARTER(date)`

The last day of the date's quarter.

### END_OF_WEEK

`END_OF_WEEK(date)`

The Sunday of the date's week.

### END_OF_YEAR

`END_OF_YEAR(date)`

The last day of the date's year.

### EOMONTH

`EOMONTH(date, [months])`

The last day of the month, optionally some months away.

### HOUR

`HOUR(date)`

The hour (0 to 23) of a timestamp.

### ISWEEKEND

`ISWEEKEND(date)`

True for Saturday and Sunday.

### MONTH

`MONTH(date)`

The month (1 to 12) of a date.

### QUARTER

`QUARTER(date)`

The quarter (1 to 4) of a date.

### START_OF_MONTH

`START_OF_MONTH(date)`

The first day of the date's month.

### START_OF_QUARTER

`START_OF_QUARTER(date)`

The first day of the date's quarter.

### START_OF_WEEK

`START_OF_WEEK(date)`

The Monday of the date's week.

### START_OF_YEAR

`START_OF_YEAR(date)`

The first day of the date's year.

### TODAY

`TODAY()`

Today's date, taken when the query runs.

Example: `DATEDIFF(order_date, TODAY(), "day")`

### WEEK

`WEEK(date)`

The ISO week number.

### WEEKDAY

`WEEKDAY(date)`

The weekday, Monday = 1 to Sunday = 7.

### YEAR

`YEAR(date)`

The year of a date.

## logical

### AND

`AND(condition1, condition2, ...)`

True when every condition is true.

### BETWEEN

`BETWEEN(value, low, high)`

True when a value lies between two limits, both included.

Example: `BETWEEN(revenue, 100, 500)`

### COALESCE

`COALESCE(value1, value2, ...)`

The first value that is not empty.

### IF

`IF(condition, then, [else])`

One value when a condition is true, another when it is not.

Example: `IF(revenue > 1000, "big", "small")`

### IFERROR

`IFERROR(value, fallback)`

The value, or a fallback when it is empty. Division by zero is already empty, so this also covers it.

Example: `IFERROR(profit / revenue, 0)`

### IFS

`IFS(condition1, value1, [condition2, value2, ...])`

The value of the first condition that is true. End with TRUE for a catch-all.

Example: `IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")`

### IN

`IN(value, option1, option2, ...)`

True when the value equals any of the options.

Example: `IN(country, "SE", "NO", "DK")`

### ISBLANK

`ISBLANK(value)`

True when the value is empty (NULL).

### ISNOTBLANK

`ISNOTBLANK(value)`

True when the value is not empty.

### NOT

`NOT(condition)`

Reverses a condition.

### NOT_IN

`NOT_IN(value, option1, option2, ...)`

True when the value equals none of the options.

Example: `NOT_IN(country, "SE", "NO", "DK")`

### NULLIF

`NULLIF(value, other)`

Empty when the two values are equal, otherwise the first.

Example: `NULLIF(status, "unknown")`

### OR

`OR(condition1, condition2, ...)`

True when any condition is true.

### SWITCH

`SWITCH(value, match1, result1, [match2, result2, ...], [default])`

Match a value against a list and return the result for the first match, or a default.

Example: `SWITCH(country, "SE", "Nordics", "NO", "Nordics", "Other")`

### XOR

`XOR(condition1, condition2)`

True when exactly one of two conditions is true.

## Lookup

### XLOOKUP

`XLOOKUP(value, keys, results, [if_missing])`

Finds the row whose key equals a value and returns another column from it, like Excel's XLOOKUP over the same data. If several rows match, the largest result is used.

Example: `XLOOKUP(region, region, budget)`

## Math

### ABS

`ABS(number)`

Absolute value.

### ACOS

`ACOS(number)`

Arccosine, in radians.

### ASIN

`ASIN(number)`

Arcsine, in radians.

### ATAN

`ATAN(number)`

Arctangent, in radians.

### CEILING

`CEILING(number)`

Rounds up to a whole number.

### CLAMP

`CLAMP(number, low, high)`

Keeps a number between a low and a high limit.

Example: `CLAMP(score, 0, 100)`

### COS

`COS(number)`

Cosine of an angle in radians.

### DEGREES

`DEGREES(number)`

Radians to degrees.

### EXP

`EXP(number)`

e raised to a power.

### FLOOR

`FLOOR(number)`

Rounds down to a whole number.

### GREATEST

`GREATEST(value1, value2, ...)`

The largest of several values; empty values are ignored.

Example: `GREATEST(revenue, 100)`

### INT

`INT(number)`

Rounds down to a whole number.

### ISEVEN

`ISEVEN(number)`

True for even whole numbers.

### ISODD

`ISODD(number)`

True for odd whole numbers.

### LEAST

`LEAST(value1, value2, ...)`

The smallest of several values; empty values are ignored.

Example: `LEAST(revenue, 100)`

### LN

`LN(number)`

Natural logarithm.

### LOG

`LOG(number, [base])`

Logarithm to a base (10 by default).

### LOG10

`LOG10(number)`

Base-10 logarithm.

### MOD

`MOD(number, divisor)`

The remainder after dividing. Empty when dividing by zero.

Example: `MOD(order_no, 2)`

### PI

`PI()`

The number pi.

### POWER

`POWER(number, exponent)`

A number raised to a power. Same as ^.

### RADIANS

`RADIANS(number)`

Degrees to radians.

### ROUND

`ROUND(number, [decimals])`

Rounds to a number of decimals (0 by default).

Example: `ROUND(revenue / orders, 2)`

### SAFE_DIVIDE

`SAFE_DIVIDE(number, divisor)`

Divides, giving empty instead of an error when the divisor is zero. The / operator already does this.

### SIGN

`SIGN(number)`

-1, 0 or 1 by the sign of the number.

### SIN

`SIN(number)`

Sine of an angle in radians.

### SQRT

`SQRT(number)`

Square root.

### SQUARE

`SQUARE(number)`

A number times itself.

### TAN

`TAN(number)`

Tangent of an angle in radians.

### TRUNC

`TRUNC(number)`

Drops the decimals without rounding.

### ZN

`ZN(number)`

The number, or 0 when it is empty.

Example: `ZN(revenue) - ZN(cost)`

## Period calculations

### COHORT_INDEX

`COHORT_INDEX(cohort_start, date, ["month"])`

How many whole periods a date is after its cohort's start. Pair with MIN(date BY customer) to get each customer's first date.

Example: `COHORT_INDEX(MIN(order_date BY customer), order_date)`

### MOM

`MOM(values, date, ["month"])`

The total for the previous month. Rows are matched by period, so group by that period first for the fastest result.

Example: `MOM(revenue, order_date)`

### MOM_PCT

`MOM_PCT(values, date, ["month"])`

Change against the previous month, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Example: `MOM_PCT(revenue, order_date)`

### MTD

`MTD(values, date [BY group, ...])`

Total since the start of the month, up to and including each row's date.

Example: `MTD(revenue, order_date)`

### QOQ

`QOQ(values, date, ["quarter"])`

The total for the previous quarter. Rows are matched by period, so group by that period first for the fastest result.

Example: `QOQ(revenue, order_date)`

### QOQ_PCT

`QOQ_PCT(values, date, ["quarter"])`

Change against the previous quarter, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Example: `QOQ_PCT(revenue, order_date)`

### QTD

`QTD(values, date [BY group, ...])`

Total since the start of the quarter, up to and including each row's date.

Example: `QTD(revenue, order_date)`

### WOW

`WOW(values, date, ["week"])`

The total for the previous week. Rows are matched by period, so group by that period first for the fastest result.

Example: `WOW(revenue, order_date)`

### WOW_PCT

`WOW_PCT(values, date, ["week"])`

Change against the previous week, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Example: `WOW_PCT(revenue, order_date)`

### YOY

`YOY(values, date, ["month"])`

The total for the same period a year earlier. Rows are matched by period, so group by that period first for the fastest result.

Example: `YOY(revenue, order_date)`

### YOY_PCT

`YOY_PCT(values, date, ["month"])`

Change against the same period a year earlier, as a fraction: 0.1 is 10% up. Rows are matched by period, so group by that period first for the fastest result.

Example: `YOY_PCT(revenue, order_date)`

### YTD

`YTD(values, date [BY group, ...])`

Total since the start of the year, up to and including each row's date.

Example: `YTD(revenue, order_date)`

## Statistics

### COEFFICIENT_OF_VARIATION

`COEFFICIENT_OF_VARIATION(values)`

Standard deviation divided by the mean. Only in group steps.

Example: `COEFFICIENT_OF_VARIATION(revenue)`

### CORREL

`CORREL(y, x)`

Correlation of two columns, from -1 to 1. Only in group steps.

Example: `CORREL(revenue, ad_spend)`

### COUNTBLANK

`COUNTBLANK(values)`

Number of empty values. Only in group steps.

Example: `COUNTBLANK(revenue)`

### COVAR

`COVAR(y, x)`

Sample covariance of two columns. Only in group steps.

Example: `COVAR(revenue, ad_spend)`

### INTERCEPT

`INTERCEPT(y, x)`

Where the best straight line of y on x crosses y at x = 0. Only in group steps.

Example: `INTERCEPT(revenue, ad_spend)`

### RSQ

`RSQ(y, x)`

R squared: how much of y a straight line on x explains, 0 to 1. Only in group steps.

Example: `RSQ(revenue, ad_spend)`

### SLOPE

`SLOPE(y, x)`

Slope of the best straight line of y on x. Only in group steps.

Example: `SLOPE(revenue, ad_spend)`

### SPREAD

`SPREAD(values)`

Largest minus smallest value. Only in group steps.

Example: `SPREAD(revenue)`

### STDEV

`STDEV(values)`

Sample standard deviation: how spread out the values are. Only in group steps.

Example: `STDEV(revenue)`

### STDEVP

`STDEVP(values)`

Standard deviation of the whole population. Only in group steps.

Example: `STDEVP(revenue)`

### VAR

`VAR(values)`

Sample variance. Only in group steps.

Example: `VAR(revenue)`

### VARP

`VARP(values)`

Population variance. Only in group steps.

Example: `VARP(revenue)`

## Text

### CONCAT

`CONCAT(value1, value2, ...)`

Joins values as text. Empty values count as empty text. Same as &.

Example: `CONCAT(first_name, " ", last_name)`

### CONTAINS

`CONTAINS(text, "search")`

True when the text contains the fixed text, ignoring capitals.

Example: `CONTAINS(product, "pro")`

### ENDSWITH

`ENDSWITH(text, "fixed text")`

True when the text ends with the fixed text, ignoring capitals.

### EXACT

`EXACT(text1, text2)`

True when two texts are identical, capitals included.

### FIND

`FIND(search, text)`

Position of the first match of the search text, counting from 1. 0 when not found.

Example: `FIND("@", email)`

### LEFT

`LEFT(text, count)`

The first characters of the text.

Example: `LEFT(sku, 3)`

### LEN

`LEN(text)`

Number of characters.

### LOWER

`LOWER(text)`

Lower-case text.

### LTRIM

`LTRIM(text)`

Removes spaces at the start.

### MID

`MID(text, start, count)`

Characters from the middle of the text. The first character is position 1.

### RIGHT

`RIGHT(text, count)`

The last characters of the text.

### RTRIM

`RTRIM(text)`

Removes spaces at the end.

### STARTSWITH

`STARTSWITH(text, "fixed text")`

True when the text starts with the fixed text, ignoring capitals.

### SUBSTITUTE

`SUBSTITUTE(text, old, new)`

Replaces text.

### TEXT

`TEXT(value)`

Turns any value into text.

### TRIM

`TRIM(text)`

Removes spaces at both ends.

### UPPER

`UPPER(text)`

Upper-case text.

### VALUE

`VALUE(text)`

Turns text such as "12.5" into a number. Empty when it is not a number.

## Running totals and previous rows

### CHANGE

`CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Difference from the row some rows before. Assumes one row per period, with no gaps.

Example: `CHANGE(revenue ORDER BY month)`

### DENSE_RANK

`DENSE_RANK(values [BY group, ...])`

Position by size, with ties sharing a rank and no gaps (1, 2, 2, 3).

Example: `DENSE_RANK(revenue BY region) <= 3`

### LAG

`LAG(values, [rows] ORDER BY order [BY group, ...])`

The value some rows before this one in the order, or empty at the start.

Example: `LAG(revenue ORDER BY month)`

### LEAD

`LEAD(values, [rows] ORDER BY order [BY group, ...])`

The value some rows after this one in the order, or empty at the end.

Example: `LEAD(revenue ORDER BY month)`

### MOVING_AVG

`MOVING_AVG(values, rows ORDER BY order [BY group, ...])`

Average over the last number of rows, the current one included.

Example: `MOVING_AVG(revenue, 3 ORDER BY month)`

### MOVING_SUM

`MOVING_SUM(values, rows ORDER BY order [BY group, ...])`

Total over the last number of rows, the current one included.

Example: `MOVING_SUM(revenue, 3 ORDER BY month)`

### NTILE

`NTILE(values, groups [BY group, ...])`

Splits the rows into equal-count groups (4 is quartiles) and returns the group number.

### PCT_CHANGE

`PCT_CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Change from the row some rows before, as a fraction (0.1 is 10 percent). Assumes one row per period, with no gaps.

Example: `PCT_CHANGE(revenue ORDER BY month)`

### PERCENT_OF_TOTAL

`PERCENT_OF_TOTAL(values [BY group, ...])`

Each value as a fraction of the total, over all rows or per group.

Example: `PERCENT_OF_TOTAL(revenue BY region)`

### RANK

`RANK(values [BY group, ...])`

Position by size, with ties sharing a rank and leaving gaps (1, 2, 2, 4).

Example: `RANK(revenue BY region) <= 3`

### ROW_NUMBER

`ROW_NUMBER(ORDER BY order [BY group, ...])`

Number the rows 1, 2, 3 in the given order.

### RUNNING_AVG

`RUNNING_AVG(values ORDER BY order [BY group, ...])`

Average of all rows up to and including each row.

Example: `RUNNING_AVG(revenue ORDER BY month)`

### RUNNING_COUNT

`RUNNING_COUNT(ORDER BY order [BY group, ...])`

Number of rows so far.

### RUNNING_MAX

`RUNNING_MAX(values ORDER BY order [BY group, ...])`

Largest value so far.

Example: `RUNNING_MAX(revenue ORDER BY month)`

### RUNNING_MIN

`RUNNING_MIN(values ORDER BY order [BY group, ...])`

Smallest value so far.

Example: `RUNNING_MIN(revenue ORDER BY month)`

### RUNNING_SUM

`RUNNING_SUM(values ORDER BY order [BY group, ...])`

Cumulative total up to and including each row.

Example: `RUNNING_SUM(revenue ORDER BY month)`
