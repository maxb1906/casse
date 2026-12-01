# DEPLOIEMENT.md — Suite Casse

Guide de déploiement pour techniciens et administrateurs : intégrité, exécution d'exe non signés,
AppLocker / WDAC, antivirus, droits nécessaires, flux réseau et fichiers écrits.

---

## 1. Contenu de la livraison

```
casse-<version>-windows-amd64.zip   PC Intel/AMD (cas général)
casse-<version>-windows-arm64.zip   PC ARM (Surface Pro X/11, Snapdragon X…) : même contenu
SHA256SUMS                           empreintes des deux archives et de leur contenu

Contenu d'une archive (comme les suites Établi et Géomètre : la console à la racine, les outils dans outils\) :
casse.exe                 console : lanceur + bilan du poste en un clic
outils\
├── presse.exe            imprimantes, files, spouleur, scan-to, relevés
├── trame.exe             USB, ports COM, série RS-232, douchettes
├── mire.exe              écrans, EDID, résolution, HDR, mires
└── feuillet.exe          PDF et bureautique hors ligne
DEPLOIEMENT.md
LICENSE.txt               licence de la suite (GPL-3.0)
THIRD_PARTY_LICENSES.md   licences des composants tiers
SHA256SUMS                empreintes des fichiers de l'archive (chemins relatifs)
```

- **Portable** : aucune installation, aucun service, aucune clé de registre créée au lancement. Extraire l'archive
  de l'architecture voulue sur une clé USB ou un partage suffit.
- Chaque outil fonctionne **seul**. La console Casse lance les outils présents dans `outils\` à côté d'elle
  (ou, à défaut, posés directement à côté d'elle).
- **Feuillet** est un produit autonome : il peut être distribué seul (feuillet.exe + DEPLOIEMENT.md + LICENSE.txt + THIRD_PARTY_LICENSES.md).

### Prérequis

| Élément | Exigence |
|---|---|
| Système | Windows 10 (1809 ou plus récent) ou Windows 11, x64 ou ARM64. Windows Server 2019/2022/2025 pour Presse en mode serveur d'impression. |
| Interface graphique | **Microsoft Edge WebView2 Runtime** (présent d'office sur Windows 11 et sur Windows 10 à jour). S'il manque, l'outil l'indique et reste utilisable en **ligne de commande**. Installation hors ligne : « Evergreen Standalone Installer » de Microsoft. |
| Droits | Utilisateur standard pour toutes les lectures. Administrateur seulement pour certaines réparations (§6). |
| Réseau | Aucun accès Internet requis, jamais. Presse dialogue avec les imprimantes du réseau local (§7). |

---

## 2. Vérifier l'intégrité

Les exe ne sont **pas signés** (pas de certificat de signature de code). Leur intégrité se vérifie par empreinte SHA-256,
à comparer avec le fichier `SHA256SUMS` publié avec la version (obtenu par un canal de confiance : dépôt interne, ticket, e-mail signé).

PowerShell :

```powershell
Get-FileHash .\casse.exe, .\outils\*.exe -Algorithm SHA256 | Format-Table Hash, Path
# comparaison automatique avec le SHA256SUMS de l'archive (exécuté depuis le dossier extrait)
Get-Content .\SHA256SUMS | ForEach-Object {
  $h, $f = $_ -split '\s+\*?', 2
  $real = (Get-FileHash $f -Algorithm SHA256).Hash.ToLower()
  '{0}  {1}' -f ($(if ($real -eq $h) {'OK '} else {'ÉCHEC'})), $f
}
```

Invite de commandes : `certutil -hashfile feuillet.exe SHA256`.

Chaque outil affiche aussi sa propre empreinte : bouton **À propos** dans l'interface, ou `feuillet.exe --version`.

### Builds reproductibles

Les binaires sont construits sans cgo, avec `-trimpath`, `-buildvcs=false`, identifiant de build vide, date et version
injectées depuis le commit. Deux constructions du même commit produisent des fichiers **identiques octet pour octet** :

```sh
git checkout v1.0.0
make release          # Linux ou macOS, Go à jour ; aucune dépendance C
cat dist/SHA256SUMS   # doit être identique au SHA256SUMS publié
```

Aucun compresseur d'exécutable (UPX…) n'est utilisé : il dégrade la détection antivirus et la vérification par empreinte.

---

## 3. SmartScreen et « Mark of the Web »

Un exe non signé **téléchargé** (navigateur, Teams, Outlook) porte une marque de zone (flux NTFS `Zone.Identifier`).
Au premier lancement, SmartScreen peut afficher « Windows a protégé votre ordinateur ».

**Voie recommandée — retirer la marque après vérification de l'empreinte (§2) :**

```powershell
Get-ChildItem . -Recurse | Unblock-File   # depuis le dossier extrait
```

Si l'archive ZIP elle-même est marquée, Windows propage la marque à tout son contenu : débloquer le ZIP
(**Propriétés → Débloquer**, ou `Unblock-File .\casse-1.0.1-windows-amd64.zip`) **avant** de l'extraire.

**Voie ponctuelle :** dans la fenêtre SmartScreen, **Informations complémentaires → Exécuter quand même**
(possible seulement si la stratégie de l'organisation l'autorise).

Les exe copiés depuis une clé USB ou un partage SMB interne ne portent généralement pas de marque.

---

## 4. AppLocker et WDAC (App Control for Business)

Sans signature, la règle à utiliser est la **règle par hachage** (les règles par éditeur sont impossibles,
les règles par chemin sont déconseillées pour des outils portables).

### AppLocker

```powershell
# Génère une stratégie AppLocker « hachage » pour les cinq exe (à fusionner dans la GPO)
Get-AppLockerFileInformation -Path .\casse.exe, .\outils\*.exe |
  New-AppLockerPolicy -RuleType Hash -User Everyone -Xml |
  Out-File .\Casse-AppLocker.xml -Encoding utf8
