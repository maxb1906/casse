# Casse

**Suite de dépannage — impression, périphériques, écrans, connectivité, trafic, matériel, lenteurs.**

**Français** · [English](README.en.md) · [Nederlands](README.nl.md)

Casse répond à « **pourquoi ça ne marche pas ?** » : un symptôme, devant l'utilisateur, sur le poste. La console
`casse.exe` lance un **bilan en un clic** et produit un dossier d'intervention avec un **résumé ticket** prêt à
coller ; les petites réparations passent par un garde-fou (simulation → confirmation → journal). Licence GPL-3.0,
interface française, néerlandaise et anglaise, aucune télémétrie.

> **Réorganisation des suites (décembre 2026)** : Jalon, Tamis et Rodage (de Géomètre) et Loupe (d'Établi) rejoignent
> Casse ; Feuillet devient un [produit autonome](https://github.com/maxb1906/feuillet). La console est l'**édition
> Dépannage** du moteur commun aux trois suites ([`socle/console`](https://github.com/maxb1906/socle)) ; les suites
> sœurs sont [Géomètre](https://github.com/maxb1906/geometre) (audit) et [Établi](https://github.com/maxb1906/etabli)
> (intervention).

| Outil | Rôle | Dépôt | Écrit sur le poste ? |
|---|---|---|---|
| **Casse** (`casse.exe`) | Console : bilans en un clic, suivi en direct, dossier d'intervention (synthèse, ticket, rapports), outils, Feuillet hors bilan | ce dépôt | Non |
| **Presse** (`presse.exe`) | Imprimantes : SNMP/IPP/PJL, files, ports, spouleur, scan-to, relevés de parc, page de test | ce dépôt | Oui (réparations du spouleur), sous garde-fou |
| **Trame** (`trame.exe`) | USB, ports COM, console série, détection du débit, douchettes | ce dépôt | Oui (COM fantômes), sous garde-fou |
| **Mire** (`mire.exe`) | Écrans : EDID, configuration, réinitialisations du pilote graphique, mires de test | ce dépôt | Non |
| **Loupe** | Lenteurs au démarrage et à l'ouverture de session, écrans bleus, consommation, énergie | [loupe](https://github.com/maxb1906/loupe) | Non |
| **Jalon** | Connectivité couche par couche (DNS, TCP, TLS, HTTP, proxy…) | [jalon](https://github.com/maxb1906/jalon) | Non |
| **Tamis** | Trafic réseau : métadonnées utiles au diagnostic et à la sécurité | [tamis](https://github.com/maxb1906/tamis) | Non |
| **Rodage** | Matériel : inventaire, santé, tests de charge et de stabilité | [rodage](https://github.com/maxb1906/rodage) | Non (tests de charge confirmés) |

## Bilans de la console

| Bilan | Outils (ordre) |
|---|---|
| **Bilan poste de travail** | Presse → Trame → Mire |
| **Poste lent / instable** | Loupe → Rodage (inventaire, sans charge) |
| **Réseau / « Internet ne marche pas »** | Jalon (passerelle, DNS, sites métier) → Tamis (capture 5 min) |
| **Impression** | Presse complet (+ balayage d'une plage : `--param presse.plage=10.0.0.0/24`) |
| **Matériel / stabilité** | Rodage inventaire + test de charge (local, confirmation explicite) |

Diagnostic **local** par défaut : la console refuse une cible distante, sauf profil qui l'autorise.
Les outils d'une autre suite présents dans `outils\` sont utilisables (bundle `suite-complete`).

## Démarrage

Téléchargez `casse-suite_<version>_windows_amd64.zip` (ou `arm64`), vérifiez-le avec `SHA256SUMS`, décompressez :

```
Casse\
  casse.exe
  outils\manifest.json   outils\amd64\*.exe   outils\arm64\*.exe
  casse-data\            (créé à l'usage : configuration, profils, dossiers d'intervention, journal)
```

Double-cliquez sur `casse.exe` (la fenêtre s'ouvre, la console noire disparaît). En ligne de commande :

```bat
casse run --profile bilan-poste-travail --target local
casse profiles          casse tools --verify          casse dossiers          casse launch feuillet
outils\amd64\presse.exe probe 10.0.0.25 --html rapport.html --ticket -
```

Les exe ne sont pas signés : lire [docs/DEPLOIEMENT.md](docs/DEPLOIEMENT.md) (SmartScreen, `Unblock-File`, AppLocker/WDAC par hachage).

## Contrat commun (socle v2)

Chaque outil : interface graphique sans argument, CLI avec une commande, `suite info --json` / `suite run` pour les
consoles ([CONTRACT.md](https://github.com/maxb1906/socle/blob/main/CONTRACT.md)), `result.json` v2, rapport HTML autonome,
résumé ticket de 5 à 10 lignes.

| Code | Sens |
|---|---|
| 0 | OK |
| 1 | Avertissements |
| 2 | Problèmes |
| 3 | Erreur d'exécution |
| 4 | Interrompu |
| 5 | Droits insuffisants |
| 6 | Action refusée (confirmation) |
| 7 | Mauvaise utilisation — **4 avant la 2.0** (`--legacy-exit-codes` rétablit l'ancien code) |
| 8 | Redémarrage requis |

Voir [docs/NOTES_VERSION_2.0.0.md](docs/NOTES_VERSION_2.0.0.md).

## Compiler

Prérequis : Go (version de `go.mod`), `make`. Aucun cgo ni npm (la fenêtre de la console est dans le socle).

```sh
make test lint vet
make windows       # dist/windows-{amd64,arm64}/casse.exe + outils/{presse,trame,mire}.exe
make release       # contrôles (licences) + archives reproductibles et SHA256SUMS
```

Le bundle de la suite (avec Loupe, Jalon, Tamis, Rodage et Feuillet) se construit avec l'outil `bundle` du socle.

## Arborescence

```
console/                 édition Dépannage (catalogue, profils/*.yaml, cmd/casse) du moteur socle/console
presse/ trame/ mire/     un dossier par outil (cmd/<outil>/main.go, internal/, frontend/, locales)
internal/alltools/       tests transversaux
tools/                   build et contrôles (winres, licensecheck, pack, pecheck…)
docs/                    avancement, décisions, recette, déploiement, cadrage
```

Code commun : module [`github.com/maxb1906/socle/v2`](https://github.com/maxb1906/socle).

## Documentation

- [docs/DEPLOIEMENT.md](docs/DEPLOIEMENT.md) — déploiement sans signature, intégrité, AppLocker/WDAC
- [docs/RECETTE.md](docs/RECETTE.md) — vérifications manuelles sur VM Windows 10/11
- [docs/DECISIONS.md](docs/DECISIONS.md) · [docs/AVANCEMENT.md](docs/AVANCEMENT.md) · [docs/cadrage/](docs/cadrage/) (historique)

## Licence

[GPL-3.0](LICENSE). Composants tiers : [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
