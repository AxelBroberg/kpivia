# Référence des fonctions de formule

Voici toutes les fonctions que vous pouvez utiliser dans la barre de formule de la grille d’analyse et dans les boîtes de dialogue d’étape. Les noms ne sont pas sensibles à la casse. Les colonnes s’écrivent `revenue`, ou `[Net revenue]` lorsque le nom contient des espaces ou des symboles. Voir [Analyser les données comme dans un tableur](spreadsheet-analysis.md) pour savoir comment les formules s’intègrent dans une analyse.

::: info
Cette page est générée à partir de la liste de fonctions du moteur en cours d’exécution ; ne la modifiez pas à la main.
:::

## Totaux et groupes

### AVERAGEIFS

`AVERAGEIFS(values, condition1, [condition2, ...])`

Moyenne des valeurs des lignes qui remplissent toutes les conditions.

Exemple : `AVERAGEIFS(values, status = "won", [condition2, ...])`

### AVG

`AVG(values [BY group, ...])`

Moyenne des valeurs.

Exemple : `AVG(revenue)`

### COUNT

`COUNT([values] [BY group, ...])`

Nombre de lignes, ou de valeurs non vides lorsqu’une colonne est fournie.

Exemple : `COUNT()`

### COUNTD

`COUNTD(values [BY group, ...])`

Nombre de valeurs différentes. Uniquement dans les étapes de regroupement.

Exemple : `COUNTD(revenue)`

### COUNTIFS

`COUNTIFS(condition1, [condition2, ...])`

Nombre de lignes qui remplissent toutes les conditions.

Exemple : `COUNTIFS(status = "won", [condition2, ...])`

### MAX

`MAX(values [BY group, ...])`

Plus grande valeur.

Exemple : `MAX(revenue)`

### MAXIFS

`MAXIFS(values, condition1, [condition2, ...])`

Plus grande valeur parmi les lignes qui remplissent toutes les conditions.

Exemple : `MAXIFS(values, status = "won", [condition2, ...])`

### MEDIAN

`MEDIAN(values [BY group, ...])`

Valeur médiane. Uniquement dans les étapes de regroupement.

Exemple : `MEDIAN(revenue)`

### MIN

`MIN(values [BY group, ...])`

Plus petite valeur.

Exemple : `MIN(revenue)`

### MINIFS

`MINIFS(values, condition1, [condition2, ...])`

Plus petite valeur parmi les lignes qui remplissent toutes les conditions.

Exemple : `MINIFS(values, status = "won", [condition2, ...])`

### SUM

`SUM(values [BY group, ...])`

Total des valeurs.

Exemple : `SUM(revenue)`

### SUMIFS

`SUMIFS(values, condition1, [condition2, ...])`

Total des valeurs des lignes qui remplissent toutes les conditions.

Exemple : `SUMIFS(values, status = "won", [condition2, ...])`

### SUMPRODUCT

`SUMPRODUCT(a, b [BY group, ...])`

Somme des produits de deux colonnes, par exemple prix fois quantité.

Exemple : `SUMPRODUCT(price, qty)`

### WEIGHTED_AVG

`WEIGHTED_AVG(values, weights)`

Moyenne des valeurs pondérée par une autre colonne. Uniquement dans les étapes de regroupement.

Exemple : `WEIGHTED_AVG(price, qty)`

## Dates

### DATE_TRUNC

`DATE_TRUNC(date, "month")`

Arrondit une date au début du jour, de la semaine (lundi), du mois, du trimestre ou de l’année.

Exemple : `DATE_TRUNC(order_date, "month")`

### DATEADD

`DATEADD(date, amount, "day")`

Ajoute (ou soustrait, avec un nombre négatif) des jours, des mois, etc. Les fins de mois sont respectées.

### DATEDIFF

`DATEDIFF(start, end, "day")`

Nombre d’unités entières entre deux dates (fin moins début). Unités : day, month, quarter, year.

Exemple : `DATEDIFF(signup_date, order_date, "day")`

### DAY

`DAY(date)`

Le jour du mois.

### END_OF_QUARTER

`END_OF_QUARTER(date)`

Le dernier jour du trimestre de la date.

### END_OF_WEEK

`END_OF_WEEK(date)`

Le dimanche de la semaine de la date.

### END_OF_YEAR

`END_OF_YEAR(date)`

Le dernier jour de l’année de la date.

### EOMONTH

`EOMONTH(date, [months])`

