---
projet: Casse — Suite « Impression, Périphériques & Bureautique de Terrain »
statut: cadrage validé
date: 2026-12-01
outils: [Presse, Trame, Mire, Feuillet]
stack: Go + Wails, exe portables Windows
dev: /home/ubuntu/projets/suite casse (devbox Oracle, Claude Code en tmux)
liens: [[Géomètre]], [[Établi]]
---

# Casse — Suite « Impression, Périphériques & Bureautique de Terrain »

## 0. Décisions validées (01/12/2026)

| # | Sujet | Décision |
|---|---|---|
| 1 | Nom de la suite | **Casse** |
| 2 | Trameur | renommé **Mire** |
| 3 | Périmètre | **catalogue complet dès la v1** (toutes les fonctions de ce document, y compris celles autrefois marquées v2) |
| 4 | Feuillet | **produit autonome** (exe et page de diffusion propres) **et disponible dans la console Casse** |
| 5 | Signature de code | **pas de signature pour l'instant** → voir §4 « Diffusion sans signature » |
| 6 | Monorepo commun Géomètre / Établi / Casse | **OK** |
| 7 | Emplacement de dev | `/home/ubuntu/projets/suite casse` |

## 1. Vision

Les imprimantes, scanners, périphériques USB/série et écrans font partie des premières sources d'appels au support en PME, à l'hôpital et dans l'administration. Les outils actuels sont soit **propriétaires et liés à un constructeur** (HP Web Jetadmin, Kyocera Net Viewer, Xerox CentreWare…), soit **lourds et serveur** (PaperCut, solutions MPS), soit **dispersés et sans rapport exploitable** (USBTreeView, Monitor Asset Manager, CRU, PuTTY, PDF24, sites web de fusion de PDF).

La suite propose **quatre exe portables, hors-ligne par défaut, multi-constructeurs**, qui donnent au technicien de terrain un diagnostic factuel en quelques minutes et un rapport prêt à coller dans un ticket.

### Public cible
- Technicien Helpdesk / support de proximité (N1–N2) en PME, hôpital, administration communale/régionale.
- Gestionnaire de parc d'impression (sans solution MPS).
- Personnel administratif/soignant pour Feuillet (seul outil « utilisateur final » de la suite).

