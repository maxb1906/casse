# PROGRESS.md — mémoire du projet Casse

> À relire au début de chaque session. Fait foi avec `docs/Structure projet - Suite Impression.md` (le « cadrage »).
> Légende : `[ ]` à faire · `[x]` fait et testé · `[~]` fait, validation Windows manuelle requise (voir `TESTS_WINDOWS.md`).

## État courant

- **Phase en cours :** v1.0.0 publiée (phases 0 à 6 terminées côté code). Reste : exécuter les vérifications manuelles de `TESTS_WINDOWS.md` sur VM Windows 10/11 (x64 et ARM64) et reporter les résultats ; les cases `[~]` passent à `[x]` après validation.
- **Dernière mise à jour :** 2026-12-01

---

## Décisions d'architecture

| # | Décision | Raison |
|---|---|---|
| D1 | Un seul module Go `suites` à la racine du dépôt : `shared/`, `casse/`, `third_party/`, `tools/` | monorepo commun Géomètre/Établi/Casse (cadrage §0.6, §4) ; un seul `go.mod` simplifie la CI |
| D2 | **Feuillet n'utilise ni Wails, ni pdfcpu, ni `crypto/x509`** | constaté le 2026-11-30 : `wails/v2` importe `net/http` (serveur d'assets), `pdfcpu/pkg/pdfcpu/model` importe `crypto/x509` qui importe `net`, `pdfcpu/sign` importe `net/http`. Incompatible avec le test « zéro réseau » obligatoire. |
| D3 | Feuillet : moteur PDF maison (`casse/feuillet/internal/pdf`), analyseur X.509/CMS maison (`casse/feuillet/internal/pki`, sur `encoding/asn1` + `crypto/rsa|ecdsa`), GUI sur un **fork allégé de `go-webview2/pkg/edge`** (MIT) dans `third_party/webview2` sans le fichier qui importe `net/http` | seule façon de tenir la promesse D2 avec une GUI WebView2 |
| D4 | Presse, Trame, Mire, Console : **Wails v2**, construits par `go build -tags desktop,production` (pas de `wails build`, pas de npm) | builds reproductibles, compilation croisée depuis Linux ARM64 vérifiée (amd64 + arm64, `CGO_ENABLED=0`) |
| D5 | Frontends en HTML/CSS/JS sans étape de build, kit commun embarqué (`shared/uikit/assets`) ; pont unique `Call(méthode, json)` identique sous Wails et sous l'hôte Feuillet | même code front pour les 5 exe |
| D6 | Exe en sous-système GUI ; en mode CLI, `AttachConsole(ATTACH_PARENT_PROCESS)` pour écrire dans la console appelante | un seul exe par outil |
| D7 | Bancs de test **en Go natif** dans `shared/testbench` : agent SNMP lisant le format `.snmprec` de snmpsim, serveur IPP, écouteur 9100, serveur LPD, port série virtuel ; intégration optionnelle avec les vrais snmpsim/ippeveprinter via tag `integration` | `make test` reproductible sans dépendances système |
| D8 | SNMP via `gosnmp` (BSD-2) ; mDNS via `golang.org/x/net/dns/dnsmessage` (BSD-3) ; IPP, PJL, LPD, WS-Discovery maison | licences autorisées, moins de code |
| D9 | `usb.ids` embarqué sous la branche **BSD-3-Clause** de sa double licence | GPL interdite dans le binaire |
| D11 | Feuillet sous Windows : `shared/winlite` (sous-ensemble de l'API Windows sur `syscall` seul) remplace `golang.org/x/sys/windows` dans l'arbre de Feuillet (`winapi`, `i18n`, `app`, fork WebView2) ; `shared/report` produit son HTML sans `html/template` | `x/sys/windows` importe `net` (types_windows.go) et `html/template` importe `net/url` : interdits par le contrôle zéro réseau |
| D12 | Feuillet ne modifie ni n'écrase jamais un fichier : sorties toujours nouvelles (`O_CREATE|O_EXCL`), sortie = source refusée, nom libre « nom - suffixe (2).pdf » ; la copie d'un PDF protégé reste protégée par le même mot de passe | CLAUDE.md « Ne jamais écraser un fichier source » ; éviter de produire par mégarde une copie en clair |
| D10 | Interface : nom de dossier `shared/uikit` (le cadrage dit `ui-kit` ; le tiret est évité pour que nom de dossier = nom de paquet Go) | convention Go |

---

## Phase 0 — Monorepo, `shared/`, compilation croisée, CI

**Critère de fin :** un exe Wails « hello » se construit pour Windows depuis la devbox.

- [x] 0.1 Module Go, arborescence, `.gitignore`, `Makefile` (`deps test lint vet windows release`), `.golangci.yml`
  - fichiers : `go.mod`, `Makefile`, `.golangci.yml`, `.gitignore`
  - test : `make test lint` passent sur un dépôt vide de code
- [x] 0.2 `shared/buildinfo` : version, commit, date injectées par `-ldflags -X`, empreinte SHA-256 de l'exe courant (« À propos »)
  - fichiers : `shared/buildinfo/buildinfo.go`
  - test : `buildinfo_test.go` (valeurs par défaut, calcul d'empreinte d'un fichier)
- [x] 0.3 `shared/report` : schéma JSON versionné (`schema_version`), constats (sévérité, code, message i18n, preuve), journal d'actions, rendu HTML autonome, résumé ticket 5–10 lignes, codes de sortie normalisés (0 OK, 1 avertissements, 2 problèmes, 3 erreur d'exécution, 4 usage, 5 droits insuffisants)
  - fichiers : `shared/report/{report,html,ticket,exitcode}.go`, `shared/report/schema/report-v1.schema.json`
  - test : `report_test.go` (aller-retour JSON, validation contre le schéma, HTML échappé, ticket ≤ 10 lignes, code de sortie dérivé des constats)