Le dernier jour du mois, éventuellement décalé de quelques mois.

### HOUR

`HOUR(date)`

L’heure (0 à 23) d’un horodatage.

### ISWEEKEND

`ISWEEKEND(date)`

Vrai pour le samedi et le dimanche.

### MONTH

`MONTH(date)`

Le mois (1 à 12) d’une date.

### QUARTER

`QUARTER(date)`

Le trimestre (1 à 4) d’une date.

### START_OF_MONTH

`START_OF_MONTH(date)`

Le premier jour du mois de la date.

### START_OF_QUARTER

`START_OF_QUARTER(date)`

Le premier jour du trimestre de la date.

### START_OF_WEEK

`START_OF_WEEK(date)`

Le lundi de la semaine de la date.

### START_OF_YEAR

`START_OF_YEAR(date)`

Le premier jour de l’année de la date.

### TODAY

`TODAY()`

La date du jour, relevée à l’exécution de la requête.

Exemple : `DATEDIFF(order_date, TODAY(), "day")`

### WEEK

`WEEK(date)`

Le numéro de semaine ISO.

### WEEKDAY

`WEEKDAY(date)`

Le jour de la semaine, lundi = 1 à dimanche = 7.

### YEAR

`YEAR(date)`

L’année d’une date.

## Logique

### AND

`AND(condition1, condition2, ...)`

Vrai lorsque toutes les conditions sont vraies.

### BETWEEN

`BETWEEN(value, low, high)`

Vrai lorsqu’une valeur se situe entre deux limites, bornes incluses.

Exemple : `BETWEEN(revenue, 100, 500)`

### COALESCE

`COALESCE(value1, value2, ...)`

La première valeur qui n’est pas vide.

### IF

`IF(condition, then, [else])`

Une valeur lorsqu’une condition est vraie, une autre lorsqu’elle ne l’est pas.

Exemple : `IF(revenue > 1000, "big", "small")`

### IFERROR

`IFERROR(value, fallback)`

La valeur, ou une valeur de repli lorsqu’elle est vide. La division par zéro donne déjà une valeur vide, donc ce cas est aussi couvert.

Exemple : `IFERROR(profit / revenue, 0)`

### IFS

`IFS(condition1, value1, [condition2, value2, ...])`

La valeur de la première condition vraie. Terminez par TRUE pour couvrir tous les autres cas.

Exemple : `IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")`

### IN

`IN(value, option1, option2, ...)`

Vrai lorsque la valeur est égale à l’une des options.

Exemple : `IN(country, "SE", "NO", "DK")`

### ISBLANK

`ISBLANK(value)`

Vrai lorsque la valeur est vide (NULL).

### ISNOTBLANK

`ISNOTBLANK(value)`

Vrai lorsque la valeur n’est pas vide.

### NOT

`NOT(condition)`

Inverse une condition.

### NOT_IN

`NOT_IN(value, option1, option2, ...)`

Vrai lorsque la valeur n’est égale à aucune des options.

Exemple : `NOT_IN(country, "SE", "NO", "DK")`

### NULLIF

`NULLIF(value, other)`

Vide lorsque les deux valeurs sont égales, sinon la première.

Exemple : `NULLIF(status, "unknown")`

### OR

`OR(condition1, condition2, ...)`

Vrai lorsqu’au moins une condition est vraie.

### SWITCH

`SWITCH(value, match1, result1, [match2, result2, ...], [default])`

Compare une valeur à une liste et renvoie le résultat de la première correspondance, ou une valeur par défaut.

Exemple : `SWITCH(country, "SE", "Nordics", "NO", "Nordics", "Other")`

### XOR

`XOR(condition1, condition2)`

Vrai lorsque exactement une des deux conditions est vraie.

## Recherche

### XLOOKUP

`XLOOKUP(value, keys, results, [if_missing])`

Trouve la ligne dont la clé est égale à une valeur et en renvoie une autre colonne, comme XLOOKUP d’Excel sur les mêmes données. Si plusieurs lignes correspondent, le plus grand résultat est utilisé.

Exemple : `XLOOKUP(region, region, budget)`

## Mathématiques

### ABS

`ABS(number)`

Valeur absolue.

### ACOS

`ACOS(number)`

Arc cosinus, en radians.

### ASIN

`ASIN(number)`

Arc sinus, en radians.

### ATAN

`ATAN(number)`

Arc tangente, en radians.

### CEILING

`CEILING(number)`

Arrondit à l’entier supérieur.

