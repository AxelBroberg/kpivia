# Écrire du SQL dans l’éditeur SQL

L’éditeur SQL s’adresse aux personnes qui connaissent le SQL. Vous écrivez une requête sur une source de données, vous l’exécutez et vous voyez le résultat sous forme de graphique ou de tableau. Les requêtes ne peuvent que lire : tout ce qui modifierait des données est rejeté.

::: tip Ce qu’il vous faut
Le rôle **Éditeur** (l’autorisation d’exécuter du SQL) et l’accès à au moins une source de données. Si l’option **SQL** est absente, demandez à votre administrateur.
:::

## Exécuter une requête

1. Sélectionnez **Documents**, créez un document (ou ouvrez-en un) et choisissez **Modifier les requêtes…**. Ajoutez une requête et passez-la en **SQL**.
2. Choisissez la **Source de données**.
3. Saisissez votre requête. L’onglet **Schéma** à gauche liste les tables ; développez-en une pour voir ses colonnes. L’autocomplétion suggère des noms de tables et de colonnes au fil de la saisie.
4. Sélectionnez **Exécuter**, ou appuyez sur **Ctrl Entrée** (**Cmd Entrée** sur Mac). Pour n’exécuter qu’une partie du texte, sélectionnez-la d’abord et choisissez **Exécuter la sélection**.
5. Sélectionnez **Annuler** pour arrêter une requête trop longue. **Formater** remet le SQL en ordre.

![L’éditeur SQL avec une requête et son graphique](../images/en/10-sql-editor.png)

Sous l’éditeur, vous voyez le nombre de lignes et le temps écoulé. *En cache* signifie que la réponse provient d’une requête identique récente. *Limite de lignes atteinte* signifie que le résultat a été tronqué : ajoutez un `LIMIT` ou un `WHERE` plus restrictif.

L’éditeur fonctionne au clavier seul : appuyez sur **Échap**, puis sur **Tab**, pour en sortir.

## Variables

Placez un nom entre doubles accolades pour transformer une valeur en saisie, par exemple `WHERE country = {{country}}`. Un encadré **Variables** apparaît sous l’éditeur avec un champ par variable. Choisissez son type (**Texte**, **Nombre** ou **Date**), saisissez une valeur et réexécutez la requête avec une autre valeur quand vous le souhaitez.

![Une requête avec une variable country réglée sur Norway](../images/en/13-sql-variables.png)

Les valeurs sont insérées de manière sûre, comme un unique littéral du type choisi ; une valeur ne peut donc jamais modifier la structure de la requête. Si vous laissez une variable vide, il vous est demandé de la renseigner.

## Historique

L’onglet **Historique** liste les requêtes que vous avez exécutées, de la plus récente à la plus ancienne, en indiquant si chacune a réussi, échoué, été annulée ou dépassé le délai. Sélectionnez une entrée pour recharger son SQL dans l’éditeur.

![L’historique de vos requêtes](../images/en/14-sql-history.png)

## Extraits

L’onglet **Extraits** contient des points de départ tels que *Nombre de lignes*, *Regrouper et compter* et *Dernières lignes*. Pour conserver une requête personnelle, saisissez un nom et sélectionnez **Enregistrer la requête comme extrait**. Les extraits sont conservés dans votre navigateur ; ils ne sont donc pas partagés avec vos collègues et restent en arrière si vous changez d’ordinateur. Supprimez-en un avec son bouton de suppression.

## Bonnes habitudes

- Filtrez et limitez toujours. Les grandes tables sont lentes et l’éditeur s’arrête de toute façon à la limite de lignes.
- Pour partager une réponse, construisez-la dans le [générateur de requêtes](asking-questions.md) et enregistrez-la comme question ; l’éditeur SQL sert à explorer.
- Préférez le [générateur de requêtes](asking-questions.md) lorsqu’un modèle existe : des définitions comme « chiffre d’affaires » restent les mêmes pour tout le monde.
- Ne mettez jamais de mots de passe ni de données personnelles dans une requête ou un extrait ; l’historique est conservé.

## En cas de problème

| Ce que vous voyez | Ce qu’il faut faire |
| --- | --- |
| *Vous n’avez pas l’autorisation d’exécuter du SQL* | Demandez le rôle Éditeur. |
| *Aucune table trouvée* | Le schéma n’a pas été synchronisé. Demandez à un gestionnaire de la source de sélectionner **Synchroniser le schéma**. |
| Une erreur mentionnant une colonne ou une table | Vérifiez l’orthographe avec l’onglet **Schéma** ; les noms peuvent être sensibles à la casse dans votre base de données. |
| *La requête a été annulée* ou un délai dépassé | Restreignez la requête, ou demandez à votre administrateur si un [extrait](concepts.md) pourrait l’accélérer. |
