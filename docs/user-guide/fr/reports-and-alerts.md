# Rapports, alertes et récapitulatifs

Kpivia peut vous apporter les chiffres. Un **rapport planifié** envoie une question enregistrée selon un calendrier. Une **alerte** surveille une question enregistrée et vous prévient quand quelque chose se produit. Un **indicateur suivi** envoie un court récapitulatif de l’évolution d’un chiffre et de ses causes. Les trois se trouvent sous **Planifications** dans le menu.

::: tip Ce qu’il vous faut
- Une question enregistrée pour les rapports et alertes (voir [Poser des questions avec le générateur de requêtes](asking-questions.md)).
- Les destinataires peuvent être des utilisateurs de Kpivia. Les adresses e-mail et les canaux de discussion ne sont proposés que si votre administrateur a configuré l’e-mail, Slack ou Teams.
:::

## Qui reçoit quoi

Chaque destinataire ne reçoit que ce qu’il pourrait ouvrir lui-même. Kpivia évalue la question une fois par destinataire avec les accès de cette personne. Un destinataire sans accès est ignoré et rien ne lui est envoyé. Les personnes sans compte Kpivia, ainsi que les canaux de discussion, reçoivent un avis avec un lien plutôt que des données, sauf si le propriétaire a activé **Envoyer en tant que propriétaire** : les données que voit le propriétaire sont alors envoyées ; n’utilisez donc cette option que si vous êtes certain que c’est acceptable.

## Planifier un rapport

1. Sélectionnez **Planifications**, puis **Nouveau rapport** dans l’onglet **Rapports**.
2. Donnez-lui un **Nom** et choisissez la **Question enregistrée**. Utilisez **Rechercher une question** pour restreindre une longue liste. La question ne peut pas être modifiée ensuite.
3. Choisissez la **Planification** : tous les jours, en semaine ou le lundi à 08:00, toutes les heures, ou une **Expression cron personnalisée** (cinq champs, par exemple `0 8 * * 1` pour le lundi à 08:00 ; les exécutions doivent être espacées d’au moins cinq minutes). Choisissez votre **Fuseau horaire** pour que « 08:00 » signifie votre 08:00, heure d’été comprise.
4. Choisissez un **Format de la pièce jointe** : aucune pièce jointe (un lien seulement), **CSV** ou **Excel (xlsx)**. Les résultats dépassant la limite de taille sont envoyés sous forme de lien.
5. Ajoutez des destinataires : choisissez un type et une personne (ou une adresse ou un canal) et sélectionnez **Ajouter un destinataire**. Vous pouvez en ajouter jusqu’à 50.
6. Ajoutez un **Message** si vous le souhaitez, puis sélectionnez **Enregistrer**.

![Un rapport planifié pour les lundis matin](../images/en/40-new-report.png)

Le rapport apparaît dans la liste avec son état et sa **Prochaine exécution**. Chaque ligne comporte des boutons pour l’exécuter maintenant, le mettre en pause ou le reprendre, voir les dernières exécutions, le modifier et le supprimer.

![La liste des rapports planifiés](../images/en/41-reports.png)

**Dernières exécutions** montre ce qui s’est passé pour chaque destinataire : *Envoyée*, *Ignorée* (par exemple faute d’accès) ou *Échouée*, avec un court code qui en explique la raison. Une exécution est *Partiellement envoyée* lorsque certains destinataires l’ont reçue et d’autres non.

## Créer une alerte

Une alerte vérifie une question enregistrée selon une planification et prévient les destinataires lorsque sa **condition** est remplie.

1. Ouvrez l’onglet **Alertes** et sélectionnez **Nouvelle alerte**.
2. Choisissez la question et un **Type de condition** :
   - **Seuil** : la valeur est comparée à un nombre fixe, par exemple *Somme de orders.revenue est inférieur à 150000*. Indiquez la **Colonne**, choisissez l’**Agrégat** des lignes (première ligne, somme, minimum, maximum, moyenne ou nombre), l’**Opérateur** et la **Valeur**.
   - **Variation** : la valeur a varié d’un pourcentage donné depuis la vérification précédente, dans un sens ou dans l’autre, hausse ou baisse. La première vérification sert de référence.
   - **Données manquantes** : la question ne renvoie aucune ligne ou une valeur vide, ce qui signifie souvent qu’un flux s’est arrêté.
   - **Anomalie** : le dernier point d’une série temporelle est inhabituel pour son jour de la semaine ou son heure. La question doit renvoyer une colonne de temps et une colonne de valeur ; choisissez une **Sensibilité**.
3. Définissez la **Planification** et le **Fuseau horaire** des vérifications.
4. **Répéter toutes les (minutes)** détermine à quelle fréquence vous recevez un rappel tant que l’alerte reste déclenchée ; 0 notifie une seule fois par changement. Laissez **Notifier au retour à la normale** coché pour être prévenu lorsque la situation se rétablit.
5. Ajoutez des destinataires et sélectionnez **Enregistrer**.

![Une alerte de seuil sur le chiffre d’affaires](../images/en/42-new-alert.png)

![La liste des alertes et leur état](../images/en/43-alerts.png)

Une alerte est *OK*, *Déclenchée* ou *Aucune donnée*. Utilisez **Évaluer maintenant** pour la vérifier immédiatement, **Mettre en sommeil** pour suspendre les notifications pendant une heure, un jour ou une semaine le temps d’examiner la situation, et **Historique** pour voir les changements d’état et les avis envoyés, retenus ou échoués.

## Suivre un indicateur

Dans l’onglet **Indicateurs suivis**, **Suivre un indicateur** envoie un récapitulatif régulier : la valeur, la variation depuis la période précédente, une tendance et les principaux facteurs. Choisissez l’**Indicateur** et sa **Dimension temporelle**, une **Fréquence** (quotidienne, hebdomadaire ou mensuelle) et l’heure. Laissez les destinataires vides pour un récapitulatif personnel. Chaque message contient des liens pour modifier la fréquence ou se désabonner.

## Canaux et tâches d’actualisation

- Les **Canaux** sont des destinations Slack, Microsoft Teams ou webhook que les rapports et alertes peuvent utiliser. Un administrateur ou un utilisateur disposant de l’autorisation nécessaire les ajoute avec une adresse https, qui est stockée chiffrée et n’est plus jamais affichée.
- Les **Tâches d’actualisation** maintiennent à jour dans le cache les résultats d’une question pour des utilisateurs choisis, ou les écrivent dans une table. Elles concernent surtout les administrateurs ; voir les [extraits](extracts.md) pour savoir comment les copies de données sont maintenues à jour.

## En cas de problème

| Ce que vous voyez | Ce qu’il faut faire |
| --- | --- |
| Aucun type e-mail ou canal à choisir | Votre administrateur n’a pas configuré l’e-mail, Slack ni Teams. Demandez-lui ; les utilisateurs peuvent tout de même être destinataires. |
| Un destinataire affiche *Ignorée* | Il n’a pas accès à la question (ou à ses données). Partagez-la d’abord avec lui. |
| Un rapport ne s’est pas exécuté | Vérifiez **Prochaine exécution** et que le rapport n’est pas en pause ; si un serveur était arrêté, il exécute une seule fois un rapport manqué. |
| Une alerte ne se déclenche jamais | Vérifiez le nom de la colonne et l’opérateur avec **Évaluer maintenant**, et consultez **Historique**. |
| Vous recevez trop souvent une alerte | Augmentez **Répéter toutes les (minutes)** ou mettez-la en sommeil. |