- [x] 0.4 `shared/safety` : `Plan` d'actions → `Simulate` → récapitulatif → `Confirm` (callback GUI/CLI, `--yes` explicite) → exécution → journal horodaté JSONL ; sauvegarde préalable obligatoire déclarable
  - fichiers : `shared/safety/safety.go`, `journal.go`
  - test : `safety_test.go` (refus = rien exécuté, simulation sans effet, journal horodaté, échec partiel journalisé)
- [x] 0.5 `shared/i18n` : catalogues FR/NL/EN embarqués (JSON), détection de langue (Windows : `GetUserDefaultUILanguage` ; sinon `LANG`), repli EN, interpolation
  - fichiers : `shared/i18n/i18n.go`, `shared/i18n/locales/{fr,nl,en}.json`
  - test : `i18n_test.go` + **test de complétude** : toute clé présente dans les 3 langues (y compris catalogues des outils)
- [x] 0.6 `shared/uikit` : thème CSS, composants JS (tableaux triables, onglets, badges de sévérité, dialogue de confirmation safety, export JSON/HTML/ticket, sélecteur de langue, « À propos » avec SHA-256), pont `api.call`
  - fichiers : `shared/uikit/assets/{casse.css,casse.js}`, `shared/uikit/uikit.go` (FS combiné)
  - test : `uikit_test.go` (assets présents, FS fusionné) + test JS `node --test shared/uikit/assets/casse.test.mjs`
- [x] 0.7 `shared/winapi` : enveloppes `x/sys/windows` (registre, SetupAPI, CfgMgr32, DisplayConfig, winspool, services, élévation) derrière interfaces ; implémentations factices `_other.go` pour Linux
  - fichiers : `shared/winapi/*_windows.go`, `*_other.go`, `winapi.go`
  - test : compilation `GOOS=windows` + tests des parties pures (décodage de structures, `multi-sz`)
- [x] 0.8 `shared/eventlog` : requêtes `wevtapi` (EvtQuery/EvtRender XML) derrière interface ; analyseur XML d'événements pur Go
  - fichiers : `shared/eventlog/{eventlog.go,xml.go,wevt_windows.go,wevt_other.go}`
  - test : `xml_test.go` sur des XML d'événements réels (PrintService 307/372, Display 4101, Kernel-PnP)
- [x] 0.9 `shared/discovery` : énumération de plages (CIDR, limites), sonde TCP à débit limité, ARP (`GetIpNetTable2`), mDNS/DNS-SD, WS-Discovery, client SNMP v1/v2c/v3 (gosnmp), base OUI
  - fichiers : `shared/discovery/{targets,tcpprobe,mdns,wsd,snmp,oui,arp_windows,arp_other}.go`
  - test : `targets_test.go`, `mdns_test.go` (paquets encodés/décodés), `wsd_test.go` (ProbeMatches réels), `snmp_test.go` contre l'agent du banc
