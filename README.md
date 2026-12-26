# skript-docs

Syntaxes de [Skript](https://github.com/SkriptLang/Skript) et de ses add-ons, **générées
automatiquement à partir de leurs releases GitHub ou de leurs versions Modrinth** et publiées ici en
JSON, avec l'historique de chaque génération (Skript : voir [Skript](#skript)).

Les syntaxes ne sont pas lues dans le code source mais **sur un vrai serveur** : le jar de la
dernière release d'un add-on est lancé dans un serveur Paper + Skript jetable, sans réseau, avec un
plugin d'export qui écrit ce que l'add-on a réellement enregistré. Les motifs construits à
l'exécution (helpers, constantes, fichiers de langue, enregistrement conditionnel…) sont donc exacts.

## Couverture

<!-- coverage:start (écrit par `scanner coverage`, ne pas modifier à la main) -->

Au 2026-12-26 :

| | |
|---|---|
| Add-ons suivis (`addons.json`) | 150 |
| Documentés | 150 |
| En attente ou en échec | 0 |
| Syntaxes publiées | 6552 |
| Exclus (`excluded.json`) | 93 |
| — aucun jar publié (`no-public-jar`) | 70 |
| — dépend d'un plugin payant ou introuvable (`unavailable-dependency`) | 8 |
| — abandonné ou défectueux, incompatible avec toutes les images (`incompatible`) | 7 |
| — n'enregistre aucune syntaxe Skript (`not-an-addon`) | 6 |
| — exige un service réseau au démarrage (`needs-service`) | 2 |

<!-- coverage:end -->

Le détail, avec la liste des add-ons en attente, est dans `coverage.json`. Un add-on est
« documenté » quand sa **dernière** génération a réussi. Ce tableau est réécrit à chaque passage.

[`excluded.json`](excluded.json) liste les add-ons examinés puis écartés d'`addons.json`, chacun avec
sa raison (`reason`, `detail`), le code d'erreur rencontré (`errorCode`, `NO_RELEASE` sans aucune
release), la date de la décision et une preuve (`evidence` : extrait du journal ou lien). Un add-on
exclu n'est plus examiné : s'il publie une version utilisable, déplacer son entrée vers
`addons.json`.

## Ajouter un add-on

Une ligne dans [`addons.json`](addons.json), par pull request :

```json
{ "slug": "mongosk", "name": "MongoSK", "repo": "Romitou/MongoSK" }
{ "slug": "skbee", "name": "SkBee", "repo": "ShaneBeee/SkBee", "modrinth": "skbee" }
```

