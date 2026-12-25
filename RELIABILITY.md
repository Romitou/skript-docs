# Fiabilité du moteur par add-on

Le moteur du site (SkriptStandalone) ne contient pas les add-ons : il ne connaît que les exports de ce
dépôt. Ce tableau compare ses réponses à celles des vrais add-ons, le 25 décembre 2026.

**Sur 5216 scripts et 61 add-ons : 99 % des scripts justes sont acceptés, 97 % des scripts faux sont refusés.**

## Lire le tableau

Chaque script vient des exemples de la documentation de l'add-on, essayés dans plusieurs évènements. Le vrai
add-on, installé sur un serveur Paper, a dit s'il l'accepte ; le moteur répond ensuite à la même question.

- **Erreur à tort** : l'add-on accepte le script, le moteur le refuse.
- **Erreur manquée** : l'add-on refuse le script, le moteur l'accepte.
- « Non mesuré » : aucun script de cette sorte.

| Add-on | Scripts | Justes acceptés (erreurs à tort) | Faux refusés (erreurs manquées) |
|---|---:|---:|---:|
| **Total** | 5216 | 99 % (23) | 97 % (101) |
| lusk | 470 | 99 % (2) | 92 % (16) |
| displayentityutils | 320 | 100 % (0) | 100 % (0) |
| skonic | 274 | 99 % (1) | 100 % (0) |
| funnyskaddon | 271 | 87 % (9) | 100 % (0) |
| skcrew | 271 | 100 % (0) | 91 % (18) |
| disky | 243 | 95 % (2) | 94 % (12) |
| skdragonrecode | 232 | 100 % (0) | 96 % (7) |
| skript-particle | 213 | 100 % (0) | 100 % (0) |
| skript-advancements | 211 | 100 % (0) | 96 % (8) |
| skdialogs | 208 | 100 % (0) | 97 % (6) |
| mongosk | 175 | 100 % (0) | 100 % (0) |
| skwhy | 158 | 100 % (0) | 100 % (0) |
| skjson | 155 | 100 % (0) | 100 % (0) |
| hippo | 151 | 50 % (1) | 100 % (0) |
| skript-pk | 150 | 100 % (0) | 100 % (0) |
| oopsk | 119 | 100 % (0) | 99 % (1) |
| sklambda | 112 | 100 % (0) | 77 % (14) |
| skitch | 87 | 100 % (0) | 100 % (0) |
| skript-yaml | 83 | 100 % (0) | 89 % (7) |
| skent | 78 | 100 % (0) | 100 % (0) |
| skript-worldguard | 77 | 94 % (1) | 100 % (0) |
| xiaojie-gui | 77 | 97 % (2) | 100 % (0) |
| skript-worldedit | 76 | 100 % (0) | 100 % (0) |
| repack | 75 | 97 % (1) | 100 % (0) |
| sky | 68 | 100 % (0) | 100 % (0) |
| skript-gui | 67 | 100 % (0) | 84 % (8) |
| classysk | 64 | 100 % (0) | 98 % (1) |
| skript-orm | 64 | 100 % (0) | 100 % (0) |
| skessentials | 61 | 100 % (0) | 100 % (0) |
| skgull | 57 | 100 % (0) | 100 % (0) |
| skcheese | 55 | 95 % (1) | 100 % (0) |
| skarclight | 49 | non mesuré | 100 % (0) |
| skript-translate | 45 | 100 % (0) | 100 % (0) |
| sknetwork | 43 | 100 % (0) | 100 % (0) |
| illusion | 30 | 100 % (0) | 100 % (0) |
| skcheez | 30 | 100 % (0) | 100 % (0) |
| skript-placeholders | 29 | 100 % (0) | 89 % (3) |
| fawesk | 27 | 33 % (2) | 100 % (0) |
| khoryl | 27 | 100 % (0) | 100 % (0) |
| jobssk | 25 | non mesuré | 100 % (0) |
| sklogs | 21 | 75 % (1) | 100 % (0) |
| skript-placeholders-fork | 21 | 100 % (0) | 100 % (0) |
| sknoise | 20 | 100 % (0) | 100 % (0) |
| websk | 18 | 100 % (0) | 100 % (0) |
| skript-simple-voice-chat | 17 | 100 % (0) | 100 % (0) |
| skript-gpt | 10 | 100 % (0) | 100 % (0) |
| pxmusic | 9 | 100 % (0) | 100 % (0) |
| skcord | 9 | 100 % (0) | non mesuré |
| skript-storage | 9 | 100 % (0) | 100 % (0) |
| animated-skript | 8 | non mesuré | 100 % (0) |
| skmaze | 8 | 100 % (0) | 100 % (0) |
| skript-scoreboards | 8 | 100 % (0) | non mesuré |
| skungee | 8 | 100 % (0) | 100 % (0) |
| skript-citizenmodern | 6 | 100 % (0) | 100 % (0) |
| skematic | 5 | 100 % (0) | 100 % (0) |
| tabsk | 4 | 100 % (0) | non mesuré |
| voskript | 4 | 100 % (0) | 100 % (0) |
| rotatesk | 1 | 100 % (0) | non mesuré |
| skore | 1 | 100 % (0) | non mesuré |
| skpackets | 1 | 100 % (0) | non mesuré |
| skvelo | 1 | 100 % (0) | non mesuré |