### CLAMP

`CLAMP(number, low, high)`

Maintient un nombre entre une limite basse et une limite haute.

Exemple : `CLAMP(score, 0, 100)`

### COS

`COS(number)`

Cosinus d’un angle en radians.

### DEGREES

`DEGREES(number)`

Convertit des radians en degrés.

### EXP

`EXP(number)`

e élevé à une puissance.

### FLOOR

`FLOOR(number)`

Arrondit à l’entier inférieur.

### GREATEST

`GREATEST(value1, value2, ...)`

La plus grande de plusieurs valeurs ; les valeurs vides sont ignorées.

Exemple : `GREATEST(revenue, 100)`

### INT

`INT(number)`

Arrondit à l’entier inférieur.

### ISEVEN

`ISEVEN(number)`

Vrai pour les entiers pairs.

### ISODD

`ISODD(number)`

Vrai pour les entiers impairs.

### LEAST

`LEAST(value1, value2, ...)`

La plus petite de plusieurs valeurs ; les valeurs vides sont ignorées.

Exemple : `LEAST(revenue, 100)`

### LN

`LN(number)`

Logarithme népérien.

### LOG

`LOG(number, [base])`

Logarithme dans une base (10 par défaut).

### LOG10

`LOG10(number)`

Logarithme en base 10.

### MOD

`MOD(number, divisor)`

Le reste de la division. Vide en cas de division par zéro.

Exemple : `MOD(order_no, 2)`

### PI

`PI()`

Le nombre pi.

### POWER

`POWER(number, exponent)`

Un nombre élevé à une puissance. Identique à ^.

### RADIANS

`RADIANS(number)`

Convertit des degrés en radians.

### ROUND

`ROUND(number, [decimals])`

Arrondit à un nombre de décimales (0 par défaut).

Exemple : `ROUND(revenue / orders, 2)`

### SAFE_DIVIDE

`SAFE_DIVIDE(number, divisor)`

Divise, en donnant une valeur vide plutôt qu’une erreur lorsque le diviseur est zéro. L’opérateur / le fait déjà.

### SIGN

`SIGN(number)`

-1, 0 ou 1 selon le signe du nombre.

### SIN

`SIN(number)`

Sinus d’un angle en radians.

### SQRT

`SQRT(number)`

Racine carrée.

### SQUARE

`SQUARE(number)`

Un nombre multiplié par lui-même.

### TAN

`TAN(number)`

Tangente d’un angle en radians.

### TRUNC

`TRUNC(number)`

Supprime les décimales sans arrondir.

### ZN

`ZN(number)`

Le nombre, ou 0 lorsqu’il est vide.

Exemple : `ZN(revenue) - ZN(cost)`

## Calculs de période

### COHORT_INDEX

`COHORT_INDEX(cohort_start, date, ["month"])`

Nombre de périodes entières séparant une date du début de sa cohorte. À associer à MIN(date BY customer) pour obtenir la première date de chaque client.

Exemple : `COHORT_INDEX(MIN(order_date BY customer), order_date)`

### MOM

`MOM(values, date, ["month"])`

Le total du mois précédent. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `MOM(revenue, order_date)`

### MOM_PCT

`MOM_PCT(values, date, ["month"])`

Variation par rapport au mois précédent, sous forme de fraction : 0.1 correspond à une hausse de 10 %. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `MOM_PCT(revenue, order_date)`

### MTD

`MTD(values, date [BY group, ...])`

Total depuis le début du mois, jusqu’à la date de chaque ligne incluse.

Exemple : `MTD(revenue, order_date)`

### QOQ

`QOQ(values, date, ["quarter"])`

Le total du trimestre précédent. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `QOQ(revenue, order_date)`

### QOQ_PCT

`QOQ_PCT(values, date, ["quarter"])`

Variation par rapport au trimestre précédent, sous forme de fraction : 0.1 correspond à une hausse de 10 %. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `QOQ_PCT(revenue, order_date)`

### QTD

`QTD(values, date [BY group, ...])`

Total depuis le début du trimestre, jusqu’à la date de chaque ligne incluse.

Exemple : `QTD(revenue, order_date)`

### WOW

`WOW(values, date, ["week"])`

Le total de la semaine précédente. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `WOW(revenue, order_date)`

### WOW_PCT

`WOW_PCT(values, date, ["week"])`

Variation par rapport à la semaine précédente, sous forme de fraction : 0.1 correspond à une hausse de 10 %. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `WOW_PCT(revenue, order_date)`

