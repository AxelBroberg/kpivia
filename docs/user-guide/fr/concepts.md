# Concepts clés

Quelques mots reviennent partout dans Kpivia. Cette page les explique dans l’ordre où vous les rencontrez.

## Source de données

Une **source de données** est une base de données ou un ensemble de fichiers que Kpivia peut lire, par exemple la base PostgreSQL de votre entreprise ou une feuille de calcul téléversée. Kpivia ne fait que lire et ne modifie jamais vos données. Les sources de données sont ajoutées par les personnes disposant de l’autorisation nécessaire, généralement un administrateur. Les autres utilisateurs ne voient que ce qu’ils ont le droit de voir.

## Modèle

Un **modèle** décrit une table avec des mots du métier. Il indique selon quelles colonnes vous pouvez **regrouper** (par exemple le pays, la date de commande ou le canal de vente) et quels nombres vous pouvez **additionner** (par exemple le chiffre d’affaires ou le nombre de commandes). Comme un modèle n’est défini qu’une fois, le « chiffre d’affaires » signifie la même chose dans chaque graphique, tableau de bord et alerte.

Vous choisissez parmi les champs du modèle dans le générateur de requêtes. S’il n’existe pas encore de modèle, demandez à un collègue ayant le rôle Éditeur d’en créer un, ou utilisez entre-temps l’éditeur SQL.

## Question

Une **question** est une requête enregistrée avec ses paramètres de graphique : « Chiffre d’affaires par mois », « Commandes par canal de vente ». Elle conserve la manière d’obtenir la réponse, pas la réponse elle-même ; elle est donc toujours à jour quand vous l’ouvrez. Vous posez des questions dans le **générateur de requêtes** (pointer et cliquer) ou dans l’**éditeur SQL** (pour les personnes qui écrivent du SQL).

## Collection

Une **collection** est un dossier pour des questions et des tableaux de bord. Les collections contrôlent aussi qui peut voir leur contenu. Une question enregistrée sans collection est privée pour vous (et les administrateurs) jusqu’à ce que vous la déplaciez dans une collection.

## Tableau de bord

Un **tableau de bord** rassemble plusieurs questions sur une seule page, avec des filtres communs, afin qu’une équipe voie ensemble les chiffres qui comptent pour elle.

## Où trouver quoi

| Où | Ce que vous y faites |
| --- | --- |
| **Accueil** | Voir les trois étapes pour bien démarrer. |
| **Documents** | Poser des questions avec le générateur de requêtes ou l’éditeur SQL et mettre les résultats en forme dans des tableaux, graphiques et nombres. |
| **Tableaux de bord** | Ouvrir et créer des tableaux de bord. |
| **Collections** | Retrouver les questions et tableaux de bord enregistrés. |
| **Planifications** | Les rapports et alertes qui vous sont envoyés. |
| **Sources de données** | Voir et ajouter ce que Kpivia peut interroger. |
| **Modèles** | Définir les champs et métriques du générateur de requêtes. |
