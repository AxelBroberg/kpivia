# Analyser les données comme dans un tableur

La **grille d’analyse** vous permet de travailler sur des résultats de requête comme dans un tableur : trier, filtrer, ajouter des colonnes de formule, totaliser par groupe, répartir les valeurs en tranches et créer des tableaux croisés. Chaque action devient une **étape** dans une liste visible ; vous pouvez ainsi voir comment les chiffres ont été obtenus, modifier une étape, la désactiver ou l’annuler. Vos données d’origine ne sont jamais modifiées.

::: tip Ce qu’il vous faut
- Le rôle **Analyste** ou supérieur et au moins un [modèle](concepts.md#modele), ou utilisez les commandes d’exemple intégrées pour vous exercer.
- L’adresse de la grille : l’adresse de votre Kpivia suivie de `/analysis`. Elle peut aussi être accessible depuis le menu ou la palette de commandes (**Ctrl K**) dans votre installation.
:::

## Choisir vos données de départ

1. Ouvrez la grille d’analyse. Sous **Dimensions**, cochez les champs selon lesquels vous voulez répartir, par exemple **Country** et **Sales channel**. Sous **Indicateurs**, cochez les nombres, par exemple **Revenue** et **Orders**.
2. Sélectionnez **Ouvrir dans la grille**.

![Choix des dimensions et des indicateurs de départ](../images/en/18-analysis-start.png)

La grille se remplit avec une ligne par combinaison. Les noms de colonnes indiquent le modèle et le champ, comme `orders.country`. La ligne sous la grille indique le nombre de lignes, et un long résultat s’affiche page par page (**Page précédente**, **Page suivante**). Pour essayer sans aucune source de données, sélectionnez **Essayer les commandes d’exemple**. **Changer de données** revient au choix ci-dessus.

![La grille avec le pays, le canal, le chiffre d’affaires et les commandes](../images/en/19-analysis-grid.png)

Cliquez sur une cellule ou faites glisser sur plusieurs pour les sélectionner ; la ligne sous la grille indique le nombre de lignes sélectionnées et leur somme, et la copie vous donne les lignes sélectionnées à coller dans un tableur.

## Travailler avec les étapes

Les boutons au-dessus de la grille ajoutent des étapes. Chacun ouvre une petite boîte de dialogue ; sélectionnez **Ajouter l’étape** pour l’appliquer. La liste **Étapes** à droite enregistre tout : utilisez les flèches pour réordonner, la case à cocher pour ignorer une étape, le crayon pour la modifier et la corbeille pour la supprimer. **Annuler** et **Rétablir** reculent et avancent d’un pas.

### Filtrer

**Filtrer** ne garde que les lignes qui correspondent : choisissez une colonne, une condition (*est*, *n’est pas*, *est supérieur à*, *est au moins*, *est inférieur à*, *est au plus*, *contient*, *est vide*, *n’est pas vide*) et une valeur. Après un regroupement, un filtre ne garde que les groupes qui le satisfont.

### Regrouper et synthétiser

**Regrouper et synthétiser** totalise vos données par groupe, comme un petit cousin du tableau croisé.

1. Cochez la ou les colonnes de **Regrouper par**, par exemple **orders.country**.
2. Sous **Calculer**, choisissez ce qu’il faut totaliser : Somme, Moyenne, Nombre, Nombre distinct, Minimum, Maximum ou Médiane, et sur quelle colonne. **Ajouter un autre calcul** en ajoute d’autres.
3. Cochez **Ajouter une ligne de total général** si vous voulez un total en bas.
4. Sous **Ne garder que les groupes où**, définissez un seuil tel que *est supérieur à* 36 000 pour n’afficher que les groupes qui comptent.

![Regroupement du chiffre d’affaires par pays](../images/en/22-group-sum.png)

### Répartir en groupes (tranches et paliers)

**Répartir en groupes** transforme un nombre en tranches nommées, comme les petites, moyennes et grandes commandes :

- **Selon vos propres seuils** : saisissez des bornes comme `100, 500` pour obtenir *moins de 100*, *de 100 à 500* et *500 et plus* ;
- **Tranches de largeur égale** : des tranches de même largeur ;
- **Groupes de même taille (quantiles)** : par exemple des quartiles, chacun avec le même nombre de lignes ;
- **Paliers personnalisés (style IF)** : écrivez vous-même chaque condition (`[Revenue] >= 1000`) et donnez-lui une étiquette ; le premier palier qui correspond l’emporte.

Vous pouvez ajouter la tranche comme simple nouvelle colonne, ou totaliser chaque tranche tout de suite. **Créer des groupes de valeurs** (dans le menu d’une colonne) combine des valeurs de texte, par exemple plusieurs pays en « Pays nordiques ».

### Top N

**Top N** garde les lignes les plus élevées ou les plus basses, globalement ou au sein de chaque groupe (les trois meilleurs clients par pays), et peut regrouper le reste sous **Autres**.

### Tableau croisé

**Tableau croisé** place un champ sur le côté et un autre en haut, avec une synthèse au milieu.

1. Sélectionnez **Tableau croisé**.
2. Faites glisser des champs dans **Lignes** et **Colonnes**, ou utilisez **Ajouter à Lignes** et **Ajouter à Colonnes** si vous préférez les menus.
3. Choisissez la synthèse sous **Valeurs** (Somme, Moyenne, …) et si les valeurs doivent s’afficher telles quelles ou en pourcentage de la ligne, de la colonne ou du total. **Ajouter une valeur** en affiche plusieurs.
4. Laissez **Ajouter les totaux** coché pour obtenir les totaux par ligne et par colonne.

![La boîte de dialogue du tableau croisé avec les pays en lignes et les canaux en colonnes](../images/en/20-pivot-dialog.png)

![Le résultat du tableau croisé](../images/en/21-pivot-result.png)

Si un tableau croisé comportait trop de colonnes, Kpivia affiche les premières et indique combien sont omises ; choisissez un champ ayant moins de valeurs.

## Ajouter une colonne de formule

Saisissez un nom sous **Nouvelle colonne** et une formule dans la zone **Formule**, puis appuyez sur **Entrée** ou sélectionnez **Ajouter la colonne**. La barre vous signale tout de suite si quelque chose ne va pas et où. Par exemple, la part de chaque pays dans le chiffre d’affaires total après un regroupement et une synthèse :

```
[Sum orders.revenue] / SUM([Sum orders.revenue])
```

![Une formule donnant la part de chaque pays dans le total](../images/en/23-formula.png)

**Fonctions** ouvre la liste de toutes les fonctions avec des exemples ; la liste complète figure dans la [référence des fonctions](function-reference.md) et les règles dans [Écrire des formules](writing-formulas.md). Le menu d’une colonne (la flèche à côté de son nom) propose aussi le tri, **Filtrer…**, **Regrouper et synthétiser…**, **Calcul rapide** et **Masquer la colonne**.

### Calculs rapides

**Calcul rapide** dans le menu d’une colonne ajoute des calculs courants sans formule : somme cumulée, pourcentage du total, écart avec la précédente, variation par rapport à la précédente, rang, moyenne mobile, cumul annuel et variation sur un an. Pour les calculs qui dépendent de l’ordre (somme cumulée, ligne précédente), choisissez selon quoi **Ordonner les lignes par**, par exemple la date, et éventuellement **Recommencer dans chaque** groupe.

## Voir comment c’est calculé

Chaque étape est affichée en langage clair dans la liste **Étapes**, et **Afficher le SQL** sous la grille montre le SQL qui a été compilé et où il a été exécuté. Les données sensibles restent protégées : vous ne voyez jamais que ce que vos politiques de données autorisent.

![Le résultat avec sa liste d’étapes](../images/en/24-analysis-steps.png)

**Copier les étapes en JSON** copie les étapes, par exemple pour les partager avec un collègue ou un administrateur.

## Enregistrer et rouvrir une analyse

1. Sélectionnez **Enregistrer**, donnez un **Nom** à l’analyse et enregistrez. Elle conserve les étapes, jamais les résultats, et chaque enregistrement ajoute une version.
2. Plus tard, sélectionnez **Ouvrir** pour retrouver vos analyses enregistrées et celles partagées avec vous. Choisissez **Enregistrer comme nouvelle analyse** pour en créer une copie dérivée.

![Enregistrement d’une analyse](../images/en/25-save-analysis.png)

Quiconque ouvre une analyse enregistrée ne voit que les données qu’il a le droit de voir ; en partager une n’expose donc jamais plus que de raison.

## En cas de problème

| Ce que vous voyez | Ce qu’il faut faire |
| --- | --- |
| *There is no column called …* dans la barre de formule | Vérifiez le nom par rapport aux en-têtes de colonnes ; utilisez des `[crochets]` pour les noms contenant des espaces, des points ou des symboles. Après un regroupement et une synthèse, les totaux ont de nouveaux noms tels que `Sum orders.revenue`. |
| *L’étape a échoué* dans la liste | Ouvrez l’étape avec le crayon, corrigez-la ou désactivez-la avec sa case à cocher. |
| *Aucun modèle pour l’instant* | Il n’existe aucun modèle de départ. Utilisez les commandes d’exemple, ou demandez à un éditeur d’en créer un. |
| Certaines cellules affichent des erreurs ou sont vides | La division par zéro et les valeurs inconnues donnent des cellules vides, pas des erreurs. Utilisez `ISBLANK(x)` pour tester si une valeur est vide. |
| Les colonnes du tableau croisé sont tronquées | Choisissez une colonne ayant moins de valeurs distinctes. |
