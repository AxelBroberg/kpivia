# Accélérer les questions avec les extraits

Un **extrait** est une copie d’une table ou d’un modèle sémantique que Kpivia maintient à jour selon une planification. Les questions qui peuvent utiliser la copie répondent rapidement et ne chargent pas votre système source. Ce chapitre explique quand cela vaut la peine, comment le configurer et comment savoir à quel point les chiffres sont frais.

::: tip Ce qu’il vous faut
- Pour voir les extraits et leur fraîcheur : le rôle **Analyste**, **Éditeur** ou **Admin** et l’accès à la source de données.
- Pour créer, modifier, actualiser ou supprimer des extraits, et pour changer le mode d’une source de données : le rôle **Admin** (l’autorisation `extracts.manage`) et des droits de gestion sur la source de données.
- Un administrateur doit avoir configuré le stockage des extraits sur le serveur. Si vous voyez un avis indiquant que le stockage des extraits n’est pas configuré, demandez à votre administrateur (`KPIVIA_EXTRACTS_DIR` dans le [guide d’exploitation](../../operations/extracts.md)).
:::

## En direct ou extrait ?

Par défaut, chaque question s’exécute **en direct** : Kpivia envoie la requête à la source de données à chaque fois. C’est toujours à jour, mais une grande table ou un système distant lent peut rendre les graphiques et tableaux de bord pénibles à utiliser.

| | En direct | Extrait |
| --- | --- | --- |
| Les chiffres sont | actuels | aussi anciens que la dernière actualisation |
| Vitesse | dépend de la source | rapide, après un petit coût de démarrage fixe |
| Charge sur la source | chaque requête | une lecture par actualisation |
| Convient pour | les petites tables, les données qui doivent être exactes à l’instant | les grandes tables, les sources distantes ou très sollicitées, les tableaux de bord que beaucoup de personnes ouvrent |

Les extraits sont rentables sur les grandes tables et sur les sources distantes ou très utilisées. Sur une petite table dans une base rapide, une requête en direct peut être tout aussi rapide ; il n’y a donc rien à gagner.

Deux limites sont à connaître :

- Seules les questions construites avec le [générateur de requêtes](asking-questions.md) sur un modèle sémantique peuvent utiliser un extrait. **Le SQL que vous écrivez vous-même s’exécute toujours en direct.**
- Une question qui mélange plusieurs modèles, ou qui utilise un modèle dont les champs contiennent du SQL brut, s’exécute aussi en direct.

## Créer un extrait

1. Sélectionnez **Extraits** dans le menu, puis **Nouvel extrait**.
2. Donnez-lui un **Nom**.
3. Choisissez la **Source** : une **Table** d’une source de données, ou un **Modèle sémantique**. Copier un modèle est le moyen le plus simple d’accélérer les questions que les gens construisent dans le générateur de requêtes.
4. Définissez la **Planification (cron)**, par exemple `0 * * * *` pour toutes les heures, et le **Fuseau horaire**.
5. Définissez **Obsolescence maximale (minutes)** : l’ancienneté maximale de la copie avant que les questions cessent de l’utiliser en mode **Automatique**.
6. Sélectionnez **Créer l’extrait**.

![La boîte de dialogue d’un nouvel extrait](../images/en/50-new-extract.png)

Sous **Stratégie d’actualisation**, vous pouvez laisser **Actualisation complète** (tout copier à chaque fois). Pour les tables qui ne font que grossir, **Ajout** ne lit que les nouvelles lignes après une **Colonne de filigrane** (une date ou un nombre toujours croissant), et **Upsert** met aussi à jour les lignes modifiées d’après la clé. Ces stratégies sont plus rapides pour les très grandes tables. Des champs facultatifs limitent les **Colonnes** et les lignes (**Filtre**) copiées, et les limites de taille et de rétention protègent le disque du serveur.

La page **Extraits** liste chaque copie avec son état, sa taille, et ses dernière et prochaine actualisations. Les icônes d’une ligne permettent de modifier l’extrait, de l’**actualiser maintenant**, de le mettre en pause ou de le supprimer. Sélectionnez **Actualiser maintenant** après en avoir créé un pour le remplir tout de suite.

