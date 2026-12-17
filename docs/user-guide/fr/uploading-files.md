# Téléverser des fichiers

Vous pouvez analyser une feuille de calcul ou un export de données sans base de données. Téléversez un fichier et Kpivia le transforme en table que vous pouvez explorer comme n’importe quelle autre.

::: tip Ce qu’il vous faut
- Une source de données de type **Uploaded files** (fichiers téléversés). Si vous n’en avez pas, créez-la une fois : voir ci-dessous.
- Un fichier CSV, TSV, Excel ou Parquet. Pour Excel, la première feuille est utilisée.
:::

## Créer une source pour les fichiers téléversés

1. Sélectionnez **Sources de données**, puis **Ajouter une source de données**.
2. Choisissez le type **Uploaded files** et donnez-lui un **Nom**, par exemple « Fichiers téléversés » ou « Feuilles marketing ».
3. Sélectionnez **Ajouter la source de données**.

![Ajout d’une source de données de type Uploaded files](../images/en/15-upload-source.png)

Votre administrateur doit avoir activé le stockage des fichiers téléversés sur le serveur. Si le téléversement échoue tout de suite avec une erreur de serveur, demandez-lui de vérifier qu’un répertoire de données est configuré.

## Téléverser un fichier

1. Ouvrez la source. L’onglet **Fichiers** s’affiche.
2. Sous **Fichier**, choisissez le fichier sur votre ordinateur.
3. Vérifiez le nom de la **Table**. Kpivia en propose un à partir du nom du fichier. Utilisez des lettres minuscules, des chiffres et des tirets bas, en commençant par une lettre.
4. Choisissez ce qui se passe **Si la table existe** :
   - **Arrêter** : rien ne change si une table portant ce nom existe déjà (le choix par défaut, le plus sûr) ;
   - **La remplacer** : le nouveau fichier prend la place de la table ;
   - **Ajouter les lignes** : les lignes sont ajoutées à la suite, par exemple l’export du mois suivant.
5. Définissez éventuellement **Conserver (jours)**. Passé ce nombre de jours, la table est supprimée automatiquement. Vide ou 0 la conserve.
6. Sélectionnez **Aperçu** pour voir les premières lignes et les types de colonnes détectés par Kpivia.

![L’aperçu de customers.csv avec les types de colonnes détectés](../images/en/16-upload-preview.png)

7. Si tout vous semble correct, sélectionnez **Téléverser**.

La nouvelle table apparaît dans la liste avec son nombre de lignes et sa date de mise à jour.

![La liste des tables téléversées](../images/en/17-uploaded-tables.png)

## Utiliser la table

Ouvrez [l’éditeur SQL](sql-editor.md), choisissez la source téléversée et interrogez la table par son nom. Pour l’utiliser dans le générateur de requêtes, une personne ayant le rôle Éditeur doit d’abord la décrire dans un [modèle](concepts.md#modele).

## Conseils pour de bons fichiers

- Mettez les noms de colonnes dans la première ligne et rien au-dessus. Évitez les cellules fusionnées et les lignes de totaux en bas.
- Gardez un seul type de valeur par colonne : toutes les dates dans le même format, des nombres sans unités ni séparateurs de milliers.
- Pour supprimer une table, sélectionnez son bouton de suppression dans la liste. Cela supprime aussi les données stockées.