| Champ | |
|---|---|
| `slug` | Dossier sous `addons/` et clé des consommateurs : minuscules, chiffres et tirets, unique. |
| `name` | Nom affiché. |
| `repo` | Dépôt GitHub public, `owner/name`, qui publie le jar dans ses releases. Facultatif avec `modrinth`, pour un add-on sans dépôt public (`repo` est alors vide dans les données). |
| `modrinth` | Facultatif : slug du projet sur [Modrinth](https://modrinth.com), quand l'add-on y est publié (voir [Modrinth](#modrinth)). |
| `asset` | Facultatif : expression régulière choisissant le jar quand une release en contient plusieurs. Par défaut, tous les `.jar` sauf `-sources`/`-javadoc`, et le plus gros (souvent la version « shaded ») s'il en reste plusieurs ; sur Modrinth, le fichier principal de la version. |
| `prereleases` | Facultatif, `false` par défaut : documenter aussi les pré-versions (bêtas et alphas sur Modrinth). Sans release stable, la dernière pré-version est documentée de toute façon. |
| `requires` | Facultatif : noms de plugins de `deps.json` sans lesquels l'add-on ne s'active pas, quand son `plugin.yml` ne le dit pas. Ils sont traités comme des dépendances obligatoires. |

La CI vérifie le fichier et l'existence des dépôts. Si l'add-on dépend d'autres plugins, les ajouter
à [`deps.json`](#dépendances-depsjson). Retirer une ligne arrête les générations ; l'historique reste
(marqué `tracked: false`), sauf à supprimer aussi `addons/<slug>/`.

### Modrinth

Beaucoup d'auteurs publient sur Modrinth plus souvent que sur GitHub, ou seulement là. Quand
l'entrée donne `modrinth`, `plan` regarde aussi les versions du projet pour serveur (paper, spigot,
bukkit, purpur, folia) : la dernière stable, ou la dernière bêta si le projet n'a rien d'autre. Il
documente **la plus récemment publiée** entre cette version et la dernière release GitHub ; la même
version des deux côtés (`v1.2` et `1.2.0` par exemple) reste celle de GitHub. Si l'une des deux
sources ne répond pas ou n'a pas de jar, l'autre est utilisée. Le jar vient alors de
`cdn.modrinth.com`, et son sha512 publié par Modrinth est vérifié ; la génération pointe vers la
version Modrinth (`release.url`, `jarUrl`, `assetId` à 0).

## Les données

```
index.json                                 une ligne par add-on : dernière génération réussie, dernière génération
addons/<slug>/index.json                   l'historique des générations de l'add-on
addons/<slug>/<génération>.json            les syntaxes produites par une génération réussie
addons/<slug>/<génération>.changes.json    ce qui a changé depuis la génération réussie précédente
addons/<slug>/<génération>.examples.json   ce que l'add-on fait de ses propres exemples
addons/<slug>/<génération>.log             fin du journal du serveur d'une génération en échec
addons.json, excluded.json, deps.json      configuration (voir plus haut et plus bas)
coverage.json                              combien d'add-ons sont documentés, en attente, exclus
status.json                                mois du dernier passage
```

Une **génération** est une exécution de l'extraction sur une release ; elle n'est jamais modifiée
ni remplacée. Son identifiant est sa date et son heure (UTC) suivies du tag :
`20261119-165207-v3.0.0`. Pour suivre les changements, lire `index.json`, puis, pour les add-ons
dont `latest.generation` a changé, son changelog (`changes`) ou ses syntaxes (`latest.file`) ; pour du contenu stable, lire
`raw.githubusercontent.com` à un commit plutôt que sur `main`.

### `index.json`

```json
{
  "formatVersion": 1,
  "addons": [{
    "slug": "mongosk", "name": "MongoSK", "repo": "Romitou/MongoSK", "tracked": true,
    "latest": { "generation": "20261119-165207-v3.0.0", "release": "v3.0.0",
                "file": "addons/mongosk/20261119-165207-v3.0.0.json", "syntaxCount": 53,
                "jarSha256": "001dfe68…", "generatedAt": "2026-11-19T16:52:07Z" },
    "last": { "generation": "20261119-165207-v3.0.0", "release": "v3.0.0", "status": "succeeded" }
  }]
}
```

`latest` est la génération réussie la plus récente (`null` s'il n'y en a pas), `last` la plus
récente, avec `errorCode` si elle a échoué.

### `addons/<slug>/index.json`

`slug`, `name`, `repo`, `latest` (identifiant de la dernière génération réussie) et `generations`,
de la plus récente à la plus ancienne. Pour chacune : `id`, `release` (`tag`, `name`, `url`,
`prerelease`, `publishedAt`), `assetId`, `assetName`, `jarUrl`, `jarSha256`, `reason` (pourquoi
elle a eu lieu), `status` (`succeeded` | `failed`), `errorCode`, `errorMessage`, `file`, `log`,
`syntaxCount`, `plugin` (`name`, `version`, `apiVersion` du `plugin.yml`), `image`, `minecraft`,
`skript` (l'image retenue), `attempts` (les images essayées, dans l'ordre : `image`, et `errorCode`
pour celles qui ont échoué), `dependencies` (plugins installés à côté), `warnings`, `generatedAt`, et pour une
génération réussie `changes` (son changelog) et `changeSummary` (`previous`, `added`, `removed`,
`changed`, `unchanged`), ainsi que `examples` et `exampleSummary` (`accepted`, `refused`,
`unconfirmed`, `untested`) quand ses exemples ont été contrôlés.

### `addons/<slug>/<génération>.json`

```json
{
  "format": "skmc-syntax-export", "formatVersion": 1, "language": "en",
  "source": { "plugin": "MongoSK", "version": "3.0.0", "skriptVersion": "2.17.1", "minecraftVersion": "26.3" },
  "events":      [{ "id": "mongo_command_failed", "name": "On Mongo command failed", "documented": false,
                    "description": [], "patterns": ["mongo[(db|sk)] command fail[ed]"], "examples": [],
                    "since": [], "requiredPlugins": [], "cancellable": false }],
  "conditions":  [], "effects": [],
  "expressions": [{ "id": "ExprLastMongoError", "name": "Last Mongo error", "documented": true,
                    "description": ["Returns the error message of the last Mongo request…"],
                    "patterns": ["[the] last mongo[(sk|db)] error"], "examples": ["…"], "since": ["3.0.0"],
                    "requiredPlugins": [], "returnType": "Text" }],
  "sections": [], "structures": [], "types": [], "functions": [],
  "warnings": ["…"],
  "stats": { "total": 53, "ambiguous": 0, "undocumented": 3 }
}
```

Les `id` sont ceux de la documentation de Skript (`DocumentationIdProvider` : nom de classe ou
`@DocumentationId`, id des événements), comme dans le JSON de Skript et du Skript Hub Docs Tool. Un
élément sans `@Name` a `documented: false` et un titre tiré de sa classe (`ExprMongoKeys` →
« Mongo Keys »). `stats.ambiguous` compte les éléments attribués sans autre preuve (voir
[Attribution](#attribution-des-syntaxes)).

#### `parsing`

Pour un programme qui lit des scripts sans avoir l'add-on (l'éditeur de skript-mc.fr), chaque élément
sauf les fonctions a un champ `parsing`. L'exporteur le remplit en faisant lire à Skript des lignes
fabriquées d'après les motifs, avec le vrai add-on (`SyntaxProbe.java`) : rien n'est exécuté.

```json
{ "id": "ExprLastMongoError", "parsing": {
    "patterns": [{ "pattern": "[the] last mongo[(sk|db)] error", "single": true }],
    "returns": "string", "changers": { "set": ["string"], "reset": [] }, "onlyIn": ["mongo_command_failed", "skript:join"] } }
```

- `patterns` : les motifs tels que l'add-on les enregistre, avec les noms de code des types
  (`offlineplayer`, `offlineplayers` au pluriel) ; `single` : l'expression donne une seule valeur quand
  on lui en donne de seules ;
- `body` : `required` pour une section, `optional` si elle s'emploie aussi sans rien dessous ;
- `returns`, `changers` : le type rendu, et les types acceptés par chaque modification possible ;
- `declared`, dans un motif : il n'accepte, dans ses expressions régulières (ou ses textes, s'il n'en a pas), que
  des noms déclarés par une structure de l'add-on, une classe par exemple.
- `onlyIn` : les seuls événements où la syntaxe marche. Un `id` d'événement de cet add-on, ou
  `skript:` et celui d'un événement de Skript, `skript:#command`, `skript:#function`, `skript:#section`
  (seulement sous une section de l'add-on) ;
- `values` (événements) : les types `x` pour lesquels `event-x` existe ;
- `codeName` (à côté de `parsing`), `literals`, `constants`, `from`, `to`, `events` (types) : le nom de
  code, si une valeur s'écrit telle quelle dans un script, la liste des valeurs quand elle est fixe, les
  types acceptés à la place de celui-ci et ceux qu'il remplace, les événements de Skript où
  `event-<type>` existe. `hiddenTypes`, à la racine, dit la même chose des types sans documentation, qui
  ne comptent pas dans les statistiques.

Un champ absent veut dire « on ne sait pas », jamais « non ». Tout `parsing` manque pour les générations
d'avant et pour les images de repli de Skript < 2.14. Il n'entre pas dans les changelogs.

### `addons/<slug>/<génération>.changes.json`

Le changelog d'une génération réussie, par rapport à la génération réussie précédente de l'add-on
(`previous`, absent pour la première : tout est alors `added`). Les syntaxes sont comparées par
catégorie et `id` ; un `id` qui change de catégorie est retiré de l'une et ajouté à l'autre.

```json
{
  "formatVersion": 1, "addon": "mongosk", "generation": "20261201-101500-v3.1.0",
  "previous": "20261119-165207-v3.0.0",
  "added":   [{ "category": "effect", "id": "EffMongoInsert", "name": "Insert" }],
  "removed": [{ "category": "type", "id": "mongoskdocument", "name": "MongoSK Document" }],
  "changed": [{ "category": "expression", "id": "ExprMongoKeys", "name": "Mongo document keys",
                "fields": ["patterns"] }],
  "unchanged": 51
}
```

`fields` nomme les champs de l'export qui diffèrent (`name`, `description`, `patterns`, `examples`,
`since`, `requiredPlugins`, `keywords`, `documented`, `deprecated`, `returnType`, `cancellable`).
Une génération refaite sans changement (nouvelles images, dépendance ajoutée…) a un changelog vide :
un consommateur peut l'ignorer. `scanner changes` écrit les changelogs qui manquent aux générations
publiées avant leur existence.

### `addons/<slug>/<génération>.examples.json`

Les exemples de la documentation, lus par Skript avec le vrai add-on, sur le serveur qui vient de
l'exporter. Ils sont **analysés, jamais exécutés** : `accepted` veut dire sans erreur, pas que
l'exemple fait ce qu'il annonce.

```json
{
  "formatVersion": 1, "addon": "mongosk", "generation": "20261201-101500-v3.1.0",
  "skript": "2.17.1", "minecraft": "26.3",
  "results": [{ "category": "effect", "id": "EffMongoInsert", "status": "accepted", "context": "on load" },
              { "category": "expression", "id": "ExprMongoKeys", "status": "refused", "context": "on load",
                "error": "Can't understand this expression: '…'" }]
}
```

Une ligne par syntaxe qui a des exemples. `status` :

- `accepted` : aucune erreur ;
- `refused` : une erreur partout où l'exemple a été essayé (`error` est la première du meilleur essai) ;
- `unconfirmed` : refusé, mais le temps a manqué pour l'essayer dans tous les événements de l'add-on ;
- `untested` : le temps a manqué avant la fin des essais courants.

Un extrait (`send …`) est essayé dans les événements courants de Skript, puis dans ceux de l'add-on
dont le motif s'écrit sans valeur ; `context` est celui retenu, absent pour un script complet. Un
exemple `refused` n'est donc pas forcément faux : il peut lui manquer une variable, une option ou un
événement que la documentation décrit autour. Le fichier manque pour les générations d'avant ce
contrôle, pour les add-ons sans exemple et pour les images de repli (`exporter-legacy` n'en fait pas).

## Fonctionnement

```
toutes les 6 h ─► plan : pour chaque add-on d'addons.json, la dernière release du dépôt
                         (hors brouillons, hors pré-versions sauf demande) ou la dernière version
                         Modrinth si elle est plus récente, et son jar ;
                         une génération si quelque chose a changé depuis la précédente
                         (et Skript lui-même, pour la version des images)
               ─► extract (une tâche par add-on, aucune permission d'écriture, aucun secret) :
                         télécharge le jar, lit plugin.yml, installe les dépendances de deps.json,
                         lance le conteneur d'extraction → résultat en artefact
               ─► publish (contents: write, n'exécute aucun code d'add-on) :
                         ne retient que les résultats planifiés, les vérifie et les nettoie,
                         ajoute la génération à l'historique, réécrit index.json, committe
```

Une nouvelle génération a lieu quand :

- l'add-on n'en a encore aucune, ou une **nouvelle release** est sortie ;
- le jar de la release a été remplacé ;
- les images d'extraction ont changé (`extractor/images.json` : nouvelle version de Skript ou de
  Minecraft), y compris pour une release déjà générée avec succès ;
- la dernière génération a échoué et `deps.json` ou `extractor/fallback-images.json` a changé (une
  dépendance manquante ou une image plus ancienne a été ajoutée) ;
- la dernière génération a réussi sans une dépendance facultative, désormais dans `deps.json` ;
- elle est demandée : onglet *Actions* → *Extract syntaxes* → *Run workflow*, avec le `slug` d'un
  add-on et `force`.

Rien d'autre : une génération n'est jamais refaite pour rien. Chaque passage en lance au plus 20 ;
la suite attend le suivant. À la main, *Run workflow* accepte un autre plafond (`max`, jusqu'à 999 ;
GitHub limite une matrice à 256 tâches).

| Dossier | Rôle |
|---|---|
| `scanner/` | Programme Go : `validate`, `plan`, `extract`, `publish`, `changes`, `coverage`. |
| `extractor/exporter/` | Plugin Bukkit chargé dans le serveur : exporte les syntaxes de l'add-on cible, contrôle ses exemples, puis arrête le serveur. |
| `extractor/exporter-legacy/` | Le même pour les versions de Skript antérieures à la 2.14 (Java 8, ancienne API d'enregistrement). |
| `extractor/image/` | Image Docker : Paper + Skript patchés à la construction, référence de Skript enregistrée, démarrage hors ligne. |
| `extractor/images.json` | Les images principales (Minecraft, Java, Skript), lues par les workflows et le scanner. |
| `extractor/fallback-images.json` | Les images de repli, plus anciennes, pour les add-ons que les principales ne font pas tourner. |
| `extractor/test-addon/`, `extractor/test/run.sh` | Add-on minimal et test de bout en bout d'une image. |
| `.github/workflows/extract.yml` | Le cycle ci-dessus. |
| `.github/workflows/images.yml` | Construit, teste et publie les images sur GHCR. |
| `.github/workflows/ci.yml` | Tests du scanner, vérification de la configuration. |

### Attribution des syntaxes

Skript garde toutes les syntaxes dans un seul registre (le `JSONGenerator` de Skript exporte donc
tout, Skript compris). L'exporter :

1. retire ce que Skript enregistre seul, noté une fois à la construction de l'image
   (`/opt/skmc/baseline.json`), avec les mêmes Paper et Skript ;
2. attribue le reste avec l'origine que Skript enregistre et le plugin dont le class loader fournit
   les classes de l'élément. Ce qui vient d'un autre plugin (une dépendance elle-même add-on) est
   écarté, comme les hooks de Skript (Vault, WorldGuard…).
   Une classe que l'add-on fabrique au démarrage (DiSky construit ainsi la plupart de ses événements)
   n'appartient à aucun plugin : elle est attribuée par la classe dont elle hérite.

Seul cas sans preuve : un élément bâti sur une classe générique de Skript (`SimpleEvent` avec un
événement Bukkit/Paper). Il est gardé et compté dans `stats.ambiguous`.

### Skript

Les syntaxes de **Skript lui-même** sont une génération comme une autre, sous `addons/skript` (slug
réservé : `addons.json` ne peut pas le lister). Elles sont produites pour la version de Skript des
images principales (`extractor/images.json`), sur la plus récente, avec `SKMC_EXPORT_TARGET=Skript` :
rien n'est alors soustrait, et Skript enregistre les syntaxes de **tous ses hooks** (Vault, régions
WorldGuard, GriefPrevention, Residence, PreciousStones) sans leurs plugins, avec
`skript.forceregisterhooks`, comme pour sa documentation officielle. Les `id` sont ceux du
`JSONGenerator` de Skript (`DocumentationIdProvider`). Une génération a lieu quand la version de Skript
des images change, quand les images changent, ou à la demande (`skript` comme slug du workflow
*Extract syntaxes*). `extractor/test/skript.sh` vérifie cet export sur chaque image principale.

### Choix de l'image

Les **images principales** (`extractor/images.json`) ont la dernière version de Skript. Beaucoup
d'add-ons ne sont plus mis à jour et ne s'activent que sur un serveur plus ancien : les **images de
repli** (`extractor/fallback-images.json`) sont là pour eux.

| Image | Minecraft | Java | Skript | Exporter |
|---|---|---|---|---|
| principale | 26.3 | 25 | 2.17.1 | `exporter` |
| principale | 1.21.11 | 21 | 2.17.1 | `exporter` |
| repli | 1.21.11 | 25 | 2.14.3 | `exporter` |
| repli | 1.21.4 | 21 | 2.10.2 | `exporter-legacy` |
| repli | 1.20.4 | 21 | 2.8.7 | `exporter-legacy` |
| repli | 1.19.4 | 17 | 2.7.3 | `exporter-legacy` |
| repli | 1.16.5 | 11 | 2.6.4 | `exporter-legacy` |

L'ordre des essais est toujours le même :

1. les images principales, au plus deux : la plus ancienne qui satisfait l'`api-version` de l'add-on
   (Paper garde les vieux plugins mais retire des API avec le temps), puis la suivante ;
2. les images de repli, de la version de Skript la plus récente à la plus ancienne.

La première image qui exporte au moins une syntaxe est retenue. Le scanner passe à la suivante quand
Paper refuse le plugin (`TARGET_NOT_FOUND`), qu'il ne s'active pas (`TARGET_NOT_ENABLED`),
n'enregistre rien (`NO_SYNTAX`) ou arrête le serveur (`CONTAINER_FAILED`) ; toute autre erreur d'une
image principale est définitive. Si toutes échouent, la génération garde l'erreur de la première, et
le `.log` contient la fin du journal de chacune. L'ensemble des essais d'un add-on est borné
(`SCANNER_TOTAL_TIMEOUT`, 10 minutes). La génération dit quelle image a été retenue (`image`) et
lesquelles ont été essayées (`attempts`).

Sont écartées d'office les images dont le Minecraft est plus ancien que l'`api-version`, dont la Java
est trop ancienne pour les classes de l'add-on ou de ses dépendances (un jar compilé pour Java 25 ne
se charge pas sur Java 21 ; les classes de `META-INF/versions` ne comptent pas), ou pour lesquelles
`deps.json` n'a pas de version d'une dépendance obligatoire.

Modifier `fallback-images.json` ne relance que les add-ons dont la dernière génération a échoué,
alors que modifier `images.json` les relance tous.

## Sécurité

Un jar d'add-on est du code arbitraire.

- **Le conteneur d'extraction** : aucun réseau (`--network none`), racine en lecture seule (tmpfs
  pour le serveur), utilisateur non root, aucune capability, `no-new-privileges`, mémoire, swap, CPU,
  processus et durée bornés.
