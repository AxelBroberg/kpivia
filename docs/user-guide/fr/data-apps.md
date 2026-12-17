# Collecter et approuver des données avec des applications

Une **application de données** est un ensemble de pages qui combine des graphiques et des tableaux avec des formulaires et un **circuit d’approbation**. Les personnes soumettent des chiffres tels que des budgets ou des prévisions, un approbateur les accepte ou les rejette, et Kpivia conserve une piste de qui a fait quoi. D’autres questions et tableaux de bord peuvent ensuite utiliser les chiffres approuvés.

::: tip Ce qu’il vous faut
- Pour utiliser une application : y avoir accès (elle a été partagée avec vous ou vous l’avez créée). Ce que vous voyez dépend de votre rôle : la personne qui a construit l’application décide des pages, cartes et actions que reçoit chaque rôle. Un bouton manquant signifie généralement que votre rôle ne l’inclut pas.
- Pour construire ou modifier une application : un accès en modification. Les applications sont aujourd’hui définies sous forme de texte (JSON) ; demandez à un administrateur ou à un analyste d’en configurer une, ou consultez le [guide d’exploitation](../../operations/data-apps.md).
:::

## Saisir des données

Les données vont généralement dans une **table de saisie**, une table que Kpivia gère et qui est distincte de vos systèmes sources. Qui peut la modifier est décidé par un administrateur. Les applications et les [tableaux de bord](dashboards.md) peuvent afficher un **formulaire de saisie** (remplir une ligne) ou un **tableau modifiable** (modifier les lignes directement). Les modifications sont enregistrées avec votre nom et l’heure, et d’autres questions et graphiques peuvent lire la table comme n’importe quelles autres données.

## Ouvrir une application

Sélectionnez **Applications** dans le menu et ouvrez-en une. Une application comporte une ou plusieurs **Pages** ; si vous voyez **Rien à afficher**, aucune de ses pages n’est affichée pour votre rôle. Les pages contiennent des cartes comme un tableau de bord : graphiques, tableaux, formulaires et une liste de demandes.

## Demander une approbation

Si l’application possède un circuit d’approbation :

1. Sous **Demander une approbation**, choisissez une **Ligne** et soumettez-la. Une ligne ne peut avoir qu’une seule demande ouverte à la fois.
2. La demande est **En attente** jusqu’à ce qu’un approbateur décide. Elle affiche ensuite **Approuvée** ou **Rejetée**.
3. Un approbateur l’approuve ou la rejette, et peut être tenu d’ajouter un commentaire. Les noms des boutons sont choisis par la personne qui a construit l’application. Vous ne pouvez jamais décider d’une demande que vous avez vous-même soumise.
4. Toute personne autorisée par l’application peut ajouter un **Commentaire** ou **Assigner** la demande à un collègue.

Sélectionnez **Afficher la piste** sur une demande pour voir chaque étape (**Soumise**, **Approuvée**, **Rejetée**, **Commentée** ou **Assignée**), qui l’a effectuée et quand. La piste ne peut être ni modifiée ni supprimée, ce qui la rend utile comme preuve.

::: warning Les commentaires sont conservés
Les commentaires restent avec la piste. N’y mettez pas d’informations personnelles ou secrètes.
:::

## Notifications vers d’autres systèmes

Une application peut appeler une adresse web (un webhook) lorsqu’une action se produit, par exemple pour publier dans un canal de discussion. C’est configuré par la personne qui construit l’application ; le message ne contient que des identifiants, jamais de valeurs de lignes ni de commentaires.

## Dépannage

**Je ne vois pas l’application, une page ou un bouton.** Votre rôle ne l’inclut peut-être pas, ou l’application n’a pas été partagée avec vous. Demandez à son propriétaire.

**Je ne peux pas modifier la table.** La modification d’une table de saisie nécessite une autorisation distincte accordée par un administrateur.

**La soumission est refusée.** La ligne a peut-être déjà une demande ouverte, ou vous n’êtes pas autorisé à la soumettre.