### YOY

`YOY(values, date, ["month"])`

Le total de la même période un an plus tôt. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `YOY(revenue, order_date)`

### YOY_PCT

`YOY_PCT(values, date, ["month"])`

Variation par rapport à la même période un an plus tôt, sous forme de fraction : 0.1 correspond à une hausse de 10 %. Les lignes sont associées par période ; regroupez d’abord par cette période pour obtenir le résultat le plus rapide.

Exemple : `YOY_PCT(revenue, order_date)`

### YTD

`YTD(values, date [BY group, ...])`

Total depuis le début de l’année, jusqu’à la date de chaque ligne incluse.

Exemple : `YTD(revenue, order_date)`

## Statistiques

### COEFFICIENT_OF_VARIATION

`COEFFICIENT_OF_VARIATION(values)`

Écart type divisé par la moyenne. Uniquement dans les étapes de regroupement.

Exemple : `COEFFICIENT_OF_VARIATION(revenue)`

### CORREL

`CORREL(y, x)`

Corrélation de deux colonnes, de -1 à 1. Uniquement dans les étapes de regroupement.

Exemple : `CORREL(revenue, ad_spend)`

### COUNTBLANK

`COUNTBLANK(values)`

Nombre de valeurs vides. Uniquement dans les étapes de regroupement.

Exemple : `COUNTBLANK(revenue)`

### COVAR

`COVAR(y, x)`

Covariance d’échantillon de deux colonnes. Uniquement dans les étapes de regroupement.

Exemple : `COVAR(revenue, ad_spend)`

### INTERCEPT

`INTERCEPT(y, x)`

Point où la meilleure droite de y en fonction de x coupe l’axe y, pour x = 0. Uniquement dans les étapes de regroupement.

Exemple : `INTERCEPT(revenue, ad_spend)`

### RSQ

`RSQ(y, x)`

R carré : la part de y qu’explique une droite en fonction de x, de 0 à 1. Uniquement dans les étapes de regroupement.

Exemple : `RSQ(revenue, ad_spend)`

### SLOPE

`SLOPE(y, x)`

Pente de la meilleure droite de y en fonction de x. Uniquement dans les étapes de regroupement.

Exemple : `SLOPE(revenue, ad_spend)`

### SPREAD

`SPREAD(values)`

Plus grande valeur moins plus petite valeur. Uniquement dans les étapes de regroupement.

Exemple : `SPREAD(revenue)`

### STDEV

`STDEV(values)`

Écart type d’échantillon : la dispersion des valeurs. Uniquement dans les étapes de regroupement.

Exemple : `STDEV(revenue)`

### STDEVP

`STDEVP(values)`

Écart type de la population entière. Uniquement dans les étapes de regroupement.

Exemple : `STDEVP(revenue)`

### VAR

`VAR(values)`

Variance d’échantillon. Uniquement dans les étapes de regroupement.

Exemple : `VAR(revenue)`

### VARP

`VARP(values)`

Variance de la population. Uniquement dans les étapes de regroupement.

Exemple : `VARP(revenue)`

## Texte

### CONCAT

`CONCAT(value1, value2, ...)`

Joint des valeurs sous forme de texte. Les valeurs vides comptent comme du texte vide. Identique à &.

Exemple : `CONCAT(first_name, " ", last_name)`

### CONTAINS

`CONTAINS(text, "search")`

Vrai lorsque le texte contient le texte fixe, sans tenir compte de la casse.

Exemple : `CONTAINS(product, "pro")`

### ENDSWITH

`ENDSWITH(text, "fixed text")`

Vrai lorsque le texte se termine par le texte fixe, sans tenir compte de la casse.

### EXACT

`EXACT(text1, text2)`

Vrai lorsque deux textes sont identiques, casse comprise.

### FIND

`FIND(search, text)`

Position de la première occurrence du texte recherché, en comptant à partir de 1. 0 si introuvable.

Exemple : `FIND("@", email)`

### LEFT

`LEFT(text, count)`

Les premiers caractères du texte.

Exemple : `LEFT(sku, 3)`

### LEN

`LEN(text)`

Nombre de caractères.

### LOWER

`LOWER(text)`

Texte en minuscules.

### LTRIM

`LTRIM(text)`

Supprime les espaces au début.

### MID

`MID(text, start, count)`

Caractères pris au milieu du texte. Le premier caractère est en position 1.