- **La tâche `extract`** n'a ni droit d'écriture ni secret (`contents: read`, `packages: read` pour
  les images, avec une connexion à GHCR fermée avant l'extraction) : même une sortie de conteneur ne
  donne qu'une VM jetable.
- **La tâche `publish`**, seule à pouvoir committer, n'exécute aucun code d'add-on et traite les
  résultats comme non fiables : l'identité de ce qui est publié (add-on, release, jar) vient du plan,
  calculé avant toute extraction ; un résultat qui ne correspond à aucune génération planifiée est
  ignoré ; les exports sont vérifiés (format, 3 000 syntaxes au plus, champs nettoyés et bornés,
  champs inconnus retirés).
- **Téléchargements** : seulement les fichiers des releases du dépôt déclaré
  (`https://github.com/<repo>/releases/download/…`) ou des versions du projet Modrinth déclaré
  (`https://cdn.modrinth.com/data/<projet>/versions/…`, sha512 vérifié), 64 Mo au plus. Les dépendances viennent de
  `deps.json`, avec leur sha256 vérifié.
- **Ce qui est suivi** passe par une pull request relue ; un consommateur (Skript-MC par exemple)
  peut en plus faire relire chaque génération avant de la publier.

## Dépendances (`deps.json`)

Les conteneurs n'ayant pas de réseau, les plugins dont un add-on dépend doivent être listés ici. Le
dépôt ne contient pas leurs jars (leurs licences ne permettent pas toujours de les redistribuer) :
seulement leur lien et leur sha256, téléchargés quand un add-on en a besoin.

```json
{
  "plugins": [
    { "name": "Vault", "url": "https://github.com/MilkBowl/Vault/releases/download/1.7.3/Vault.jar",
      "sha256": "…", "note": "facultatif : provenance, licence" }
  ]
}
```

`name` est le `name` du `plugin.yml` du plugin (et `provides` ses autres noms). Les autres champs sont
facultatifs :

| Champ | |
|---|---|
| `requires` | Autres plugins de `deps.json` à installer avec lui. |
| `minecraft`, `skript` | Version la plus ancienne de Minecraft ou de Skript avec laquelle ce jar fonctionne. |
| `java` | Version de Java la plus ancienne avec laquelle il fonctionne, quand ses classes ne le disent pas bien (classes récentes facultatives dans un jar compatible Java 8). |
| `libraries` | Bibliothèques Maven qu'il demande à Paper par son code (chargeur d'un `paper-plugin.yml`) et non par `libraries:`. |
| `files` | Fichiers qu'il téléchargerait lui-même au démarrage : `path` (sous `plugins/`), `url`, `sha256`. |

