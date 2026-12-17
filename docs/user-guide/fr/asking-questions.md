# Poser des questions avec le générateur de requêtes

Le générateur de requêtes vous permet d’interroger vos données en choisissant, et non en tapant. Vous sélectionnez des **métriques** (ce qu’il faut compter ou additionner), des **regroupements** (comment les répartir) et des **filtres** (quelles lignes inclure), et Kpivia dessine le graphique. Il lui faut un [modèle](concepts.md#modele) décrivant les données ; si la liste **Métriques** est vide, demandez à un collègue ayant le rôle Éditeur d’en créer un, ou utilisez [l’éditeur SQL](sql-editor.md).

::: tip Ce qu’il vous faut
Le rôle **Analyste** ou supérieur, et au moins un modèle.
:::

## Construire une question

1. Sélectionnez **Documents**, créez un document (ou ouvrez-en un) et choisissez **Modifier les requêtes…**. Ajoutez une requête et choisissez **Générateur visuel**.
2. Sous **Métriques**, cochez-en une ou plusieurs, par exemple **Revenue**.
3. Sous **Regrouper par**, choisissez un champ dans **Ajouter un regroupement…**, par exemple **Order date**.
4. Le graphique se met à jour à chaque modification. Aucun bouton « Exécuter » n’est nécessaire.

![Le générateur de requêtes affichant le chiffre d’affaires par mois](../images/en/08-query-builder.png)

La ligne au-dessus du graphique indique combien de lignes ont été renvoyées et le temps que cela a pris. Sélectionnez **Afficher sous forme de tableau** pour voir les chiffres au lieu du graphique.

### Dates : choisir l’intervalle de temps

Lorsque vous regroupez par date, une liste à côté choisit l’intervalle : seconde, minute, heure, jour, semaine, mois, trimestre ou année. **Valeur exacte** garde chaque horodatage séparé. Le mois est le choix par défaut car il convient bien aux graphiques.

### Plusieurs regroupements

Ajoutez un deuxième regroupement, par exemple **Sales channel** après **Order date**, pour répartir chaque mois en courbes ou barres par canal. Retirez un regroupement avec son **×**.

## Filtrer

1. Sélectionnez **Ajouter un filtre**.
2. Choisissez le **Champ à filtrer**, une condition et une valeur.
3. Sélectionnez à nouveau **Ajouter un filtre** pour en ajouter d’autres. Tous les filtres s’appliquent ensemble.

Les conditions sont *est*, *n’est pas*, *est l’un de*, *n’est aucun de*, *est supérieur à*, *est au moins*, *est inférieur à*, *est au plus*, *est compris entre*, *contient*, *ne contient pas*, *commence par*, *est vide* et *n’est pas vide*. Pour « est l’un de », séparez les valeurs par des virgules.

## Trier et limiter

Sous **Tri et limite**, choisissez **Trier par** une métrique ou un regroupement et le sens, **Du plus grand au plus petit** ou **Du plus petit au plus grand**. **Nombre maximal de lignes** plafonne le nombre de lignes renvoyées ; la valeur par défaut est 1000.

![Le générateur avec un filtre sur le pays et un tri sur le chiffre d’affaires](../images/en/12-builder-filter.png)

## Choisir un graphique

Kpivia choisit un graphique adapté à la forme du résultat (**Graphique automatique**). Pour choisir vous-même, ouvrez la liste **Type de graphique** : tableau, tableau croisé, barres, courbes, aires, combiné, secteurs, nuage de points, nombre, jauge, entonnoir, carte thermique, carte, Sankey, cascade ou treemap. Seuls les types qui ont du sens pour votre résultat sont utiles ; essayez-en un autre si le graphique paraît vide.

## Explorer une valeur

Lorsque le résultat est regroupé, une commande **Explorer ce …** apparaît sous le graphique. Choisissez une valeur du premier regroupement, choisissez un champ sous **et le détailler par**, puis sélectionnez **Explorer**. Le générateur filtre alors sur cette valeur et regroupe selon le nouveau champ. C’est un moyen rapide de répondre à « pourquoi mars a-t-il augmenté ? » sans reconstruire la question.

## Enregistrer la question

Sélectionnez **Enregistrer** dans le document. Le document conserve ses requêtes (métriques, regroupements et filtres), pas les chiffres, et il est donc toujours à jour. Il est privé pour vous jusqu’à ce que vous le partagiez. Voir [Premiers pas](getting-started.md#enregistrer-la-question).

## En cas de problème

| Ce que vous voyez | Ce qu’il faut faire |
| --- | --- |
| *Aucun modèle à explorer* | Il manque un modèle. Demandez à un éditeur, ou utilisez l’éditeur SQL. |
| *Choisissez quelque chose pour voir un graphique* | Choisissez au moins une métrique ou un regroupement. |
| Le graphique est vide | Un filtre exclut peut-être tout. Retirez les filtres un par un. |
| *Limite de lignes atteinte* | Le résultat a été tronqué à **Nombre maximal de lignes**. Ajoutez un filtre ou augmentez la limite. |
| Un champ attendu est absent | Il est peut-être masqué par une politique de données, ou absent du modèle. Demandez à votre administrateur. |