### RIGHT

`RIGHT(text, count)`

Les derniers caractères du texte.

### RTRIM

`RTRIM(text)`

Supprime les espaces à la fin.

### STARTSWITH

`STARTSWITH(text, "fixed text")`

Vrai lorsque le texte commence par le texte fixe, sans tenir compte de la casse.

### SUBSTITUTE

`SUBSTITUTE(text, old, new)`

Remplace du texte.

### TEXT

`TEXT(value)`

Transforme n’importe quelle valeur en texte.

### TRIM

`TRIM(text)`

Supprime les espaces aux deux extrémités.

### UPPER

`UPPER(text)`

Texte en majuscules.

### VALUE

`VALUE(text)`

Transforme un texte tel que "12.5" en nombre. Vide si ce n’est pas un nombre.

## Cumuls et lignes précédentes

### CHANGE

`CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Écart avec la ligne située quelques lignes avant. Suppose une ligne par période, sans trou.

Exemple : `CHANGE(revenue ORDER BY month)`

### DENSE_RANK

`DENSE_RANK(values [BY group, ...])`

Position selon la taille, les ex æquo partageant un rang et sans trou (1, 2, 2, 3).

Exemple : `DENSE_RANK(revenue BY region) <= 3`

### LAG

`LAG(values, [rows] ORDER BY order [BY group, ...])`

La valeur située quelques lignes avant celle-ci dans l’ordre, ou vide au début.

Exemple : `LAG(revenue ORDER BY month)`

### LEAD

`LEAD(values, [rows] ORDER BY order [BY group, ...])`

La valeur située quelques lignes après celle-ci dans l’ordre, ou vide à la fin.

Exemple : `LEAD(revenue ORDER BY month)`

### MOVING_AVG

`MOVING_AVG(values, rows ORDER BY order [BY group, ...])`

Moyenne sur les dernières lignes, la ligne courante incluse.

Exemple : `MOVING_AVG(revenue, 3 ORDER BY month)`

### MOVING_SUM

`MOVING_SUM(values, rows ORDER BY order [BY group, ...])`

Total sur les dernières lignes, la ligne courante incluse.

Exemple : `MOVING_SUM(revenue, 3 ORDER BY month)`

### NTILE

`NTILE(values, groups [BY group, ...])`

Répartit les lignes en groupes de même effectif (4 donne des quartiles) et renvoie le numéro du groupe.

### PCT_CHANGE

`PCT_CHANGE(values, [rows] ORDER BY order [BY group, ...])`

Variation par rapport à la ligne située quelques lignes avant, sous forme de fraction (0.1 correspond à 10 pour cent). Suppose une ligne par période, sans trou.

Exemple : `PCT_CHANGE(revenue ORDER BY month)`

### PERCENT_OF_TOTAL

`PERCENT_OF_TOTAL(values [BY group, ...])`

Chaque valeur sous forme de fraction du total, sur toutes les lignes ou par groupe.

Exemple : `PERCENT_OF_TOTAL(revenue BY region)`

### RANK

`RANK(values [BY group, ...])`

Position selon la taille, les ex æquo partageant un rang et laissant des trous (1, 2, 2, 4).

Exemple : `RANK(revenue BY region) <= 3`

### ROW_NUMBER

`ROW_NUMBER(ORDER BY order [BY group, ...])`

Numérote les lignes 1, 2, 3 dans l’ordre donné.

### RUNNING_AVG

`RUNNING_AVG(values ORDER BY order [BY group, ...])`

Moyenne de toutes les lignes jusqu’à chaque ligne incluse.

Exemple : `RUNNING_AVG(revenue ORDER BY month)`

### RUNNING_COUNT

`RUNNING_COUNT(ORDER BY order [BY group, ...])`

Nombre de lignes jusqu’ici.

### RUNNING_MAX

`RUNNING_MAX(values ORDER BY order [BY group, ...])`

Plus grande valeur jusqu’ici.

Exemple : `RUNNING_MAX(revenue ORDER BY month)`

### RUNNING_MIN

`RUNNING_MIN(values ORDER BY order [BY group, ...])`

Plus petite valeur jusqu’ici.

Exemple : `RUNNING_MIN(revenue ORDER BY month)`

### RUNNING_SUM

`RUNNING_SUM(values ORDER BY order [BY group, ...])`

Total cumulé jusqu’à chaque ligne incluse.

Exemple : `RUNNING_SUM(revenue ORDER BY month)`