Un même `name` peut avoir **plusieurs entrées**, pour servir des images différentes : la première qui
convient à l'image est installée. Mettre donc la plus récente d'abord, avec son minimum. Pour le
sha256 :

```bash
curl -fsSL "$URL" | sha256sum
```

Une dépendance obligatoire absente fait échouer la génération (`MISSING_DEPENDENCY`) ; une
dépendance facultative absente donne un avertissement (les syntaxes qui en dépendent manquent).
Modifier `deps.json` relance les add-ons dont la dernière génération a échoué. Un lien sur
`github.com` peut passer par les hôtes où GitHub sert ses fichiers de release, et un lien sur
`ci.codemc.io` par `ci-resources.codemc.io` ; tout autre lien reste limité à son propre hôte. Préférer
une release GitHub ou Modrinth : certains plugins (Citizens, NoCheatPlus) n'existent que sur le
Jenkins de leur auteur, qui peut supprimer ses anciens builds (la génération échoue alors, le sha256
empêchant tout remplacement silencieux).

### Bibliothèques (`libraries:` du `plugin.yml`)

Paper télécharge au démarrage les bibliothèques Maven qu'un plugin déclare dans `libraries:`
(`com.mysql:mysql-connector-j:9.2.0`…), ce que le conteneur sans réseau ne peut pas. La tâche
`extract` les télécharge donc **avant**, avec leurs dépendances, par Maven dans un conteneur à part
(image `maven`, sans capability) : le code de l'add-on ne tourne pas. Elles sont résolues toutes
ensemble, comme Paper le fait (une par une, les versions retenues diffèrent). Le serveur les trouve ensuite
dans son dossier `libraries`, enregistrées comme venant de `central`, et ne télécharge rien. 20
bibliothèques au plus, sans intervalle de versions ; un échec donne `LIBRARY_DOWNLOAD_FAILED`.

