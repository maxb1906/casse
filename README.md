# Casse — suite « Impression, Périphériques & Bureautique de Terrain »

Trousse du technicien de terrain pour les imprimantes, scanners, périphériques USB/série, écrans et PDF.
Diagnostic factuel en quelques minutes et rapport prêt à coller dans le ticket. Licence GPL-3.0, interface
française, néerlandaise et anglaise, aucune télémétrie : hors ligne par défaut, aucune donnée ne quitte le poste
sauf ce que le technicien exporte.

| Outil | Rôle | Écrit sur le poste ? |
|---|---|---|
| **Casse** (`casse.exe`) | Console : lance les outils, bilan du poste en un clic (Presse, Trame, Mire), dossier d'intervention HTML + JSON, ticket | Non |
| **Presse** (`presse.exe`) | Imprimantes : interrogation SNMP/IPP/PJL, files, ports, spouleur, scan-to (SMB/SMTP), relevés de parc, page de test | Oui (réparations du spouleur) : simulation → confirmation |
| **Trame** (`trame.exe`) | USB (arbre, bande passante, alimentation, pilotes), ports COM, console série, détection du débit, douchettes | Oui (nettoyage des COM fantômes) : simulation → confirmation |
| **Mire** (`mire.exe`) | Écrans : EDID, configuration, réinitialisations du pilote graphique, mires de test | Non (lecture seule) |
| **Feuillet** (`feuillet.exe`) | PDF et bureautique hors ligne : assembler, protéger, compresser, caviarder, vérifier les signatures, PDF/A, OCR | Jamais d'écrasement : chaque sortie est un nouveau fichier |

Chaque outil est **un exe portable autonome** : sans argument il ouvre son interface graphique, avec une
commande il fonctionne en ligne de commande (scripts, RMM). Feuillet peut être diffusé seul et ne contient
aucune pile réseau (contrôlé en CI).

Disposition livrée (comme Établi et Géomètre) : la console à la racine, les outils dans `outils\` :

```
casse.exe
outils\  presse.exe  trame.exe  mire.exe  feuillet.exe
DEPLOIEMENT.md  LICENSE.txt  THIRD_PARTY_LICENSES.md  SHA256SUMS
```

Téléchargement : [Releases](https://github.com/maxb1906/casse/releases), une archive par architecture
(`windows-amd64`, `windows-arm64`). Les exe ne sont pas signés : vérifier l'empreinte puis lire
[docs/DEPLOIEMENT.md](docs/DEPLOIEMENT.md) (SmartScreen, `Unblock-File`, AppLocker/WDAC par hachage).

## Démarrage rapide

```bat
REM Interface graphique de la console
casse.exe

REM Bilan du poste en une commande (dossier d'intervention + ticket)
casse.exe bilan --out C:\Interventions --ticket -

cd outils
presse.exe probe 10.0.0.25 --html rapport.html --ticket -
presse.exe local --json -
trame.exe usb --json usb.json
mire.exe screens --ticket -
feuillet.exe merge a.pdf b.pdf -o c.pdf --yes
```

`<outil>.exe --help` liste les commandes.

## Contrat commun

```
<outil>.exe <commande> [--json FICHIER|-] [--html FICHIER|-] [--ticket FICHIER|-] [--lang fr|nl|en] [--yes] [--dry-run] [--quiet]
```

| Code | Sens |
|---|---|
| 0 | OK |
| 1 | Avertissements |
| 2 | Problèmes |
| 3 | Erreur d'exécution |
| 4 | Erreur d'utilisation |
| 5 | Droits insuffisants |
| 6 | Action refusée par l'utilisateur |

Rapport JSON au schéma versionné partagé ([pkg/report/schema](pkg/report/schema)), rapport HTML autonome,
résumé ticket de 5 à 10 lignes.

## Garde-fou d'écriture

Lecture seule par défaut. Toute écriture suit le même cycle (`pkg/safety`) : **simulation** →
**récapitulatif** → **confirmation** (`--yes` ou bouton) → **journal** horodaté.

## Compiler

Prérequis : Go (version de `go.mod`), `make`. Aucun cgo ni npm : compilation croisée depuis Linux ou macOS.

```sh
make deps          # golangci-lint, Wails CLI
make test          # tests unitaires et bancs (SNMP, IPP, 9100, LPD, corpus EDID et PDF)
make lint vet
make windows       # dist/windows-{amd64,arm64}/casse.exe + outils/*.exe
make release       # contrôles (zéro réseau, licences) + archives reproductibles et SHA256SUMS
```

## Arborescence

```
console/ presse/ trame/ mire/ feuillet/   un dossier par outil (cmd/<outil>/main.go, internal/, frontend/, locales)
pkg/                                      code commun (app, report, safety, i18n, uikit, winapi, eventlog, discovery…)
internal/alltools/                        tests transversaux des cinq exe
third_party/webview2/                     fork allégé de go-webview2 (MIT) pour Feuillet sans réseau
tools/                                    outils de build et de contrôle (winres, zeronet, licensecheck, pack…)
docs/                                     avancement, décisions, recette, déploiement, cadrage
```

## Documentation

- [docs/DEPLOIEMENT.md](docs/DEPLOIEMENT.md) — déploiement sans signature, intégrité, AppLocker/WDAC
- [docs/RECETTE.md](docs/RECETTE.md) — vérifications manuelles sur VM Windows 10/11
- [docs/DECISIONS.md](docs/DECISIONS.md) — décisions prises pendant le développement
- [docs/AVANCEMENT.md](docs/AVANCEMENT.md) — état du projet
- [docs/cadrage/](docs/cadrage/) — cadrage de la suite

## Licence

[GPL-3.0](LICENSE). Composants tiers : [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