## Limites

- Le moteur a été corrigé en regardant une partie de ces mêmes scripts : sur d'autres scripts, le résultat peut
  être moins bon.
- Les 9 écarts de funnyskaddon viennent d'exemples mal écrits (`%""AC4U"" guild lives%`), que l'add-on accepte sans les
  comprendre. Celui que nous avons exécuté sur un vrai serveur plante. Le moteur continue de les refuser.
- Un nom que l'add-on fait déclarer (classe, modèle, champ) est cherché dans le seul script donné, comme les
  fonctions : s'il est déclaré dans un autre fichier, le moteur le signale à tort.
- Un même exemple donne souvent plusieurs scripts : ils ne sont pas indépendants, et un seul défaut peut compter
  plusieurs fois.
- 18 add-ons ont moins de 20 scripts : leur pourcentage ne dit presque rien. Au plus 200 scripts refusés sont comparés
  par add-on.
- Le moteur est en Skript 2.17.2, les serveurs des add-ons en 2.17.1 : une partie des écarts peut
  venir de là.
- Les exports mesurés sont ceux de cette extraction, au nouveau format (`parsing`). Tant qu'un add-on n'a pas été
  extrait de nouveau, le moteur fait moins bien avec l'ancien.

## Add-ons non mesurés

- **Aucun exemple à essayer dans leur export** (50) : coreprotectskaddon, dirtyleaderboards, ellipsisk, fancysk, floodgate-skript, fslinky, hexvg-datacomponents, libimporter, lucask, minecheat-skriptaddon, mythicskriptaddon-reborn, nosssssk, notesk, packeteventssk, permsk, reqn, schema-validator, settickrateaddon, sk-cheeseevts, skbee, skbridge, skbriggy, skelocity, skester, skgit, skgrpc, skjvm, skkaemok, skleaderboards, skmaps, sknbs, sknms, skommand, skprotobuf, skquery, skript-cuts, skript-db, skript-mandzukuo, skript-ncp, skript-reflect, skript-time, skript-traincarts, skript-variables, skript-worldedit-fawe-addon, skriptdisplays, skriptpdc, skspeak, skvote, skworldguard, viaskript.
- **Ancien Skript** (17), dont l'image ne vérifie pas les exemples : bungeesk, labysk, morkazsk, mythicskriptaddon, skacket, skanimation, skcoapi, skelegram, skemail, sklunar, skript-anvilgui, skript-maps, skript-towny, skriptmail, skriptsa, skriptwebapi, zulfbungee.
- **Extraction échouée** pendant cette mesure (8) : mysticplaceholders, nyskriptsa, priskm, skbettermodel, skgoat, skhttp, skrayfall, skript-luckperms.

## Refaire la mesure

Voir l'en-tête de [`extractor/test/reliability.py`](extractor/test/reliability.py).