## Mise en place

1. **Images** : le workflow *Extractor images* les construit et les publie à chaque changement
   d'`extractor/` (ou à la main). Après la première publication, passer le paquet
   `skript-docs-extractor` en **public** (*Packages* → paramètres du paquet) : la tâche `extract`
   les tire alors sans se connecter.
2. **Workflow d'extraction** : rien à configurer, il ne lit que GitHub et l'API publique de Modrinth.
3. Un dépôt public sans activité pendant 60 jours voit ses workflows planifiés désactivés par
   GitHub : `status.json`, réécrit chaque mois, produit au moins un commit par mois.

### Nouvelle information dans les exports

Quand l'exporteur en dit plus, augmenter `revision` dans `extractor/images.json` : les tags des images ne
changent pas, mais tous les add-ons sont extraits de nouveau (20 par passage). Attendre que le workflow
d'images ait fini avant le passage suivant, qui prendrait sinon les anciennes.

### Fiabilité par add-on

`extractor/test/reliability.py` compare un moteur qui ne connaît que les exports aux vrais add-ons, sur
leurs propres exemples ; le mode d'emploi est en tête du script. Derniers résultats : [RELIABILITY.md](RELIABILITY.md).

### Nouvelle version de Skript ou de Minecraft

Pour Skript, le workflow *Skript update* regarde chaque jour la dernière release stable de
SkriptLang/Skript. Quand elle est plus récente que celle des images et que son jar est sur
`repo.skriptlang.org`, il construit et vérifie les images principales avec elle (add-on de test,
export de Skript), puis ouvre une pull request qui modifie `extractor/images.json`, avec le résultat
des vérifications : une pull request ouverte par le jeton du workflow ne lance pas les autres
workflows. Il faut l'autoriser dans *Settings* → *Actions* → *General* (« Allow GitHub Actions to
create and approve pull requests »). La fusionner suffit : la suite est automatique.

