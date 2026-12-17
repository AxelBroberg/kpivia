# Connecter et gérer des sources de données

Une **source de données** est ce que Kpivia lit : une base de données, un entrepôt de données ou un ensemble de fichiers téléversés. Cette page montre comment en ajouter une, vérifier qu’elle fonctionne et la maintenir à jour. Pour téléverser une feuille de calcul ou un fichier CSV, voir [Téléverser des fichiers](uploading-files.md).

::: tip Ce qu’il vous faut
- L’autorisation de gérer les sources de données (le rôle **Admin**, ou la personne qui a créé la source). Si **Sources de données** ne propose pas **Ajouter une source de données**, demandez à votre administrateur.
- Les informations de connexion fournies par la personne qui exploite la base de données : hôte, port, nom de la base, nom d’utilisateur et mot de passe.
- Un identifiant avec des droits en **lecture seule**. Kpivia ne fait que lire et ajoute ses propres protections par-dessus, mais les autorisations de la base de données elle-même constituent la garantie la plus solide.
:::

## Ajouter une source de données

1. Sélectionnez **Sources de données** dans le menu, puis **Ajouter une source de données**.
2. Choisissez le **Type**. Kpivia prend en charge PostgreSQL et les bases compatibles, MySQL et MariaDB, SQL Server, Oracle, ClickHouse, Snowflake, BigQuery, Databricks, Trino, Amazon Athena et Redshift, DuckDB, SQLite et les fichiers téléversés. Les champs ci-dessous changent selon le type.
3. Donnez-lui un **Nom** que vos collègues reconnaîtront, et éventuellement une **Description**.
4. Renseignez les champs de connexion, tels que **Hôte**, **Port**, **Base de données**, **Nom d’utilisateur** et **Mot de passe**. Les entrepôts de données cloud demandent leurs propres paramètres (compte, projet, région, clé) avec une courte aide sous chaque champ.
5. Laissez **TLS** sur *Vérifier le certificat et le nom d’hôte*. Ne choisissez un réglage moins strict que si votre administrateur vous indique que le serveur ne peut pas fournir de certificat.
6. Sélectionnez **Ajouter la source de données**.

![Le formulaire Ajouter une source de données rempli pour la boutique de démonstration](../images/en/04-add-data-source.png)

Le mot de passe et les autres secrets sont chiffrés avant d’être stockés et ne sont plus jamais affichés. Quand vous modifiez une source plus tard, laissez le mot de passe vide pour conserver celui qui est stocké.

## Vérifier la connexion

Ouvrez la source depuis la liste **Sources de données**, allez dans **Paramètres** et sélectionnez **Tester la connexion**. Kpivia répond *Connexion établie en … ms* ou indique ce qui s’est mal passé.

| Message | Cause habituelle |
| --- | --- |
| *Connexion impossible* avec un délai dépassé | Le serveur de Kpivia ne peut pas joindre la base de données : un pare-feu ou une règle réseau. Demandez à votre administrateur. |
| Échec de l’authentification | Nom d’utilisateur ou mot de passe incorrect, ou l’identifiant n’est peut-être pas autorisé à se connecter depuis ce serveur. |
| Erreur de certificat ou de TLS | Le certificat de la base de données n’est pas approuvé. Demandez à votre administrateur avant d’assouplir **TLS**. |

## Laisser Kpivia découvrir les tables : la synchronisation du schéma

Après l’ajout d’une source, Kpivia lit ses tables et colonnes. C’est la **synchronisation du schéma**. Ouvrez la source et regardez l’état à côté de **Synchroniser le schéma** :

- *Synchronisé*, avec un nombre de tables : prêt. Ouvrez l’onglet **Schéma** pour parcourir les tables et colonnes.
- *Synchronisation en cours* ou *Synchronisation en attente* : patientez un moment.
- *Échec de la synchronisation* : le message sous l’état en donne la raison. Corrigez les paramètres, puis sélectionnez à nouveau **Synchroniser le schéma**.

Sélectionnez **Synchroniser le schéma** chaque fois que la base de données reçoit de nouvelles tables ou colonnes. La liste des sources de données affiche le type, l’emplacement et la dernière synchronisation de chaque source.

![La liste des sources de données](../images/en/05-data-sources.png)

## Parcourir le schéma

L’onglet **Schéma** liste chaque table et vue avec ses colonnes, ses types et un nombre approximatif de lignes. Utilisez **Filtrer les tables et colonnes** pour trouver rapidement quelque chose.

![L’onglet Schéma listant les tables de la boutique de démonstration](../images/en/06-schema.png)

Deux colonnes de cet onglet aident tous ceux qui utilisent les données :

- **Signification** indique ce que contient une colonne (par exemple une adresse e-mail ou un pays) afin que Kpivia puisse choisir un graphique adapté.
- **Données personnelles** signale les colonnes contenant des informations personnelles. Les colonnes signalées peuvent être masquées ou occultées par les politiques de données de votre administrateur.

Demandez à un gestionnaire de la source ou à un administrateur si une colonne est mal signalée.

## Qui peut voir une source de données

Les sources de données sont privées par défaut. Une source est visible par son créateur, par les administrateurs et par les personnes et groupes à qui l’accès a été donné. Avoir accès à une source ne signifie pas être autorisé à saisir du SQL dessus : cela demande le rôle **Éditeur** (voir [l’éditeur SQL](sql-editor.md)). Le générateur de requêtes passe par les modèles et respecte vos politiques de données ; les personnes ayant le rôle **Analyste** peuvent donc explorer sans voir les tables brutes.

## Modifier ou supprimer une source

- Modifiez le nom, la description ou la connexion dans l’onglet **Paramètres** et sélectionnez **Enregistrer les modifications**.
- **Supprimer** retire la source de Kpivia. La base de données elle-même n’est pas touchée, mais les questions et tableaux de bord qui utilisent la source cessent de fonctionner, et les fichiers téléversés sont supprimés.
