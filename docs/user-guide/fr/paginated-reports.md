# Rapports paginés

Un **rapport paginé** est un document prêt à imprimer : un titre, des en-têtes et pieds de page, des lignes regroupées avec des sous-totaux, des numéros de page et des totaux. Utilisez-le pour des factures, des relevés, des listes que vous remettez à un client ou tout ce qui doit avoir le même aspect sur papier qu’à l’écran. Vous le concevez une fois et Kpivia le remplit avec les données que vous avez le droit de voir. Il remplit le même rôle que le concepteur de rapports des anciens outils de reporting, avec la mise en page propre à Kpivia.

::: tip Ce qu’il vous faut

- Un modèle de données dans la couche sémantique d’où tirer les lignes (voir [Poser des questions avec le générateur de requêtes](asking-questions.md)).
- Pour télécharger ou envoyer un rapport sous forme de fichier, il faut l’autorisation d’exporter des données.
  :::

## Créer un rapport

1. Sélectionnez **Rapports** dans le menu, puis **Nouveau rapport**.
2. Sous **Données**, choisissez les mesures, regroupements et filtres avec les mêmes commandes que dans le générateur de requêtes, ou recherchez une question enregistrée et sélectionnez **Utiliser la requête de …** pour partir d’elle. **Avancé** affiche la requête au format JSON.
3. Ajoutez des bandes et des éléments (voir ci-dessous), puis sélectionnez **Enregistrer**.
4. Sélectionnez **Aperçu avec des données réelles** pour voir les pages. L’aperçu affiche les 500 premières lignes. **Télécharger le PDF**, **Télécharger au format Excel** et **Télécharger au format CSV** exécutent le rapport entier (jusqu’à 100 000 lignes).

Le concepteur fonctionne au toucher et au stylet sur une tablette, ainsi qu’à la souris et au clavier. Faites glisser un élément pour le déplacer, faites glisser son coin pour le redimensionner, ou utilisez les touches fléchées (1 mm ; maintenez Maj pour 5 mm).

## Bandes

Un rapport est une pile de **bandes**, imprimées dans cet ordre :

| Bande             | Imprimée                                         |
| ----------------- | ------------------------------------------------ |
| En-tête du rapport | Une fois, en premier                            |
| En-tête de page   | En haut de chaque page                           |
| En-tête de groupe | Avant chaque groupe (peut se répéter sur chaque page) |
| Détail            | Une fois par ligne                               |
| Pied de groupe    | Après chaque groupe, pour les sous-totaux        |
| Pied de page      | En bas de chaque page                            |
| Pied du rapport   | Une fois, en dernier, pour les totaux généraux   |

Les **groupes** répartissent les lignes selon un champ, dans l’ordre, par exemple le client puis le mois. Chaque groupe peut commencer une nouvelle page avant ou après lui et répéter son en-tête sur chaque page qu’il couvre.

## Éléments

Ajoutez des éléments à la bande sélectionnée : **Texte**, **Champ** (une valeur de la ligne), **Formule**, **Total** (somme, nombre, moyenne, minimum ou maximum pour le groupe ou pour l’ensemble du rapport), **Ligne**, **Cadre** et **Sous-rapport**. Le texte peut contenir `{page}` et `{pages}` pour les numéros de page.

Une **Formule** est calculée pour chaque ligne, par exemple `[price] * [quantity]` ou `if([amount] > 1000, 'Large', '')`. Les champs s’écrivent `[name]`, les paramètres `@name`. **Afficher uniquement si (formule)** masque une bande ou un élément lorsque sa formule est fausse.

## Paramètres

Ajoutez des **Paramètres** (texte, nombre, date ou oui/non, avec une valeur par défaut facultative) sous **Données**. Utilisez `@name` comme valeur dans la requête du jeu de données, par exemple dans un filtre, ainsi que dans les formules. La page du rapport affiche un champ pour chaque paramètre. Les valeurs saisies sont utilisées pour l’aperçu et pour chaque téléchargement. Les valeurs sont vérifiées par rapport au type et transmises à la requête comme des valeurs, jamais collées dans le SQL.

## Sous-rapports

Un **Sous-rapport** affiche un autre rapport sous une ligne, par exemple les lignes de facture sous chaque facture. Choisissez le rapport, le paramètre de ce rapport à renseigner et le champ de la ligne courante qui fournit la valeur. Le sous-rapport s’exécute avec vos accès : vous devez pouvoir l’ouvrir, et ses données suivent les mêmes règles que tout le reste de ce que vous voyez. Un sous-rapport ne peut pas contenir de sous-rapports, et un rapport peut en exécuter 1 000 au maximum.

## Envoyer un rapport selon une planification

Sélectionnez **Planifications**, puis **Nouveau rapport**. Choisissez la cible **Rapport paginé**, sélectionnez le rapport et un **Format de la pièce jointe** : **PDF**, **Excel (xlsx)** ou **CSV** (les lignes seulement, sans la mise en page). Les destinataires et le calendrier fonctionnent comme pour tout rapport planifié : voir [Rapports, alertes et récapitulatifs](reports-and-alerts.md). Chaque destinataire ne reçoit que ce qu’il a le droit de voir, et un destinataire sans accès est ignoré.

## Bon à savoir

- La conception du rapport ne contient aucune donnée. Partager un rapport ne partage jamais de données : chaque personne voit les lignes que ses propres autorisations permettent.
- Un résultat de plus de 100 000 lignes est refusé au lieu d’en imprimer une partie ; restreignez le jeu de données.
- Le texte des PDF utilise une police intégrée qui couvre les langues d’Europe occidentale, y compris le suédois.