Sinon, modifier `extractor/images.json`. Le workflow d'images reconstruit, recalcule la référence de
Skript, teste et publie ; les passages suivants produisent une nouvelle génération de chaque add-on
avec les nouvelles images (20 par passage). Quand la nouvelle version de Skript retire une API encore
utilisée, garder l'ancienne dans `extractor/fallback-images.json` (`exporter` à partir de Skript 2.14,
`exporter-legacy` avant).

### En local

```bash
docker build -t skript-docs-extractor:26.3-skript2.17.1 -f extractor/image/Dockerfile extractor
```

Une image de repli prend ses versions en arguments :

```bash
docker build -t skript-docs-extractor:1.20.4-skript2.8.7 --build-arg PAPER_VERSION=1.20.4 --build-arg JAVA_VERSION=21 --build-arg SKRIPT_VERSION=2.8.7 --build-arg EXPORTER=exporter-legacy -f extractor/image/Dockerfile extractor
```

```bash
extractor/test/run.sh skript-docs-extractor:26.3-skript2.17.1
```

```bash
cd scanner && go build -o ../scanner-bin . && cd ..
```

```bash
./scanner-bin plan --addon mongosk > plan.json
```

```bash
SCANNER_IMAGE_REPOSITORY=skript-docs-extractor ./scanner-bin extract --job "$(jq -c '.jobs[0]' plan.json)" --out results/0
```