![La liste des extraits](../images/en/51-extracts.png)

Si une actualisation échoue, l’ancienne copie continue d’être utilisée et l’état affiche **Échec** avec le nombre d’échecs consécutifs. Kpivia réessaie avec un délai croissant.

## Choisir un mode pour la source de données

Un extrait n’est utilisé que si la source de données est configurée pour l’utiliser. Ouvrez **Sources de données**, sélectionnez la source, et dans l’onglet **Paramètres** repérez **Accélération des requêtes** et **Mode extrait** :

- **En direct** : toujours interroger la source de données (le choix par défaut).
- **Extrait** : n’utiliser que des extraits suffisamment frais ; sinon la question échoue plutôt que d’afficher de vieux chiffres.
- **Automatique** : utiliser un extrait lorsqu’il est assez frais et couvre la question, et se rabattre sinon sur la source en direct. C’est le meilleur choix pour la plupart des équipes.

![Le mode extrait sur une source de données](../images/en/52-extract-mode.png)

Un mode défini sur un seul modèle l’emporte sur celui de la source de données.

## Voir la fraîcheur des chiffres

Quand un résultat provient d’un extrait, un badge l’indique :

- **Extrait, au …** à côté du nombre de lignes dans le générateur de requêtes, indiquant quand la copie a été réalisée.
- **Actualiser les données** demande une nouvelle actualisation immédiate, si vous avez le droit de gérer les extraits.
- Les tableaux de bord affichent la même fraîcheur, afin que chacun sache à quel point la page est à jour.

![Un résultat servi par un extrait](../images/en/53-extract-freshness.png)

Les résultats sans badge proviennent directement de la source, en direct. La page Extraits affiche **Données au …** pour chaque copie. La traçabilité et le catalogue signalent les données **Périmé** lorsqu’une actualisation échoue ou est en retard.

## Dépannage

**Les chiffres semblent anciens.** Vérifiez si le badge indique **Extrait, au …**. Sélectionnez **Actualiser les données**, ou attendez la prochaine actualisation planifiée. Si vous avez besoin de chiffres exacts, passez la source en **En direct** ou écrivez une question SQL.

**Une question est toujours lente.** Elle s’exécute peut-être en direct. Les questions SQL, les questions portant sur plusieurs modèles et les sources en mode **En direct** n’utilisent pas d’extraits. Vérifiez le mode de la source de données et qu’un extrait couvre le modèle ou la table.

**L’extrait affiche Échec.** Ouvrez la ligne : elle indique combien d’actualisations ont échoué de suite. Les causes courantes sont une source indisponible, une table modifiée, ou un filtre qui renvoie soudain beaucoup moins de lignes qu’avant (Kpivia refuse une copie qui rétrécit de façon suspecte). Corrigez la cause et sélectionnez **Actualiser maintenant** ; l’ancienne copie continue d’être servie entre-temps. Demandez à votre administrateur de consulter le journal du serveur pour plus de détails.

**Une actualisation est bloquée.** Utilisez l’icône d’annulation sur la ligne ; une actualisation en cours s’arrête en quelques secondes.

**Vous ne voyez pas Extraits ou Nouvel extrait.** Votre rôle n’a pas l’autorisation. Demandez à un administrateur.

## Autres moyens de garder les questions rapides

- Demandez moins de lignes : ajoutez des filtres et utilisez la limite de lignes dans le [générateur de requêtes](asking-questions.md).
- Regroupez par mois ou par semaine plutôt que par jour ou par enregistrement individuel quand vous n’avez besoin que d’une tendance.
- Sur les tableaux de bord, utilisez moins de cartes par onglet ; chaque carte exécute sa propre question.
- Les questions répétées sont mises en cache pendant un court moment ; un second coup d’œil est donc généralement instantané.
- Pour les fichiers volumineux, [téléversez](uploading-files.md) uniquement les colonnes dont vous avez besoin.
