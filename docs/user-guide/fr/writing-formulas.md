# Écrire des formules

Les formules de la grille d’analyse ressemblent à celles d’un tableur. Cette page couvre les bases ; la [référence des fonctions](function-reference.md) liste chaque fonction avec un exemple.

## Les bases

| Vous voulez | Écrivez |
| --- | --- |
| Une colonne | `revenue`, ou `[Net revenue]` quand le nom contient des espaces, des points ou des symboles |
| Des nombres et du texte | `12`, `0.5`, `"won"` (doublez un guillemet pour en inclure un) |
| Vrai, faux, vide | `TRUE`, `FALSE`, `NULL` |
| Arithmétique | `+ - * / ^`, et `5%` pour 0,05 |
| Joindre du texte | `[First] & " " & [Last]` |
| Comparer | `= <> < <= > >=` |
| Combiner des tests | `AND`, `OR`, `NOT` |

Les noms de fonctions ne sont pas sensibles à la casse. Diviser par zéro donne une cellule vide, pas une erreur, et comparer avec une valeur vide donne vide (traité comme faux par les filtres) ; testez le vide avec `ISBLANK(x)`.

## Totaux

- `SUM(revenue)` additionne toute la colonne. `COUNT()` compte les lignes.
- Ajoutez **BY** pour obtenir un total par groupe tout en conservant chaque ligne : `SUM(revenue BY country)`. Cela facilite le calcul de parts : `revenue / SUM(revenue BY country)` est la part de chaque ligne dans son pays.
- `SUMIFS(revenue, status = "completed", country = "Sweden")` n’additionne que les lignes qui remplissent toutes les conditions. `COUNTIFS`, `AVERAGEIFS`, `MAXIFS` et `MINIFS` fonctionnent de la même façon.

## Cumuls, rangs et lignes précédentes

Les fonctions qui dépendent de l’ordre prennent **ORDER BY**, et peuvent recommencer par groupe avec **BY** :

```
RUNNING_SUM(revenue ORDER BY month BY country)
RANK(revenue BY country)
LAG(revenue, 1 ORDER BY month)
```

`RANK(...) <= 3` garde les trois premiers par groupe lorsqu’il est utilisé dans un filtre.

## Créer des groupes

```
IFS(revenue < 100, "Small", revenue < 500, "Medium", TRUE, "Large")
BUCKET(revenue, 0, 100, 500)
QUANTILE_BUCKET(revenue, 4)
TOP_N_OTHER(customer, 10, SUM(revenue))
```

`IFS` prend le premier test vrai ; terminez par `TRUE` pour « tout le reste ». `BUCKET` crée des tranches à partir de bornes et `QUANTILE_BUCKET` répartit en groupes de même taille. La boîte de dialogue **Répartir en groupes** fait la même chose sans formule.

## Dates et périodes

`DATE_TRUNC`, `DATEADD`, `DATEDIFF`, `TODAY` et les fonctions `START_OF_*` et `END_OF_*` gèrent les dates. Pour comparer des périodes, il existe `YTD`, `QTD` et `MTD` (total depuis le début de l’année, du trimestre ou du mois), `YOY`, `QOQ`, `MOM` et `WOW` (la même période un an, un trimestre, un mois ou une semaine plus tôt) et leurs versions `*_PCT` qui donnent la variation sous forme de fraction. Sur de grandes tables, regroupez d’abord par période pour que ces fonctions restent rapides. Toutes les bases de données ne prennent pas en charge toutes les parties de date ; si une fonction n’est pas disponible sur votre source de données, Kpivia l’indique.

## Bonnes habitudes

- Nommez clairement les nouvelles colonnes (« Part du chiffre d’affaires du pays ») pour que la liste des étapes se lise comme une histoire.
- Procédez par petites étapes : ajoutez une colonne, vérifiez-la, puis passez à la suivante.
- Si une formule est lente sur une grande table, regroupez d’abord et calculez sur le résultat regroupé.