- [x] 0.10 `shared/testbench` : agent SNMP v1/v2c (`.snmprec`), écouteur 9100 avec réponses PJL, serveur LPD. Le serveur IPP vit dans `casse/presse/internal/ipp` (réutilise le codec IPP).
  - fichiers : `shared/testbench/{snmpagent,raw9100,lpd}.go`, `testdata/*.snmprec` (synthétiques, générés par `tools/gensnmprec/gen.py`)
  - test : `testbench_test.go`
- [x] 0.11 `shared/app` : squelette commun d'un outil (dispatch CLI/GUI, drapeaux communs `--json --html --ticket --lang --yes`, AttachConsole, sortie des rapports, runner Wails)
  - fichiers : `shared/app/{app.go,cli.go,console_windows.go,console_other.go,wails.go}`
  - test : `cli_test.go` (analyse des drapeaux, écriture des rapports, code de sortie)
- [x] 0.12 Exe « hello » Wails construit pour windows/amd64 et arm64 par `make windows`
  - fichiers : `casse/console/main.go` (squelette)
  - test : `make windows` produit des PE32+ GUI (vérifié par `tools/pecheck`)
- [~] 0.13 CI GitHub Actions : Linux (test, lint, vet, build windows, contrôle zéro réseau) + job `windows-latest` (tests compilés pour Windows)
  - fichiers : `.github/workflows/ci.yml`
  - test : syntaxe validée (`actionlint` si disponible) ; jobs exécutables localement via `make ci`
- [x] 0.14 `THIRD_PARTY_LICENSES.md` initial + `tools/licensecheck` (refuse GPL/AGPL dans `go list -deps`)
  - test : `make licenses` en CI

## Phase 1 — Presse

**Critère de fin :** tests sur snmpsim (enregistrements `.snmprec`) + ippeveprinter (serveur IPP) + écouteur 9100.

- [x] 1.1 Modèle de données imprimante + MIB : Printer-MIB (RFC 3805 : supplies, life count, alertes, bacs, couvercles), Host-Resources-MIB (`hrPrinterStatus`, bitmask `hrPrinterDetectedErrorState`), valeurs spéciales `-1/-2/-3` affichées honnêtement
  - fichiers : `casse/presse/internal/mib/{printermib,hostres,special}.go`
  - test : `mib_test.go` sur 4 enregistrements `.snmprec` (HP, Kyocera, Brother, Ricoh)
- [x] 1.2 MIB privées constructeurs (HP, Ricoh, Kyocera, Brother, Canon, Xerox, Lexmark, Konica Minolta, Sharp, Epson) : compteurs couleur/mono/copie/scan, consommable non d'origine, codes service
  - fichiers : `casse/presse/internal/mib/vendors.go`
  - test : `vendors_test.go` (un cas par constructeur)
- [x] 1.3 Client IPP (Get-Printer-Attributes, Get-Jobs, Print-Job) + IPPS
  - fichiers : `casse/presse/internal/ipp/{encoding,client}.go`
  - test : `ipp_test.go` (encodage RFC 8010, client contre serveur du banc)
- [x] 1.4 PJL sur 9100 (`INFO ID/STATUS/PAGECOUNT/CONFIG`, `USTATUS`) + LPD (RFC 1179)
  - fichiers : `casse/presse/internal/pjl/pjl.go`, `internal/lpd/lpd.go`
  - test : `pjl_test.go`, `lpd_test.go` contre le banc
- [x] 1.5 Croisement SNMP/IPP/PJL → constats (incohérences signalées)
  - fichiers : `casse/presse/internal/diag/{probe,findings}.go`
  - test : `findings_test.go`