### Principes (repris de Géomètre et Établi)
1. **Exe portable unique** par outil, sans installation, Windows 10/11 x64 (ARM64 en option) ; Windows Server 2016+ pour Presse (serveurs d'impression).
2. **Lecture seule par défaut.** Toute action en écriture suit : **simulation → récapitulatif → confirmation explicite → journal**.
3. **Aucune donnée ne sort de la machine.** Feuillet : *zéro réseau garanti* (voir §7).
4. **Contrat commun** : rapport JSON au schéma partagé + rendu HTML + résumé « ticket » copiable, mode CLI headless, codes de sortie normalisés → consommables par Géomètre et Établi.
5. **Fonctionne sans droits admin** autant que possible ; chaque fonction qui exige l'élévation est signalée dans l'UI.
6. **Interface FR / NL / EN** dès la v1 (marché belge).

---

## 2. Nommage — points à trancher

### ⚠️ Collision Trame / Trameur
Deux outils de la même suite avec des noms quasi identiques vont créer des confusions (dans la console, à l'oral au téléphone, dans les tickets). **Proposition : renommer Trameur en `Mire`** — la *mire* est l'image de test utilisée pour régler les écrans, ce qui colle exactement à l'outil (et l'outil affichera justement des mires de test, §5.4).

Autres options : `Pixel`, `Dalle`, `Focale`.

### Nom de la suite (vocabulaire de l'imprimerie, cohérent avec Presse/Feuillet/Trame)
| Nom | Sens | Avis |
|---|---|---|
| **Casse** | la casse typographique : la boîte à compartiments qui range les caractères du typographe | Recommandé : c'est littéralement une boîte à outils d'imprimeur, court, prononçable FR/NL |
| Marbre | table de l'imprimeur où l'on assemble les formes | Joli, moins parlant |
| Comptoir | lieu du service au public | Évoque le support, moins l'impression |
| Pupitre | poste de travail | Générique |

---

## 3. Positionnement dans l'écosystème

| Suite | Rôle | Recouvrements avec Casse |
|---|---|---|
| **Géomètre** (Arpent, Aplomb, Jalon, Rodage, Cadastre, Relevé, Scellé, Tamis, Trousseau) | Audit infra/sécurité | Arpent découvre déjà les hôtes réseau → **module de découverte partagé** avec Presse. Relevé inventorie pilotes/logiciels → réutiliser pour pilotes d'impression. |
| **Établi** (Baluchon, Loupe, Équerre, Purge) | Poste utilisateur, migration | Loupe analyse BSOD/événements → **module événements partagé** avec Mire (TDR). Baluchon pourrait capturer files d'impression et imprimante par défaut via Presse. Équerre pourrait appeler Trame/Mire comme contrôles avant remise. |

**Décision proposée :** suite séparée avec sa propre console (comme Établi), mais **mêmes modules Go internes** (`discovery`, `eventlog`, `report`, `ui-kit`) dans un monorepo commun aux trois suites.

---

## 4. Architecture commune

```
suites/                       # monorepo
├── shared/
│   ├── report/               # schéma JSON, rendu HTML, résumé ticket
│   ├── eventlog/             # lecture EVTX / journaux (partagé Loupe, Mire, Presse)
│   ├── discovery/            # ping sweep, ARP, mDNS, WSD, SNMP (partagé Arpent, Presse)
│   ├── winapi/               # SetupAPI, CfgMgr32, DisplayConfig, Spooler via x/sys/windows
│   ├── safety/               # framework simulation → confirmation → journal
│   ├── i18n/                 # FR / NL / EN
│   └── ui-kit/               # composants Wails communs (thème, tableaux, export)
├── casse/
│   ├── console/
│   ├── presse/
│   ├── trame/
│   ├── mire/
│   └── feuillet/
├── geometre/ ...
└── etabli/ ...
```

- **Go pur, sans cgo** autant que possible → compilation croisée Linux ARM (devbox Oracle) → Windows amd64/arm64. Appels Windows via `golang.org/x/sys/windows` + syscalls.
- **Wails v2** (WebView2, présent sur Win10/11 à jour ; prévoir un message clair s'il manque, fréquent sur des postes hospitaliers figés).
- **Bases embarquées** (VID/PID, OUI constructeurs, MIB) compressées dans le binaire, versionnées, avec date de la base affichée dans le rapport.
- **Tests sur la devbox** impossibles pour les API Windows → prévoir une **VM Windows** (Proxmox du homelab) + runner CI Windows (GitHub Actions `windows-latest`) pour les tests d'intégration.

### Contraintes des environnements cibles (hôpital/administration)
- **AppLocker / WDAC / SmartScreen** bloquent souvent les exe non signés. **Décision : pas de signature pour l'instant.** Mesures compensatoires :
  - publication des **empreintes SHA-256** de chaque exe (fichier `SHA256SUMS` + affichage dans « À propos ») pour qu'un service IT puisse **autoriser l'exe par hachage** dans AppLocker/WDAC ;
  - builds **reproductibles** (`-trimpath`, version et date injectées) ;
  - documentation `DEPLOIEMENT.md` : débloquer SmartScreen (« Informations complémentaires → Exécuter quand même »), `Unblock-File`, règle AppLocker par hachage, faux positifs antivirus (soumission aux éditeurs) ;
  - pas d'UPX ni de packer (aggrave les faux positifs) ;
  - architecture prête pour signer plus tard (étape de signature optionnelle dans le Makefile, désactivée).
- **Antivirus/EDR** : un balayage SNMP ou un envoi brut sur le port 9100 peut déclencher une alerte → débit limité, plages explicites, mode « discret », documentation pour les équipes sécurité.
- **Postes sans droits admin** : matrice des fonctions par niveau de droits dans chaque outil.

---

## 5. Les quatre outils

### 5.1 Presse — Diagnostic d'impression et d'imprimantes réseau

**Problème traité :** « l'imprimante n'imprime pas », « toner vide alors qu'il vient d'être changé », « le travail reste bloqué », « ça marche pour mon collègue », « le scan vers dossier ne marche plus ».

#### Découverte
- File d'impression locale → port → IP (API Spooler / `Win32_Printer`, `Win32_TCPIPPrinterPort`) : **on part de ce que l'utilisateur voit**.
- Balayage de sous-réseau : SNMP (v1/v2c/v3), mDNS/DNS-SD (`_ipp._tcp`, `_ipps._tcp`, `_pdl-datastream._tcp`, `_printer._tcp`), WS-Discovery, ports 9100/631/515.
- Identification constructeur/modèle/numéro de série (SNMP `sysDescr`, `prtGeneralSerialNumber`, PJL `INFO ID`, IPP `printer-make-and-model`).

#### Interrogation de l'état réel
| Source | Données |
|---|---|
| **Printer-MIB (RFC 3805)** | `prtMarkerSuppliesTable` (niveaux et capacités des consommables, tambours, bacs de récupération, kits de maintenance), `prtMarkerLifeCount` (compteur total), `prtAlertTable` (**historique des alertes, dont bourrages et erreurs cachées**), état des bacs papier |
| **Host-Resources-MIB** | `hrPrinterStatus`, `hrPrinterDetectedErrorState` (bitmask : papier bas, bourrage, porte ouverte, toner vide, hors ligne, maintenance requise…) |
| **MIB privées constructeurs** (HP, Ricoh, Kyocera, Brother, Canon, Xerox, Lexmark, Konica Minolta, Sharp, Epson) | compteurs couleur/mono/scan/copie, détection consommable non d'origine, codes de service |
| **IPP / IPP Everywhere** | `printer-state`, `printer-state-reasons`, `marker-levels`, `printer-supply`, formats acceptés, files de travaux |
| **PJL sur 9100** | `INFO STATUS`, `INFO PAGECOUNT`, `INFO CONFIG`, `USTATUS` |

**Piège à gérer :** les valeurs spéciales SNMP (`-1` autre, `-2` inconnu, `-3` « il en reste un peu ») — à afficher honnêtement plutôt qu'en faux pourcentage. Croiser SNMP et IPP quand les deux répondent, et signaler les incohérences.

#### Test d'impression sans pilote
- Envoi d'une **page de diagnostic brute** générée par Presse en PCL 5, PCL 6/XL, PostScript ou texte brut, via 9100, IPP ou LPD.
- La page contient : nom du poste, IP source, horodatage, langage utilisé, motif de test → permet de distinguer **problème de pilote/poste** vs **problème d'imprimante/réseau**.
- Toujours **confirmation explicite avant impression** (papier, page facturée sur les contrats MPS).

#### Spouleur local (et serveur d'impression)
- Diagnostic : état de `spoolsv`, travaux bloqués, fichiers orphelins dans `spool\PRINTERS`, processeurs d'impression et moniteurs de ports **tiers** (cause classique de plantage du spouleur), isolation des pilotes, pilotes en double/obsolètes, files en double, **ports WSD** (instables → recommander TCP/IP standard), ports orphelins.
- Journal `Microsoft-Windows-PrintService/Operational` (désactivé par défaut → proposer de l'activer) et `Admin`.
- Audit en lecture des stratégies **Point and Print / PrintNightmare** (`RestrictDriverInstallationToAdministrators`, etc.) — utile pour comprendre pourquoi l'installation de pilote échoue.
- **Réparation (avec confirmation)** : arrêt du service → sauvegarde puis purge de la file → redémarrage → test ; suppression d'une file / d'un port orphelin ; redémarrage de l'isolation des pilotes.
- Mode serveur d'impression : vue de toutes les files, pilotes et ports du serveur, et repérage des files dont l'IP ne répond plus.

#### Ajouts utiles
- **Scan vers dossier / courriel** (source d'appels n°2 des MFP) : vérifier qu'un partage SMB est joignable, ses permissions et sa version minimale de SMB — beaucoup de vieux multifonctions exigent **SMBv1**, désactivé par Windows → explication claire dans le rapport. Pour le courriel : test de joignabilité SMTP/port/TLS vers le relais configuré.
- **Sécurité (lecture seule, sans force brute)** : communauté SNMP `public`/`private` par défaut, SNMPv1 actif, interface web en HTTP, firmware ancien → constats dans le rapport (pont vers Aplomb/Géomètre).
- **Vue parc** : export CSV des compteurs et niveaux → relevés de compteurs mensuels sans solution MPS (forte valeur pour les petites structures).

### 5.2 Trame — Inspecteur de bus USB, série et périphériques locaux

**Problème traité :** « périphérique inconnu », « le dock se déconnecte », « la douchette scanne n'importe quoi », « la balance ne communique plus », « COM port déjà utilisé ».

#### Cartographie
- Arborescence complète contrôleur → hub racine → hubs → ports → périphériques (CfgMgr32 + `IOCTL_USB_GET_NODE_CONNECTION_INFORMATION_EX/_V2`, `IOCTL_USB_GET_HUB_INFORMATION_EX`).
- Résolution **VID/PID** via base embarquée (`usb.ids` de linux-usb.org — licence à vérifier, double GPL/BSD annoncée) + classes USB + nom de pilote chargé.
- Codes problème du Gestionnaire de périphériques (10, 28, 43, 45…) avec explication en clair et piste de résolution.
- **Périphériques fantômes** (non présents) et réservations de ports COM (`ComDB`) : le fameux « COM37 » → nettoyage **avec confirmation**.

#### Diagnostics
- **Chute de bande passante** : comparer la vitesse négociée et la vitesse supportée par le périphérique et par le port (`SupportedUsbProtocols`) → « disque USB 3 branché en USB 2 », « câble ou hub limitant ».
- **Alimentation** : `bMaxPower` demandé vs budget du hub (hub non alimenté = 100 mA/port), événements de surintensité (journaux `USBHUB3`, `Kernel-PnP`).
- **USB-C / docks** : contrat Power Delivery via UCSI lorsque la plateforme l'expose (*au mieux* — à présenter comme tel), identification du dock (Thunderbolt, DisplayLink, chipset), firmware du dock.
- **Suspension sélective USB** du plan d'alimentation (cause fréquente de déconnexions).
- **Moniteur temps réel** : journal horodaté des branchements/débranchements → coince les déconnexions intermittentes.
- Puces série connues : FTDI, Prolific (**clones PL2303 refusés par le pilote récent, code 10** : cas classique), CH340, CP210x → diagnostic et version de pilote recommandée.

#### Console série RS-232
- Paramètres complets (baud, bits, parité, stop, contrôle de flux), vue ASCII/HEX horodatée, enregistrement de session.
- État des lignes de contrôle DTR/RTS/CTS/DSR/DCD/RI en direct.
- **Test de boucle** (bouchon TX↔RX) et **détection automatique du débit**.
- Profils prédéfinis : balances (Mettler Toledo SICS, protocoles courants), lecteurs code-barres série, terminaux de paiement (lecture seule), automates simples.
- Détection « port déjà ouvert par quel processus » (exige admin — v2).

#### Ajout fort pour le terrain belge : testeur de douchette « clavier » (HID)
Les lecteurs code-barres en émulation clavier configurés en **QWERTY sur poste AZERTY (BE/FR)** produisent des caractères erronés : un problème quotidien en pharmacie, à l'accueil hospitalier et en logistique. Trame affiche une zone de scan, compare les caractères reçus à un code-barres de référence affiché à l'écran, **détecte la disposition clavier incohérente** et indique le code de configuration à scanner.

### 5.3 Mire (ex-Trameur) — Audit d'écrans, d'affichage et de profils graphiques

**Problème traité :** « l'écran est flou », « il ne monte pas en 144 Hz », « les fenêtres changent de taille d'un écran à l'autre », « l'écran devient noir quelques secondes ».

#### Capacités réelles des moniteurs
- **EDID** lu dans le registre (`Enum\DISPLAY\…\Device Parameters\EDID`) et via WMI (`WmiMonitorID`, `WmiMonitorDescriptorMethods`), décodé : EDID 1.3/1.4, extension **CTA-861** et **DisplayID** → résolution native, fréquences, timings détaillés, métadonnées **HDR** statiques, gamut, profondeur de couleur, **fabricant, modèle, n° de série, semaine/année de fabrication** (valeur d'inventaire).
- **HDCP** : *n'est pas dans l'EDID*. À traiter via l'API Output Protection Manager (v2) — à annoncer honnêtement.
- Détection des EDID corrompus ou génériques (adaptateurs, KVM, prolongateurs).

#### Configuration actuelle vs possible
- `QueryDisplayConfig` / DXGI : résolution, fréquence, type de connecteur (HDMI, DP, interne, DisplayLink), profondeur de bits, espace colorimétrique, état HDR, DPI et mise à l'échelle par écran.
- Constats automatiques :
  - résolution non native → flou ;
  - fréquence inférieure au maximum de l'écran → **câble, adaptateur HDMI 1.4 ou port de dock limitant** ;
  - DPI mixtes entre écrans → applications floues (repérage des applications non « Per-Monitor DPI aware » lancées) ;
  - écran sur pilote générique / Microsoft Basic Display Adapter ;
  - écrans passant par **DisplayLink** (compression, limites, pilote) — lien avec Trame pour les docks.

#### Stabilité graphique
- Réinitialisations de pilote (**TDR**) : événement Display 4101, `LiveKernelEvent` 141/117 et rapports dans `LiveKernelReports`, corrélés à la version et à la date du pilote (module `eventlog` partagé avec Loupe).

#### Mires de test (d'où le nom)
Plein écran sur l'écran choisi : pixels morts/bloqués, uniformité, dégradés (banding), netteté/mise à l'échelle, grille de géométrie, test de fréquence (« frame skipping »).

### 5.4 Feuillet — Boîte à outils PDF et bureautique hors-ligne

**Problème traité :** des documents sensibles (dossiers patients, pièces d'identité, documents RH) envoyés sur des sites web de fusion/compression de PDF : **fuite RGPD**.

#### Promesse centrale : zéro réseau
- Binaire **sans aucune pile réseau** utilisée (vérification en CI : aucun import `net/http` ni `net` dans l'arbre de dépendances du binaire Feuillet ; règle de pare-feu facultative). Badge « hors-ligne » visible.
- Ne jamais écraser un original : sortie toujours dans un nouveau fichier.

#### Fonctions
| Domaine | v1 | v2 |
|---|---|---|
| PDF | fusion, découpe, extraction/réordonnancement/rotation de pages, images → PDF (scans), chiffrement/déchiffrement (mot de passe connu), filigrane | OCR (Tesseract en module facultatif), PDF/A, **caviardage réel** (suppression du texte, pas un rectangle noir) |
| Texte | extraction de texte | recherche dans un lot |
| Métadonnées | lecture **et nettoyage** : Info/XMP PDF, **EXIF/GPS** des images, propriétés Office (`docProps`, auteurs, commentaires, révisions, feuilles masquées) | rapport « avant envoi » sur un dossier entier |
| Images | compression, redimensionnement, conversion, sous-échantillonnage des images dans un PDF | |
| Signatures | vérification d'intégrité CMS/PAdES, chaîne de certificats, horodatage | validation selon la **liste de confiance eIDAS**, statut qualifié |

#### Angle belge : signatures **eID**
Racines belges embarquées (Belgium Root CA, Citizen CA) → vérifier qu'un PDF signé avec une carte d'identité belge est intact et que la chaîne est valide. **Hors-ligne, la révocation (OCSP/CRL) ne peut pas être contrôlée** : le rapport doit le dire clairement (« signature intègre, chaîne valide, révocation non vérifiée »), sans jamais afficher « valide » tout court.

#### Bibliothèques (licences à surveiller : produit potentiellement commercial)
- **pdfcpu** (Apache 2.0) : fusion, découpe, rotation, chiffrement, filigrane, validation, métadonnées.
- **go-pdfium** en mode WebAssembly (MIT, PDFium sous licence BSD/Apache) : rendu et extraction de texte **sans cgo**. À valider (taille du binaire, performances).
- ⚠️ **Éviter MuPDF** (AGPL) et Ghostscript (AGPL) sauf licence commerciale.
- Bases de racines eID et EU LOTL embarquées avec date de mise à jour.

#### Glisser-déposer, traitement par lot, CLI (`feuillet merge a.pdf b.pdf -o c.pdf`).

---

## 6. Console de la suite

- Lanceur des quatre outils + **bilan « poste de travail » en un clic** : files d'impression et imprimantes associées (Presse), arbre USB et problèmes (Trame), écrans et constats (Mire) → dossier d'intervention unique (HTML + JSON).
- **Résumé ticket** : 5 à 10 lignes factuelles copiables dans GLPI, ServiceNow, TOPdesk, etc.
- **Feuillet** : produit autonome (exe seul, sans dépendance à la console, sa propre page et son propre numéro de version) **et** lançable depuis la console Casse (section « Bureautique », hors bilan de diagnostic).
- Exécution distante : **hors v1** (contrairement à Géomètre), le diagnostic périphérique étant par nature local ; Presse peut toutefois interroger les imprimantes de tout le réseau depuis un seul poste.

---

## 7. Sécurité et garde-fous

| Action | Garde-fou |
|---|---|
| Impression d'une page de test | aperçu du contenu + confirmation |
| Purge du spouleur | simulation (liste des travaux qui seront perdus) + sauvegarde + confirmation |
| Suppression de file/port/pilote | export préalable de la configuration (restaurable) |
| Nettoyage ComDB / périphériques fantômes | liste exacte + point de restauration proposé |
| Balayage SNMP/réseau | plage explicite, débit limité, aucune tentative d'identifiants autres que les communautés configurées |
| Nettoyage des métadonnées | nouveau fichier, original intact |
| Toutes | journal d'actions horodaté inclus dans le rapport |

---

## 8. Ordre de construction (catalogue complet en v1)

Les colonnes « v2 » des sections précédentes **font partie de la v1** : OCR (Tesseract en module facultatif téléchargé séparément, Feuillet restant sans réseau), PDF/A, caviardage réel, validation eIDAS (liste de confiance embarquée, révocation signalée comme non vérifiable hors ligne), HDCP via Output Protection Manager, « processus qui tient le port COM », rapport « avant envoi » sur un dossier.

| Phase | Contenu | Critère de fin |
|---|---|---|
| 0 | Monorepo, `shared/` (report, safety, i18n, ui-kit, eventlog, winapi, discovery), Makefile de compilation croisée, CI | un exe Wails « hello » se construit pour Windows depuis la devbox |
| 1 | **Presse** complet | tests sur snmpsim + ippeveprinter + écouteur 9100 |
| 2 | **Trame** complet | tests sur com0com + arbre USB simulé |
| 3 | **Mire** complet | tests sur corpus EDID |
| 4 | **Feuillet** complet (exe autonome) | tests sur corpus PDF, contrôle « zéro réseau » en CI |
| 5 | **Console Casse** + bilan en un clic + résumé ticket | dossier d'intervention généré sur une VM Windows |
| 6 | Durcissement : i18n complète FR/NL/EN, `DEPLOIEMENT.md`, `SHA256SUMS`, builds de release | release v1.0.0 |

### Banc de test sans parc matériel complet
- **snmpsim** (enregistrements SNMP d'imprimantes réelles) pour simuler plusieurs constructeurs.
- **ippeveprinter** (CUPS) pour l'IPP.
- Écouteur TCP 9100 local qui capture et valide les flux PCL/PS.
- **com0com** (paires de ports COM virtuels) pour la console série.
- Corpus d'EDID réels (bases publiques) pour le décodeur.
- Corpus PDF (signés eID, chiffrés, corrompus, PDF/A) pour Feuillet.
- Au moins 2–3 imprimantes réelles de marques différentes (à récupérer d'occasion / chez des clients).

---

## 9. Marché et monétisation (pistes)

- **Gratuit** : Feuillet (vitrine grand public, argument RGPD) + Presse/Trame/Mire en usage individuel.
- **Payant** (licence technicien ou structure) : console, rapports à en-tête, vue parc Presse (relevés de compteurs), mode serveur d'impression, CLI pour scripts/RMM.
- Prescripteurs en Belgique : prestataires IT de PME, services informatiques hospitaliers et communaux, **pharmacies** (douchettes, imprimantes d'étiquettes, eID) : lien naturel avec le réseau de ta compagne.

---

## 10. Questions ouvertes

Toutes tranchées (voir §0). À rouvrir plus tard : achat d'un certificat de signature de code lors de la première diffusion en milieu hospitalier.
