# Créer et utiliser des tableaux de bord

Un **tableau de bord** rassemble sur une même page plusieurs questions enregistrées et des notes, avec des filtres communs, afin qu’une équipe regarde les mêmes chiffres. Les tableaux de bord affichent des données à jour chaque fois qu’ils sont ouverts : ils conservent les questions, pas les résultats.

::: tip Ce qu’il vous faut
- Au moins une [question enregistrée](asking-questions.md#enregistrer-la-question). Les tableaux de bord sont construits à partir de questions.
- Pour créer ou modifier un tableau de bord : l’autorisation de le modifier (vous l’avez créé, ou il a été partagé avec vous avec le niveau **Peut modifier**). Pour seulement en consulter un, **Peut consulter** suffit.
:::

## Créer un tableau de bord

1. Sélectionnez **Tableaux de bord** dans le menu, puis **Nouveau tableau de bord**.
2. Donnez-lui un **Nom** et sélectionnez **Nouveau tableau de bord** dans la boîte de dialogue.

![La boîte de dialogue d’un nouveau tableau de bord](../images/en/30-new-dashboard.png)

Vous arrivez en mode modification sur un premier onglet appelé **Vue d’ensemble**. Les tableaux de bord existants sont listés sur la page **Tableaux de bord**.

![La liste des tableaux de bord](../images/en/30-dashboards.png)

## Ajouter des cartes

Sélectionnez **Ajouter une carte** et choisissez :

- **Carte de question** pour afficher une question enregistrée. Choisissez-la dans la liste sous **Choisir une question**. Seules les questions que vous pouvez ouvrir sont listées.
- **Carte de texte** pour les titres et les explications. Sélectionnez le crayon, ou **Modifier le texte**, pour écrire en Markdown : titres, listes, gras, italique, code et liens. Le HTML est affiché comme du texte brut.

Chaque carte possède une poignée en haut à gauche. **Faites-la glisser** pour déplacer la carte ; faites glisser le coin inférieur droit pour la redimensionner. Les icônes d’une carte permettent de la dupliquer ou de la supprimer, et une carte de question propose **Afficher sous forme de tableau** pour voir les chiffres derrière le graphique.

Utilisez **Ajouter un onglet** pour une deuxième page (par exemple « Ventes » et « Opérations »), et renommez ou supprimez un onglet avec le champ et le bouton situés au-dessus des cartes.

![Un tableau de bord en mode modification avec deux graphiques et une carte de texte](../images/en/31-dashboard-edit.png)

## Ajouter des filtres

Un **filtre de tableau de bord** restreint toutes les cartes à la fois. Sélectionnez **Modifier les filtres**, puis **Ajouter un filtre**.

1. Donnez au filtre un **Nom**, par exemple « Pays ».
2. Choisissez le **Type** (texte, nombre, date ou oui/non) et la façon dont il **Correspond à** : *est*, *n’est pas*, *est l’un de*, *n’est aucun de*, *contient* ou *commence par* pour le texte, et *est supérieur à*, *est au moins*, *est compris entre* et ainsi de suite pour les nombres et les dates.
3. Sous **S’applique à**, sélectionnez **Ajouter un modèle** et choisissez le modèle et le champ à filtrer dans celui-ci. Les cartes issues d’un modèle sans champ associé ne sont pas filtrées.
4. Sélectionnez **Enregistrer le filtre**, puis **Terminé**.

![Ajout d’un filtre sur le pays qui s’applique au modèle des commandes](../images/en/32-dashboard-filter.png)

Quand vous êtes satisfait, sélectionnez **Enregistrer**. Sélectionnez **Annuler les modifications** pour abandonner ce que vous avez fait depuis le dernier enregistrement. Si quelqu’un d’autre a enregistré le tableau de bord entre-temps, Kpivia vous demande de recharger la page.

## Utiliser un tableau de bord

Ouvrez-le depuis **Tableaux de bord**. Les filtres apparaissent au-dessus des cartes : réglez-en un et toutes les cartes se mettent à jour ; **Effacer les filtres** les réinitialise. Les choix de filtres des lecteurs ne sont pas enregistrés dans le tableau de bord.

![Le tableau de bord terminé](../images/en/33-dashboard-view.png)

- **Plein écran** affiche le tableau de bord sans le menu, pour une réunion.
- **Mode TV** l’affiche en plein écran et fait défiler les onglets tout seul, pour un écran mural.
- **Modifier** (si vous en avez l’autorisation) passe en mode modification.
- Une carte qui affiche *Cette carte n’a pas pu être chargée* a un problème avec sa question ; une carte qui indique *Vous n’avez pas accès à cette question* utilise une question que vous n’avez pas le droit d’ouvrir. Demandez à son propriétaire ou à votre administrateur.

### Paramètres de simulation

Si vos modèles déclarent des paramètres (par exemple un taux de croissance supposé), un éditeur de tableau de bord peut ajouter des **Paramètres de simulation**. Les lecteurs déplacent un curseur ou saisissent une valeur et les cartes se recalculent ; les valeurs ne sont pas enregistrées. Utilisez **Réinitialiser les paramètres** pour revenir aux valeurs par défaut.

## Formulaires de saisie et tableaux de saisie

Les éditeurs peuvent aussi ajouter un **formulaire de saisie** ou un **tableau modifiable** pour que des personnes saisissent des chiffres, comme des objectifs ou des budgets, que d’autres cartes utilisent. Qui peut modifier les données est défini par un administrateur ; voir la documentation d’administration sur les [tables de saisie](../../operations/input-tables.md).

## Suivre les modifications

Chaque enregistrement crée une nouvelle version ; les états antérieurs sont donc conservés. Supprimer un tableau de bord (**Supprimer le tableau de bord**) supprime aussi son historique et ne peut pas être annulé.

## En cas de problème

| Ce que vous voyez | Ce qu’il faut faire |
| --- | --- |
| *Ce tableau de bord n’existe pas ou vous ne pouvez pas l’ouvrir* | Le lien est erroné, ou personne ne l’a partagé avec vous. Demandez au propriétaire de [le partager](sharing.md). |
| Une carte est vide après le filtrage | Rien ne correspond au filtre, ou le modèle de la carte n’est pas associé dans **Modifier les filtres**. |
| *Quelqu’un d’autre a enregistré ce tableau de bord* | Rechargez la page pour voir sa version, puis refaites votre modification. |
| Les chiffres diffèrent de ceux d’un collègue | Vous voyez peut-être des données différentes : vos [politiques de données](../../semantic/policies.md) s’appliquent à vous. |