- [x] 1.6 Pages de diagnostic brutes PCL5, PCL XL, PostScript, texte (poste, IP source, horodatage, langage, motif) + envoi 9100/IPP/LPD avec aperçu + confirmation (safety)
  - fichiers : `casse/presse/internal/testpage/{pcl5,pclxl,ps,text}.go`
  - test : `testpage_test.go` (flux validés par l'écouteur 9100 : en-têtes UEL/PJL, opérateurs PCL XL bien formés, PS DSC)
- [x] 1.7 Découverte : files locales → port → IP (winspool), balayage sous-réseau (SNMP, mDNS `_ipp/_ipps/_pdl-datastream/_printer`, WSD, ports 9100/631/515), identification modèle/série, mode discret
  - fichiers : `casse/presse/internal/discover/discover.go`, `internal/spooler/queues_windows.go`
  - test : `discover_test.go` (banc multi-agents sur 127.0.0.x)
- [~] 1.8 Spouleur : état `spoolsv`, travaux bloqués, fichiers orphelins `spool\PRINTERS`, processeurs/moniteurs tiers, isolation des pilotes, pilotes doublons/obsolètes, files doublons, ports WSD/orphelins, journaux PrintService, audit Point-and-Print
  - fichiers : `casse/presse/internal/spooler/{diag.go,analyze.go,*_windows.go}`
  - test : `analyze_test.go` (instantané factice → constats) ; manuel Windows
- [~] 1.9 Réparations avec safety : purge (sauvegarde des .SPL/.SHD), redémarrage, suppression file/port orphelin (export préalable), redémarrage isolation, activation du journal PrintService
  - fichiers : `casse/presse/internal/spooler/repair_windows.go`
  - test : `repair_test.go` (plans simulés) ; manuel Windows
- [~] 1.10 Mode serveur d'impression (toutes les files/pilotes/ports, files dont l'IP ne répond plus)
- [x] 1.11 Scan vers dossier (SMB joignable, dialecte minimal SMBv1/2/3 par négociation, permissions) et courriel (SMTP, STARTTLS/TLS)
  - fichiers : `casse/presse/internal/scan/{smb,smtp}.go`
  - test : `smb_test.go` (négociation contre faux serveur), `smtp_test.go`
- [x] 1.12 Sécurité en lecture : communautés par défaut, SNMPv1 actif, web HTTP, firmware ancien
  - test : `security_test.go`
- [x] 1.13 Vue parc : export CSV des compteurs/niveaux
  - test : `fleet_test.go`
- [x] 1.14 CLI (`presse scan|probe|testpage|spooler|fleet|scan-to`), GUI Wails, i18n FR/NL/EN, rapport
  - test : `cli_test.go` (bout en bout sur le banc)

## Phase 2 — Trame

**Critère de fin :** tests sur com0com (port série virtuel) + arbre USB simulé.

- [x] 2.1 Base `usb.ids` embarquée compressée + classes USB ; recherche VID/PID
  - test : `usbids_test.go`
- [~] 2.2 Arbre USB : CfgMgr32 + IOCTL `GET_NODE_CONNECTION_INFORMATION_EX/_V2`, `GET_HUB_INFORMATION_EX`, descripteurs
  - fichiers : `casse/trame/internal/usb/{tree.go,enum_windows.go,descriptors.go}`
  - test : `descriptors_test.go`, `tree_test.go` (arbre simulé)
- [x] 2.3 Codes problème du Gestionnaire de périphériques (liste complète CM_PROB_*) avec explication FR/NL/EN
- [x] 2.4 Diagnostics : bande passante (vitesse négociée vs supportée), alimentation (`bMaxPower` vs budget), puces série connues (FTDI, PL2303 clones, CH340, CP210x), docks (Thunderbolt/DisplayLink), UCSI « au mieux », suspension sélective
  - test : `diag_test.go`
- [~] 2.5 Périphériques fantômes + ComDB (décodage bitmap, nettoyage safety)
  - test : `comdb_test.go`
- [~] 2.6 Moniteur temps réel branchements (notifications PnP) + journal horodaté
- [x] 2.7 Console série : paramètres, ASCII/HEX horodaté, enregistrement, lignes de contrôle, boucle, détection de débit, profils (SICS…)
  - fichiers : `casse/trame/internal/serial/{port.go,port_windows.go,port_unix.go,autobaud.go,profiles.go}`
  - test : `serial_test.go` sur paire pty Linux (équivalent com0com) ; manuel com0com
- [~] 2.8 Processus tenant un port COM (handles système, admin)
- [x] 2.9 Testeur de douchette clavier : détection QWERTY/AZERTY BE/FR, codes de configuration
  - test : `scanner_test.go`