```bash
./scanner-bin publish --plan plan.json --results results
```

`plan` et `validate --check-repos` lisent `GITHUB_TOKEN` s'il est défini (limite de l'API GitHub) ;
`validate --check-repos` vérifie aussi que les projets Modrinth existent.
Variables d'`extract` : `SCANNER_IMAGE_REPOSITORY` (images locales), `SCANNER_ALLOWED_HOSTS` (hôtes
de téléchargement, ceux de GitHub et `cdn.modrinth.com` par défaut), `SCANNER_MAX_JAR_MB` (64), `SCANNER_TIMEOUT` (4m, par image ;
l'étude des syntaxes s'arrête d'elle-même après 45 s, le contrôle des exemples après 90 s, et au plus tard 170 s après le démarrage du serveur),
`SCANNER_TOTAL_TIMEOUT` (10m, toutes les images d'un add-on),
`SCANNER_MEMORY` (1536m), `SCANNER_CPUS` (2), `SCANNER_DOCKER_RUNTIME` (par exemple `runsc`),
`SCANNER_MAVEN_IMAGE` (`maven:3.9-eclipse-temurin-21`) et `SCANNER_MAVEN_DOCKER_ARGS` (arguments de
`docker run` en plus pour Maven, derrière un proxy par exemple).

## Codes d'erreur

| Code | Signification |
|---|---|
| `DOWNLOAD_FAILED`, `HOST_NOT_ALLOWED`, `JAR_TOO_LARGE` | Le jar n'a pas pu être téléchargé (ou pas depuis un hôte autorisé). |
| `JAR_CHECKSUM` | Le jar téléchargé depuis Modrinth ne correspond pas au sha512 publié. |
| `INVALID_JAR`, `NO_PLUGIN_YML` | Ce n'est pas un plugin Bukkit/Paper. |
| `NOT_A_SKRIPT_ADDON`, `SKRIPT_ITSELF` | Le plugin ne dépend pas de Skript, ou c'est Skript lui-même. |
| `MISSING_DEPENDENCY`, `DEPENDENCY_CHECKSUM` | Une dépendance obligatoire manque à `deps.json`, ou son jar ne correspond plus au sha256. |
| `LIBRARY_DOWNLOAD_FAILED` | Une bibliothèque du `plugin.yml` n'a pas pu être téléchargée (ou ses coordonnées ne sont pas acceptées). |
| `NO_COMPATIBLE_IMAGE` | L'`api-version` demande une version de Minecraft, ou les classes une version de Java, plus récente que toutes les images. |
| `TARGET_NOT_FOUND`, `TARGET_NOT_ENABLED` | Paper a refusé le plugin, ou il ne s'est pas activé, sur toutes les images essayées : voir le `.log`. |
| `TIMEOUT`, `CONTAINER_FAILED`, `NO_OUTPUT`, `INVALID_OUTPUT`, `EXPORT_CRASHED` | Le serveur ou l'export a échoué : voir le `.log`. |
| `BASELINE_MISSING`, `BASELINE_MISMATCH` | Image mal construite. |
| `INVALID_EXPORT`, `NO_SYNTAX` | L'export a été refusé à la publication, ou il est vide. |
| `SCANNER_ERROR`, `UNKNOWN` | Erreur interne. |

Une release dont aucune pièce jointe n'est un jar utilisable (ni de version Modrinth plus récente)
n'est pas planifiée ; le journal du workflow (*Plan*) le signale.

## Contenu publié

Les descriptions et exemples publiés ici sont ceux que les auteurs des add-ons ont écrits dans leur
code (annotations `@Name`, `@Description`, `@Examples`…). Un auteur qui ne souhaite pas que la
documentation de son add-on figure ici peut ouvrir une issue : l'add-on sera retiré d'`addons.json`
et son dossier supprimé.
