# Premiers pas

En une dizaine de minutes environ, vous connectez une base de données, vous lui posez une question et vous enregistrez la réponse. Les exemples utilisent une petite boutique en ligne de démonstration ; utilisez plutôt votre propre source de données.

::: tip Ce qu’il vous faut
- Un compte Kpivia (voir [connexion](signing-in.md)).
- L’autorisation d’ajouter des sources de données, ou une source de données déjà ajoutée par quelqu’un d’autre. Si **Sources de données** ne figure pas dans votre menu, demandez à votre administrateur d’en ajouter une et poursuivez à [Poser votre première question](#poser-votre-premiere-question).
- Un identifiant de base de données avec des droits en **lecture seule**. Kpivia ne fait que lire, mais un identifiant en lecture seule est le plus sûr.
:::

## La page d’accueil

Après votre connexion, vous arrivez sur **Accueil**. Elle présente les trois étapes de ce guide : connecter une source de données, explorer vos données et créer un tableau de bord.

![La page d’accueil de Kpivia avec les trois étapes pour bien démarrer](../images/en/03-home.png)

Le menu de gauche vous mène partout ailleurs. Appuyez sur **Ctrl K** (**Cmd K** sur Mac) pour rechercher ou accéder à n’importe quelle page.

## Connecter une source de données

1. Sélectionnez **Sources de données** dans le menu, puis **Ajouter une source de données**.
2. Choisissez le **Type**, par exemple PostgreSQL. Les fichiers tels que CSV, Excel et Parquet sont téléversés une fois la source créée.
3. Renseignez **Nom** (ce que verront vos collègues), **Hôte**, **Port**, **Base de données**, **Nom d’utilisateur** et **Mot de passe**.
4. Laissez **TLS** sur *Vérifier le certificat et le nom d’hôte*, sauf si votre administrateur vous indique autre chose.
5. Sélectionnez **Ajouter la source de données**.

![Le formulaire Ajouter une source de données rempli pour la boutique de démonstration](../images/en/04-add-data-source.png)

Le mot de passe est chiffré et n’est plus jamais affiché. Vous pourrez vérifier les paramètres plus tard avec **Tester la connexion** dans l’onglet **Paramètres** de la source.

Ensuite, Kpivia lit les tables et colonnes qui existent : c’est la **synchronisation du schéma**. Sélectionnez **Synchroniser le schéma** sur la page de la source si elle ne s’est pas lancée d’elle-même. Quand l’état indique *Synchronisé* avec un nombre de tables, vous pouvez les parcourir dans l’onglet **Schéma**.

![L’onglet Schéma listant les tables de la boutique de démonstration](../images/en/06-schema.png)

Vos sources sont listées sous **Sources de données** avec leur type, leur emplacement et leur état de synchronisation.

![La liste des sources de données](../images/en/05-data-sources.png)

## Poser votre première question

Sélectionnez **Documents**, créez un document et choisissez **Modifier les requêtes…**. Une requête peut être créée avec l’un de ces deux outils :

- le **générateur de requêtes**, où vous choisissez des métriques et des regroupements pour obtenir un graphique, sans SQL ;
- l’**éditeur SQL**, pour les personnes qui écrivent du SQL.

Explore, l’ancien écran à requête unique, a été remplacé par les documents ; les anciennes adresses d’Explore ouvrent la liste des documents. Les lignes de n’importe quel bloc peuvent être enregistrées dans un fichier CSV avec le bouton de téléchargement du bloc, y compris en mode Lecture.

### Avec le générateur de requêtes

1. Ajoutez une requête et choisissez **Générateur visuel**.
2. Sous **Métriques**, cochez **Revenue**.
3. Sous **Regrouper par**, choisissez **Order date** dans **Ajouter un regroupement…**. Les dates sont regroupées par mois ; changez l’intervalle (jour, semaine, trimestre, année) à côté du champ.
4. Le graphique apparaît et se met à jour à chaque modification. Utilisez **Afficher sous forme de tableau** pour voir les chiffres, et la liste **Type de graphique** pour changer de graphique.

![Le générateur de requêtes affichant le chiffre d’affaires par mois sous forme de courbe](../images/en/08-query-builder.png)

Si la liste **Métriques** est vide, aucun modèle n’existe encore : voir [concepts clés](concepts.md#modele).

Pour affiner le résultat, sélectionnez **Ajouter un filtre**, choisissez un champ, une condition telle que *est* ou *est au moins*, et une valeur. Utilisez **Tri et limite** pour afficher d’abord les valeurs les plus élevées ou pour plafonner le nombre de lignes.

### Avec l’éditeur SQL

1. Ajoutez une requête, passez-la en **SQL** et choisissez la **Source de données**.
2. Saisissez votre requête. L’onglet **Schéma** à gauche liste les tables à parcourir, et l’autocomplétion suggère des noms au fil de la saisie.
3. Sélectionnez **Exécuter**, ou appuyez sur **Ctrl Entrée** (**Cmd Entrée**). Seules les requêtes en lecture seule s’exécutent.

![L’éditeur SQL avec une requête et son graphique](../images/en/10-sql-editor.png)

Vos requêtes récentes se trouvent dans l’onglet **Historique** et des points de départ prêts à l’emploi dans **Extraits**.

## Enregistrer la question

1. Sélectionnez **Enregistrer** dans le document. Les requêtes sont stockées dans le document ; il n’y a donc pas d’étape séparée.
2. Donnez au document un nom clair, par exemple « Chiffre d’affaires par mois », lors de sa création.

Le document est d’abord privé pour vous. Ouvrez **Documents** pour le retrouver. Les questions enregistrées auparavant continuent de fonctionner et s’ouvrent depuis **Collections** ; **Ouvrir comme document** sur la page d’une question en fait un document.

![La question enregistrée dans la liste des collections](../images/en/11-collections.png)

Une question enregistrée conserve sa requête et ses paramètres de graphique, pas les résultats : elle affiche donc des chiffres à jour à chaque fois. Chaque enregistrement crée une nouvelle version à laquelle vous pouvez revenir.

## Et ensuite

- Découvrez le vocabulaire dans les [concepts clés](concepts.md).
- Créez des [tableaux de bord](dashboards.md), [partagez-les](sharing.md) et configurez des [rapports et alertes](reports-and-alerts.md) ; [analysez les données comme dans un tableur](spreadsheet-analysis.md) ; accélérez le tout avec les [extraits](extracts.md).
- Bloqué sur un écran ? Le bouton **Aide** (un point d’interrogation) dans la barre supérieure ouvre la page du guide correspondant à l’écran où vous êtes, et les courtes astuces affichées à la première utilisation renvoient ici aussi. Votre administrateur peut désactiver ces liens ou les faire pointer vers une copie de ce guide à l’intérieur de votre réseau.

## En cas de problème

| Ce que vous voyez | Ce qu’il faut faire |
| --- | --- |
| *Connexion impossible* lors du test d’une source de données | Vérifiez l’hôte, le port, le nom d’utilisateur et le mot de passe. Demandez à votre administrateur si le serveur de Kpivia peut joindre la base de données et si TLS est requis. |
| *Échec de la synchronisation* | Lisez le message sous l’état, corrigez les paramètres, puis sélectionnez à nouveau **Synchroniser le schéma**. |
| *Aucun modèle à explorer* | Utilisez l’éditeur SQL, ou demandez à une personne ayant le rôle Éditeur de définir un modèle. |
| *L’autorisation … est requise* | Demandez à votre administrateur le rôle qui l’inclut. |