- [x] 2.10 CLI, GUI, i18n, rapport

## Phase 3 — Mire

**Critère de fin :** tests sur corpus EDID.

- [x] 3.1 Décodeur EDID 1.3/1.4 complet (fabricant PNP, série, date, timings établis/standard/détaillés, descripteurs, gamut, profondeur)
- [x] 3.2 Extensions CTA-861 (SVD, audio, HDMI VSDB, HDR static metadata, colorimétrie) et DisplayID 1.3/2.0
- [x] 3.3 Détection EDID corrompu/générique (somme de contrôle, en-tête, ID factices)
  - test : `edid_test.go` sur `testdata/edid/*` (corpus)
- [~] 3.4 Lecture EDID registre + WMI ; `QueryDisplayConfig` (résolution, fréquence, connecteur, HDR, profondeur) ; DPI par écran
- [x] 3.5 Constats : non natif, fréquence < max, DPI mixtes, pilote générique, DisplayLink
  - test : `findings_test.go`
- [~] 3.6 TDR : Display 4101, LiveKernelEvent 141/117, `LiveKernelReports`, corrélation pilote
- [~] 3.7 HDCP via Output Protection Manager (`OPMGetVideoOutputsFromHMONITOR`)
- [x] 3.8 Mires plein écran (pixels, uniformité, dégradés, netteté, géométrie, frame skipping)
- [x] 3.9 CLI, GUI, i18n, rapport

## Phase 4 — Feuillet

**Critère de fin :** tests sur corpus PDF, contrôle « zéro réseau » en CI.

- [x] 4.1 Moteur PDF : lexer, objets, xref table + xref stream + object streams, réparation xref, écriture complète
  — `casse/feuillet/internal/pdf` ; test : `go test ./casse/feuillet/internal/pdf` (corpus `internal/testdata`, sorties validées par qpdf si `CASSE_PDF_VERIFY`)
- [x] 4.2 Fusion, découpe, extraction, réordonnancement, rotation — `internal/ops/ops.go` ; test : `TestMergeExtractRotateSplit`
- [x] 4.3 Images → PDF (JPEG direct, PNG/GIF/BMP/TIFF → Flate, orientation EXIF) — `internal/ops/images.go` ; test : `TestImagesToPDF` (GUI/CLI : JPEG et PNG proposés)
- [x] 4.4 Chiffrement/déchiffrement RC4-40/128, AES-128, AES-256 (R6) — `internal/pdf/crypt.go` ; test : corpus chiffré + écriture vérifiée par qpdf
- [x] 4.5 Filigrane texte — `internal/ops/watermark.go` ; test : `TestWatermark`
- [x] 4.6 Extraction de texte (encodages standard, ToUnicode) + recherche dans un lot — `internal/pdf/{font,text}.go`, `analyze.go` ; test : `text_test.go`, `TestReadOnlyCommands`
- [x] 4.7 Métadonnées : Info/XMP, EXIF/GPS JPEG/PNG, Office (docProps, commentaires, révisions, feuilles masquées, macros), rapport « avant envoi » dossier — `internal/meta` ; test : `go test ./casse/feuillet/internal/meta`
- [x] 4.8 Images : compression, redimensionnement ; sous-échantillonnage des images d'un PDF — `internal/ops/compress.go` ; test : `TestCompress`
- [x] 4.9 Signatures : CMS/PAdES, ByteRange, chaîne, horodatage RFC 3161, niveau eIDAS, liste de confiance UE embarquée (3 817 services, dont les AC belges de la liste BE) ; « révocation non vérifiée » affiché — `internal/{pki,trust,sigcheck}` ; test : `go test ./casse/feuillet/internal/sigcheck`
- [x] 4.10 Caviardage réel : glyphes supprimés du flux (positions conservées par décalages TJ), images/formulaires/annotations touchés retirés, métadonnées et révisions supprimées, vérification par réextraction — `internal/redact` ; test : `TestRedactRRN`
- [x] 4.11 PDF/A-2b « au mieux » : profil sRGB maison (validé par littleCMS), OutputIntent, XMP pdfaid, nettoyage ; non-conformités restantes listées (polices non incorporées, CMJN) — `internal/ops/{icc,pdfa}.go` ; test : `TestPDFA`, `TestICC`
- [x] 4.12 OCR via Tesseract externe facultatif (jamais téléchargé) : couche de texte invisible, image intacte — `internal/ops/ocr.go` ; test : `TestOCRWithFakeTesseract` (faux tesseract) ; réel → TESTS_WINDOWS F12
- [~] 4.13 Hôte GUI WebView2 sans réseau (`shared/app/edgegui`, fork `third_party/webview2`, page injectée par NavigateToString, dialogues Win32, WM_DROPFILES), CLI 18 commandes, lot, i18n — `casse/feuillet/*.go`, `frontend/` ; test : `go test ./casse/feuillet` + UI vérifiée dans Chromium via `tools/uipreview -tool feuillet` ; hôte Windows → TESTS_WINDOWS F1–F4
- [x] 4.14 Contrôle « zéro réseau » (`make zeronet`, CI) sur Feuillet + `shared/app/edgegui` + `winlite` + fork WebView2, windows/linux × amd64/arm64 ; tests « jamais d'écrasement » (`TestOpsNeverTouchSources`, `TestRefusals`). Exe vérifié : table d'imports PE = `kernel32.dll` seul