# Test local avant déploiement
Test-AppLockerPolicy -XmlPolicy .\Casse-AppLocker.xml -Path .\outils\presse.exe -User Everyone
```

Puis, dans la GPO : **Configuration ordinateur → Stratégies → Paramètres Windows → Paramètres de sécurité →
Stratégies de contrôle de l'application → AppLocker → Règles de l'exécutable → Importer une stratégie**.

La console Casse affiche les empreintes de tous les outils (onglet Outils, ou `casse.exe tools --html rapport.html`).

### WDAC / App Control for Business

```powershell
New-CIPolicy -Level Hash -Fallback Hash -ScanPath . -UserPEs -FilePath .\Casse-WDAC.xml
# à fusionner dans la stratégie de base :
Merge-CIPolicy -PolicyPaths .\StrategieBase.xml, .\Casse-WDAC.xml -OutputFilePath .\StrategieFusionnee.xml
```

**Chaque nouvelle version a de nouvelles empreintes** : la stratégie doit être mise à jour à chaque mise à jour des outils.

---

## 5. Antivirus et EDR

- Les exe sont des binaires Go statiques non compressés ; ils n'injectent rien, n'installent rien, ne se lancent pas
  au démarrage. Certains moteurs signalent néanmoins par heuristique les exe Go non signés et peu répandus.
- En cas de faux positif : vérifier l'empreinte (§2), soumettre le fichier à l'éditeur de l'antivirus
  (Microsoft : *Submit a file for malware analysis*, catégorie « incorrectly detected »), puis créer une **exclusion
  par empreinte** (indicateur « Autoriser » par hachage dans Microsoft Defender for Endpoint) plutôt que par dossier.
- Comportements susceptibles d'être surveillés, tous déclenchés **uniquement** par une action explicite et confirmée :
  arrêt/démarrage du service Spouleur, copie de `%SystemRoot%\System32\spool\PRINTERS`, suppression de clés
  `ComDB` / de périphériques fantômes, création d'un point de restauration.
- Presse envoie des requêtes SNMP/IPP/TCP vers les adresses que vous lui indiquez (scan de plage limité à /20) :
  prévenir l'équipe sécurité si une sonde réseau est susceptible de lever une alerte IDS.

---

## 6. Droits nécessaires

Toute modification suit le même parcours : **simulation → récapitulatif → confirmation explicite → exécution →
journal horodaté**. Rien n'est modifié sans confirmation (`--yes` en ligne de commande, `--dry-run` pour simuler).

| Outil | Fonction | Utilisateur standard | Administrateur |
|---|---|---|---|
| Presse | Inventaire imprimantes, files, pilotes, ports ; sonde SNMP/IPP/9100/LPD ; découverte ; relevés de compteurs ; scan-to (tests SMB/SMTP) | ✔ | |
| Presse | Page de test (impression réelle, après aperçu) | ✔ | |
| Presse | Annuler un travail de **ses** documents | ✔ | |
| Presse | Purge du spouleur (avec sauvegarde), redémarrage du service, isolation des pilotes, journal PrintService, suppression de file / de port | | ✔ |
| Presse | Mode serveur d'impression distant (lecture) | ✔ (droits de lecture sur le serveur) | |
| Trame | Arbre USB, codes problème, ports COM, console série, boucle, autobaud, moniteur, testeur de douchette | ✔ | |
| Trame | Processus qui tient un port COM | partiel | ✔ (énumération complète des handles) |
| Trame | Nettoyage ComDB, suppression de périphériques fantômes, point de restauration | | ✔ |
| Mire | Écrans, EDID, résolution, HDR, mires, réinitialisations du pilote (journal système) | ✔ | |
| Feuillet | Toutes les fonctions | ✔ | jamais nécessaire |
| Casse | Lanceur, bilan du poste | ✔ (les vérifications réservées à l'administrateur sont signalées comme telles) | facultatif |

Exécuter en administrateur : clic droit → **Exécuter en tant qu'administrateur**, ou depuis une invite élevée.
L'en-tête de chaque outil indique « Sans droits administrateur » / « Administrateur ».

---

## 7. Flux réseau

| Outil | Flux sortants | Remarques |
|---|---|---|
| Presse | UDP 161 (SNMP v1/v2c/v3), TCP 9100 (RAW/PJL), TCP 631 (IPP/IPPS), TCP 515 (LPD), TCP 80/443 (page web de l'imprimante, test de présence), UDP 5353 (mDNS), UDP 3702 (WS-Discovery), TCP 445 (test scan-to SMB), TCP 25/465/587 (test scan-to SMTP), table ARP locale | Uniquement vers les cibles demandées ou le sous-réseau local. Aucun flux Internet. |
| Trame | aucun | |
| Mire | aucun | |
| **Feuillet** | **aucun** | Garantie vérifiée à chaque build : aucun paquet réseau (`net`, `net/http`, TLS, X.509 de la bibliothèque standard) dans l'arbre de dépendances (`make zeronet`, CI) ; table d'imports PE limitée à `kernel32.dll`. L'interface WebView2 charge une page injectée en mémoire, sans serveur. La vérification des signatures se fait hors ligne (révocation non vérifiée, affiché). |
| Casse | aucun par elle-même | Le bilan exécute la partie locale de Presse (files, ports configurés). |

---

## 8. Fichiers écrits sur le poste

| Emplacement | Contenu | Outil |
|---|---|---|
| `<outil>-data\journal\` (à côté de l'exe) | Journal horodaté de toutes les actions (simulées, refusées, exécutées), un fichier par jour | tous |
| `presse-data\sauvegardes\` | Sauvegarde du dossier spool avant purge, export de file/port avant suppression | Presse |
| `trame-data\sauvegardes\` | Export des clés ComDB / périphériques avant nettoyage | Trame |
| `<outil>-data\webview2\` | Cache du moteur d'affichage WebView2 (supprimable) | tous (GUI) |
| Dossier choisi par l'utilisateur | Rapports HTML/JSON, dossier d'intervention, fichiers produits par Feuillet | tous |

**Feuillet ne modifie ni n'écrase jamais un fichier** : chaque opération crée un nouveau fichier
(« rapport - fusion.pdf », puis « rapport - fusion (2).pdf »…), écrit en création exclusive ; une sortie égale à une
source est refusée. La copie d'un PDF protégé reste protégée par le même mot de passe.

Contrat v2 des suites : tout reste dans `<outil>-data\` à côté de l'exe (ou dans `--data`, variable `<OUTIL>_DATA`).
Repli sur `%LOCALAPPDATA%\<outil>-data\` **uniquement** si le support de l'exe est en lecture seule.
Les versions 1.x écrivaient dans `%LOCALAPPDATA%\Casse\` : ce dossier peut être supprimé.

Désinstallation : supprimer le dossier des exe (et ses dossiers `*-data`).

---

## 9. Ligne de commande, scripts et RMM

Chaque exe a un mode ligne de commande (sans fenêtre) :

```bat
outils\presse.exe local --html rapport.html --ticket -
outils\presse.exe probe 10.0.0.25 --json -
outils\trame.exe usb --json usb.json
outils\mire.exe screens --ticket -
outils\feuillet.exe merge a.pdf b.pdf -o c.pdf --yes
casse.exe bilan --out C:\Interventions --ticket -
```

Options communes : `--json FICHIER|-`, `--html FICHIER|-`, `--ticket FICHIER|-`, `--lang fr|nl|en`, `--yes`,
`--dry-run`, `--quiet`, `--version`, `--help`, `--data DOSSIER`, `--legacy-exit-codes`.

Interface machine (consoles Casse, Géomètre, Établi) : `<outil> suite info --json` et `<outil> suite run`
(contrat suite v2 du socle, `result.json` + événements NDJSON).

| Code de sortie | Signification |
|---|---|
| 0 | OK (aucun avertissement) |
| 1 | Avertissements |
| 2 | Problèmes détectés |
| 3 | Erreur d'exécution (l'analyse n'a pas pu aboutir) |
| 4 | Interrompu (délai, annulation) |
| 5 | Droits administrateur requis |
| 6 | Action refusée (confirmation non donnée) |
| 7 | Utilisation incorrecte (arguments) — **4 avant la v2.0.0** |
| 8 | Redémarrage requis |

**Changement incompatible (v2.0.0)** : « utilisation incorrecte » passe de 4 à 7 (codes uniques des suites Géomètre,
Casse et Établi). Pendant une version, `--legacy-exit-codes` rétablit l'ancienne correspondance (7 → 4).

Sans `--yes`, une action en écriture lancée sans terminal interactif est **refusée** (code 6) : un script ne modifie
jamais un poste par inadvertance.

Le rapport JSON détaillé suit un schéma versionné (`$schema`: `https://suites.local/schema/report-v1.json`) ; il se rend
en `result.json` v2, l'enveloppe commune aux suites Casse, Géomètre et Établi (`socle/CONTRACT.md`).

---

## 10. Signature de code (évolution)

La chaîne de build prévoit une étape de signature désactivée (`make release SIGN=1` échoue volontairement tant
qu'aucun certificat n'est configuré). Avec un certificat de signature de code, signer **après** la construction et
publier les empreintes des fichiers signés (la signature modifie les empreintes) ; les règles AppLocker/WDAC
pourront alors passer à des règles par éditeur.
