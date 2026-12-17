# Voir d’où viennent les données grâce à la traçabilité

La **traçabilité** montre comment les éléments de Kpivia sont reliés : quelles sources de données alimentent quels modèles, quelles questions utilisent ces modèles, et quels tableaux de bord, alertes et rapports affichent ces questions. Utilisez-la pour répondre à deux questions courantes : « D’où vient ce chiffre ? » et « Qu’est-ce qui va casser si je modifie ceci ? »

::: tip Ce qu’il vous faut
- L’accès aux objets que vous voulez examiner. La traçabilité n’affiche que ce que vous avez le droit d’ouvrir ; ce que vous ne pouvez pas voir n’apparaît donc jamais. Cela signifie que la liste des éléments affectés par une modification peut être plus longue que celle que vous voyez.
:::

## Ouvrir la page de traçabilité

Sélectionnez **Traçabilité** dans le menu. La page dessine un graphe allant des sources de données aux tableaux de bord, et vous pouvez l’affiner :

- Utilisez **Rechercher des objets** pour trouver par son nom une source de données, une table, un modèle, une question, un tableau de bord ou un extrait.
- Utilisez le filtre par type (**Tous**, ou un type tel que **Question**) pour vous concentrer sur un type d’objet.
- Choisissez un objet pour vous concentrer sur lui. Sélectionnez **Tous les objets** pour revenir à la vue d’ensemble.

Les traits pleins sont exacts. Les traits en pointillés proviennent de la lecture du SQL enregistré et sont approximatifs ; ils s’affichent avec un pourcentage **Approximatif** : ils peuvent être incomplets ou erronés, car le SQL écrit à la main est difficile à analyser complètement.

## D’où cela vient-il ?

Sélectionnez un objet, par exemple la question d’une carte de tableau de bord. Deux listes apparaissent :

- **Dépend de** : tout ce qui est en amont, comme le modèle, la table et la source de données qui se trouvent derrière.
- **Utilisé par** : tout ce qui est en aval et l’utilise, comme les tableaux de bord, les alertes et les rapports.

Sous **Impact d’une modification**, vous voyez tout ce que vous pouvez ouvrir et qui serait affecté si l’objet changeait, avec le nombre d’étapes qui les séparent.

## Indicateurs de confiance

Les objets peuvent porter des badges qui vous indiquent si vous pouvez vous y fier :

- **Certifié** : un propriétaire se porte garant de ce modèle.
- **Obsolète** : il est en cours de retrait. Le contenu construit dessus affiche **Construit sur un objet obsolète** pour que les propriétaires sachent qu’il faut migrer.
- **Périmé** : les données sont peut-être anciennes, par exemple parce qu’une actualisation échoue sans cesse (**Périmé : l’actualisation échoue**), que les données sont plus anciennes que ce qui est autorisé (**Périmé : données trop anciennes**), qu’elles n’ont jamais été chargées, ou que des questions sont servies par un extrait périmé. Le contenu construit dessus affiche **Construit sur des données périmées**. Voir les [extraits](extracts.md) pour corriger les actualisations.

Chaque objet affiche aussi son **Propriétaire**, la date à laquelle ses données ont été **chargées pour la dernière fois** et celle de sa **dernière modification**.

## Avant de modifier un modèle

Si vous avez le droit de modifier des modèles, l’enregistrement d’une modification susceptible de casser d’autres contenus affiche d’abord **Cette modification affecte d’autres contenus**. L’écran liste **Ce qui change** (par exemple un champ **supprimé**, dont le **sens modifié**, ou dont la **source modifiée**) et les contenus que vous pouvez voir qui en dépendent, avec leurs propriétaires.

- Sélectionnez **Retour** pour reconsidérer la modification.
- Sélectionnez **Enregistrer quand même** si elle est voulue. Les propriétaires des questions, tableaux de bord, alertes et rapports concernés en sont alors informés par e-mail, chacun uniquement pour son propre contenu (lorsque l’e-mail est configuré sur votre serveur).

Les administrateurs peuvent aussi interdire complètement les modifications incompatibles sur les modèles certifiés. Si la page indique qu’un modèle est certifié et que les modifications incompatibles ne sont pas autorisées, retirez la certification ou évitez la modification incompatible.

## Dépannage

**La page indique Rien à afficher pour l’instant.** Connectez une source de données et enregistrez des modèles, des questions ou des tableaux de bord ; la traçabilité apparaît à mesure qu’ils sont utilisés ensemble.

**Objet introuvable.** Il n’existe plus ou vous n’y avez pas accès.

**Une dépendance manque.** Les traits en pointillés (approximatifs) peuvent omettre des éléments dans le SQL écrit à la main. Demandez au propriétaire de la question, ou construisez-la avec le [générateur de requêtes](asking-questions.md), qui donne des liens exacts.