## Phase 5 — Console Casse

**Critère de fin :** dossier d'intervention généré sur une VM Windows.

- [x] 5.1 Lanceur des 4 outils (exe voisins, version lue dans la ressource VERSIONINFO sans exécuter l'outil, SHA-256 pour AppLocker), section « Bureautique » pour Feuillet — `casse/console/launcher.go` ; test : `TestSiblings`, `TestToolsCommand`
- [x] 5.2 Bilan en un clic : Presse + Trame + Mire en bibliothèque, en parallèle, panne d'un outil isolée → dossier HTML + JSON unique (rapports enfants), enregistré sans écrasement — `casse/console/bilan.go` ; test : `TestBilanCLI` (`casse bilan --out DOSSIER`)
- [x] 5.3 Résumé ticket 5–10 lignes (constats des trois outils, préfixés par l'outil) — `shared/report/ticket.go` ; test : `TestBilanCLI`
- [~] 5.4 Validation sur VM Windows → TESTS_WINDOWS C1–C6

## Phase 6 — Durcissement et release

**Critère de fin :** release v1.0.0.

- [x] 6.1 i18n complète : catalogues FR/NL/EN complets et formats cohérents (tests `TestLocales` par outil), toutes les clés littérales des 5 interfaces vérifiées (`casse/alltools` : 293 usages)
- [x] 6.2 `DEPLOIEMENT.md` : intégrité SHA-256, SmartScreen / Unblock-File, AppLocker et WDAC par hachage, antivirus/EDR, matrice des droits, flux réseau, fichiers écrits, CLI/RMM et codes de sortie
- [x] 6.3 `make release` : builds reproductibles **vérifiés** (deux constructions, cache Go vidé : 10 exe identiques octet pour octet), `SHA256SUMS`, pas d'UPX, `SIGN=1` refusé tant qu'aucun certificat n'est configuré
- [x] 6.4 `THIRD_PARTY_LICENSES.md` final (modules Go + textes, Go, fork WebView2, LOTL, usb.ids, OUI ; Tesseract non livré), `TESTS_WINDOWS.md` complet (S, P, T, M, C, F)
- [x] 6.5 Tag v1.0.0

---

## Limites connues

- Enregistrements SNMP du banc **synthétiques** (structure MIB fidèle, valeurs inventées) : à compléter par de vrais `.snmprec` (snmpsim) d'imprimantes réelles.
- L'agent SNMP du banc ne gère pas SNMPv3 : le client v3 (gosnmp, USM) n'est validé que par compilation ; à tester contre snmpsim ou une imprimante réelle (voir `TESTS_WINDOWS.md`).
- CI : workflow écrit mais jamais exécuté (pas de dépôt distant configuré).
- Presse : MIB privées (Ricoh, Kyocera, Canon, Xerox) issues de documentation publique, non validées sur matériel → marquées « * » dans l'UI et limite affichée au rapport. HP, Brother, Lexmark, Konica Minolta, Sharp, Epson : compteurs standard uniquement (Printer-MIB), pas de répartition couleur/N&B inventée.
- Presse : LPD sans port source réservé (721-731) : les rares imprimantes qui l'exigent refuseront.
- Presse : mode serveur distant : stratégies, journaux et dossier spool du serveur non lus à distance (limite affichée).
- Presse : suppression de port via PowerShell `Remove-PrinterPort` (module PrintManagement, Windows 8+), export de file via `printui /Ss`.
- Presse : toute la collecte et les réparations Windows sont validées par compilation uniquement → TESTS_WINDOWS.md P1–P28.
- Trame : UCSI/Power Delivery non exposé par Windows aux applications → seule la puissance de charge de la batterie est mesurée (« au mieux », limite affichée).
- Trame : recherche du processus tenant un port COM par énumération des handles système (NtQuerySystemInformation) : admin requis, NtQueryObject borné à 300 ms par handle.
- Trame : codes de configuration des douchettes non reproduits (propriété des constructeurs) : le rapport nomme le réglage à scanner dans le guide du lecteur.
- Trame : tests série sur paires pty Linux (équivalent com0com) ; lignes CTS/DSR/DCD/RI non disponibles sur pty, validées sur Windows (T15).
- Trame : énumération USB, ComDB, fantômes, moniteur : validés par compilation → TESTS_WINDOWS.md T1–T24.
- Mire : EDID lu dans le registre (copie mise en cache par Windows), pas via WMI WmiMonitorDescriptorMethods (limite affichée).
- Mire : HDCP via Output Protection Manager « au mieux » : poignée de main (certificat du pilote X.509/PKCS#7, RSA-OAEP SHA-512, OMAC AES) non testable ici ; seule la prise en charge HDCP par la sortie est lue (pas la version négociée). OMAC validé sur les vecteurs RFC 4493.
- Mire : AMD FreeSync (VSDB 00-00-1A) non décodé ; DisplayID : timings détaillés et tuiles uniquement.
- Mire : collecte Windows (QueryDisplayConfig, DPI, couleur avancée, apps DPI, TDR) validée par compilation → TESTS_WINDOWS.md M1–M14.

- Feuillet : révocation des certificats (CRL/OCSP) jamais vérifiée (hors ligne par conception) ; liste de confiance UE figée à la date de génération (affichée).
- Feuillet : caviardage limité au texte réel ; le texte inclus dans une image n'est pas détecté (limite affichée, l'image touchée par une zone est retirée entièrement).
- Feuillet : PDF/A-2b « au mieux », non validé par veraPDF ; polices non incorporées et CMJN signalés, non corrigés.
- Feuillet : OCR testé avec un faux tesseract (format TSV réel) ; validation avec Tesseract 5 réel → TESTS_WINDOWS F12.
- Feuillet : glisser-déposer reçu via WM_DROPFILES sur la fenêtre hôte ; le contrôle WebView2 peut intercepter le dépôt sur la zone de page (bouton « Ajouter des fichiers… » toujours disponible) → TESTS_WINDOWS F3.
- Feuillet : le paquet standard `syscall` déclare paresseusement ws2_32/dnsapi/iphlpapi (chaînes présentes dans l'exe) ; aucune fonction réseau n'est appelée, la table d'imports ne contient que kernel32 → vérification Process Monitor TESTS_WINDOWS F14.
- Console : `launch` démarre l'exe voisin sans attendre ; l'exe doit se trouver dans le même dossier que Casse.exe (pas de recherche ailleurs).
- Console : le bilan exécute Presse/Trame/Mire en bibliothèque, sans élévation par défaut ; les vérifications réservées à l'administrateur sont signalées par chaque outil.
- Messages d'erreur techniques internes (analyseur PDF, ASN.1, plages de pages) rédigés en français seulement ; les constats, titres et remédiations sont traduits FR/NL/EN.
- Feuillet : hôte WebView2 (fenêtre Win32, COM STA, dialogues, dépôt de fichiers) validé par compilation et par l'exécution de la même interface dans Chromium ; exécution réelle → TESTS_WINDOWS F1–F4.

## Journal des sessions

- 2026-11-30 : lecture du cadrage, constats D2, plan initial.
- 2026-12-01 : phase 0 quasi terminée. Critère de fin atteint (Casse.exe hello amd64+arm64, ressources winres, pecheck OK).
  Reste en phase 0 : 0.7 winapi (SetupAPI/CfgMgr32/DisplayConfig/winspool à ajouter au fil des outils), 0.9 tests SNMP contre l'agent du banc,
  0.10 shared/testbench (agent .snmprec, IPP, 9100, LPD), 0.13 CI GitHub Actions, outil zeronet à brancher quand Feuillet existera.
  Prochaine étape : 0.10 puis phase 1 (Presse).
- 2026-12-01 (suite) : phase 0 terminée (banc de test, CI). Phase 1 Presse : MIB, IPP, PJL, LPD, pages de test, sonde croisée,
  spouleur (collecte, analyse, réparations), scan-to SMB/SMTP, découverte, parc CSV, CLI + GUI. Tests de bout en bout sur le banc
  (agent SNMP .snmprec, serveur IPP, écouteur 9100, LPD). UI vérifiée dans Chromium headless via `tools/uipreview` + `tools/benchd`
  (dialogue safety, rendu des rapports). Critère de fin phase 1 atteint côté banc.
- 2026-12-01 (suite) : phase 2 Trame : usb.ids (BSD-3 vérifiée), descripteurs, arbre USB Windows (IOCTL usbioctl), diagnostics,
  codes problème (30 expliqués FR/NL/EN), ComDB/fantômes + nettoyage safety, console série (Windows + termios), boucle, autobaud,
  profils SICS…, processus tenant un COM, moniteur, testeur de douchette (QWERTY/AZERTY/QWERTZ, Code 128). Critère de fin :
  tests sur paires pty (équivalent com0com) + arbre USB simulé OK.
- 2026-12-01 (suite) : phase 3 Mire : décodeur EDID/CTA-861/DisplayID validé sur 149 EDID réels (corpus linuxhw CC-BY-4.0)
  contre edid-decode (~2 300 vérifications, 0 écart), constats d'affichage, collecte Windows, OPM/HDCP, TDR, mires plein écran
  (mesure de fréquence réelle), décodage EDID hors ligne. Critère de fin atteint.
- 2026-12-01 (suite) : phase 4 Feuillet : moteur PDF maison (lecture/écriture/chiffrement), opérations, métadonnées, signatures
  (X.509/CMS maison, liste UE), caviardage vérifié, PDF/A-2b, OCR Tesseract facultatif, outil complet CLI + GUI. Hôte GUI sans réseau :
  fork WebView2 + `shared/winlite` (D11). Rapport HTML réécrit sans html/template. `make test`/`lint`/`vet`/`zeronet`/`windows` OK.
  Critère de fin atteint (corpus PDF + zéro réseau). Prochaine étape : phase 5 Console.
- 2026-12-01 (suite) : phase 5 Console : lanceur (version PE, SHA-256), bilan parallèle en dossier d'intervention HTML + JSON,
  ticket 5–10 lignes, CLI `casse bilan --out`, `casse tools`, `casse launch`. UI vérifiée via uipreview. Prochaine étape : phase 6.
- 2026-12-01 (suite) : phase 6 : test i18n transversal, DEPLOIEMENT.md, licences finales, reproductibilité vérifiée,
  CI Windows étendue aux 5 exe, garde-fous de l'hôte Feuillet (COM STA, contrôle prêt, taille de page). Tag v1.0.0, `make release`.
- 2026-12-01 (retour terrain) : Feuillet.exe affichait une **fenêtre blanche** au lancement sur le Windows de l'utilisateur (Presse/Trame/Mire non concernés).
  Cause non confirmée (pas de Windows ici) ; correctifs de l'hôte `shared/app/edgegui` sur les deux causes plausibles :
  (1) fenêtre affichée **avant** la création du contrôle WebView2 (ordre de go-webview2 amont) + `IsVisible` forcé ;
  (2) `window.__casseHost` déclaré dans la page même (`MarkHost`) au lieu du seul `AddScriptToExecuteOnDocumentCreated` asynchrone.
  Diagnostic ajouté : erreur affichée après 15 s sans réponse de l'hôte, boîte de dialogue si le processus WebView2 s'arrête,
  `CASSE_DEVTOOLS=1` active F12. F1 de `TESTS_WINDOWS.md` à revérifier.
