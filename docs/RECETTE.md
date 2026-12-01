# `docs/RECETTE.md` — vérifications manuelles sur VM Windows

Le code dépendant de Windows est compilé et vérifié statiquement (`GOOS=windows go vet`, golangci-lint) depuis la devbox Linux, mais **ne peut pas y être exécuté**. Chaque ligne ci-dessous doit être vérifiée sur une VM Windows 10/11 (et Windows Server 2019+ pour le mode serveur d'impression) avant de déclarer la fonction validée.

Légende : ☐ à faire · ☑ validé (noter date, version de Windows, build Casse).

## Préparation de la VM

1. Windows 11 23H2+ à jour (WebView2 présent), une VM Windows 10 22H2, une VM Windows Server 2022 avec le rôle Serveur d'impression.
2. Extraire `casse-<version>-windows-amd64.zip` (ou arm64 sur machine ARM). Vérifier le `SHA256SUMS` de l'archive (`Get-FileHash`).
3. Disposer d'au moins une imprimante réseau réelle ou d'un banc : sur la devbox, `go run ./tools/benchd -snmp 0.0.0.0:161 -ipp 0.0.0.0:631 -raw 0.0.0.0:9100` (root requis pour 161/631) et pointer la VM dessus.
4. Créer sur la VM : une file TCP/IP vers l'imprimante, une file « (Copie 1) » en double, une file vers une IP morte, une file sur port WSD si disponible.

## Socle (paquets communs, module socle v2)

| # | Vérification | Attendu | État |
|---|---|---|---|
| S1 | Double-clic sur chaque exe | La fenêtre s'ouvre, titre et langue = langue de l'interface Windows (FR/NL/EN) | ☐ |
| S2 | Lancer un exe en invite de commandes avec `--help` | L'aide s'affiche dans la console appelante (AttachConsole), pas de fenêtre | ☐ |
| S3 | `presse.exe probe 1.2.3.4 --json -` > fichier | Redirection conservée, JSON valide | ☐ |
| S4 | VM sans WebView2 (désinstallé) | Message localisé explicite, aucun téléchargement automatique | ☐ |
| S5 | « À propos » | SHA-256 affiché = `Get-FileHash` de l'exe | ☐ |
| S6 | Icône, propriétés du fichier (onglet Détails) | Icône dessinée, version, description, « Suite Casse » | ☐ |
| S7 | Écran 150 % / 200 % | Interface nette (manifeste PerMonitorV2) | ☐ |
| S8 | Journal d'actions | `<outil>-data\journal\<outil>-AAAA-MM-JJ.jsonl` créé à côté de l'exe après une action (rien dans `%LOCALAPPDATA%`) | ☐ |
| S9 | `pkg/eventlog` : lecture `System` et `Microsoft-Windows-PrintService/Admin` | Événements avec messages localisés | ☐ |
| S10 | `pkg/i18n` : changer la langue d'affichage Windows en NL | Outils en néerlandais au démarrage | ☐ |

### Recouvrements supprimés (réorganisation)

| # | Vérification | Attendu | OK |
|---|---|---|---|
| R1 | `presse.exe spooler` sur un poste avec un pilote d'impression non signé | Constat « Pilote d'impression non signé » (signature lue par la collecte de Relevé, `Win32_PnPSignedDriver`) | ☐ |
| R2 | Mire : TDR (Display 4101) | Lus par le lecteur commun `socle/eventlog` (comme Loupe) | ☐ |

### Contrat suite v2 (réorganisation des suites)

| # | Vérification | Attendu | OK |
|---|---|---|---|
| V1 | `outils\presse.exe suite info --json` (puis trame, mire) | Manifeste JSON, `"contract": "2"`, aucun fichier créé | ☐ |
| V2 | `outils\presse.exe suite run --profile bilan --out C:\t\p --data C:\t\d --lang nl` | Événements NDJSON, `result.json` v2 (journal, ticket), `report.html` ; rien dans `%LOCALAPPDATA%` | ☐ |
| V3 | `outils\trame.exe usb --nope` puis la même avec `--legacy-exit-codes` | Codes 7 puis 4 | ☐ |
| V4 | Lancer presse.exe (GUI) depuis une clé USB | Dossier `presse-data\webview2` créé à côté de l'exe, rien dans `%LOCALAPPDATA%\Casse` | ☐ |

## Presse

| # | Vérification | Attendu | État |
|---|---|---|---|
| P1 | Onglet « Ce poste » sans droits admin | Files, pilotes, ports (avec hôte/port TCP lus au registre), moniteurs/processeurs, travaux ; limite « sans droits administrateur » affichée | ☐ |
| P2 | Idem en administrateur | Dossier `spool\PRINTERS` listé, fichiers orphelins détectés (créer un `00099.SPL` factice daté de la veille) | ☐ |
| P3 | File « (Copie 1) » | Constat « file en double probable » | ☐ |
| P4 | File vers IP morte | Constat « vise X qui ne répond plus » | ☐ |
| P5 | Port WSD | Constat WSD + recommandation TCP/IP | ☐ |
| P6 | Installer un moniteur de port tiers (ex. PaperCut, Redmon) | Constat « moniteur tiers » avec DLL | ☐ |
| P7 | Arrêter le spouleur (`net stop spooler`) puis analyser | Constat critique « arrêté » | ☐ |
| P8 | Tuer `spoolsv.exe` deux fois | Constat « a planté N fois » (événements SCM 7031/7034, nom localisé reconnu) | ☐ |
| P9 | Stratégie `RestrictDriverInstallationToAdministrators=0` (registre) | Constat critique PrintNightmare | ☐ |
| P10 | Journal PrintService/Operational désactivé puis action « Activer » (admin) | Récapitulatif → confirmation → journal activé (`wevtutil gl`) | ☐ |
| P11 | Purge du spouleur avec un travail en pause | Récapitulatif listant le travail et les fichiers ; sauvegarde dans `presse-data\sauvegardes\spool-*` à côté de l'exe ; spouleur redémarré ; vérification OK | ☐ |
| P12 | Purge sans droits admin | Échec propre « droits administrateur requis », code de sortie 5 en CLI, rien de supprimé | ☐ |
| P13 | Supprimer une file | Export `printui /Ss` + JSON dans le dossier de sauvegarde avant suppression ; restauration possible avec `printui /Sr` | ☐ |
| P14 | Supprimer un port inutilisé | Port supprimé (Remove-PrinterPort), refus si utilisé par une file | ☐ |
| P15 | Annuler un travail bloqué | Travail disparu de la file | ☐ |
| P16 | Redémarrer l'isolation des pilotes | Processus PrintIsolationHost terminés et relancés à l'impression suivante | ☐ |
| P17 | Serveur d'impression : `presse spooler --server \\srv` | Files/pilotes/ports du serveur ; limite « serveur distant » affichée | ☐ |
| P18 | Imprimante réelle : sonde | Niveaux cohérents avec le panneau ; valeurs -2/-3 affichées « inconnu » / « il en reste » ; numéro de série exact | ☐ |
| P19 | MIB privées : Kyocera, Ricoh, Canon, Xerox réels | Compteurs couleur/N&B cohérents avec la page de configuration ; sinon corriger `internal/mib/vendors.go` | ☐ |
| P20 | SNMPv3 (authPriv SHA/AES) sur une imprimante configurée en v3 | Lecture réussie ; mauvais mot de passe → échec propre | ☐ |
| P21 | Page de test 9100 en PS, PCL XL, PCL 5, texte | Page imprimée lisible pour chaque langage accepté par l'imprimante | ☐ |
| P22 | Page de test IPP et LPD | Idem | ☐ |
| P23 | Découverte `presse scan 10.x.y.0/24` | Imprimantes trouvées (TCP/SNMP/mDNS/WSD), constructeur via OUI ; mode discret nettement plus lent ; pas d'alerte EDR en mode discret | ☐ |
| P24 | ARP | Adresse MAC et constructeur remplis pour les imprimantes du même segment | ☐ |
| P25 | Relevé de parc CSV | Ouverture directe dans Excel FR/BE (colonnes séparées, accents corrects) | ☐ |
| P26 | Scan vers dossier vers un poste Windows 11 | « SMBv1 refusé », dialecte 3.1.1 ; avec la fonctionnalité SMB1 activée → « SMBv1 encore accepté » ; partages listés en local | ☐ |
| P27 | Scan vers courriel (relais interne et smtp.office365.com:587) | STARTTLS, version TLS, certificat valide/invalide correctement détectés | ☐ |
| P28 | Sécurité : imprimante avec `public` et web HTTP | Constats communauté par défaut, SNMPv1, HTTP sans redirection | ☐ |

## Trame

Matériel utile : hub USB 2 non alimenté, disque USB 3 + câble USB 2, câble série FTDI, câble PL2303 (clone si possible), CH340, CP210x, bouchon DB9 TX↔RX (broches 2-3, et 7-8 / 4-6-1 pour les lignes), dock USB-C/DisplayLink, douchette USB HID configurable, balance Mettler Toledo ou équivalent ; **com0com** pour les paires de ports virtuels.

| # | Vérification | Attendu | État |
|---|---|---|---|
| T1 | Onglet USB | Arbre contrôleur → hub racine → hubs → ports → périphériques identique à USBTreeView ; noms usb.ids, vitesses, mA, pilotes, COM | ☐ |
| T2 | Disque USB 3 sur câble USB 2 (port USB 3) | Constat « limité à l'USB 2 alors que le port est USB 3 » | ☐ |
| T3 | Disque USB 3 sur port USB 2 | Constat « branché sur un port USB 2 » | ☐ |
| T4 | Périphérique 500 mA sur hub non alimenté | Constat budget 100 mA dépassé | ☐ |
| T5 | Câble PL2303 clone (code 10) | Code 10 expliqué + constat puce PL2303 (pilote 3.3.2.105 ou remplacement) | ☐ |
| T6 | FTDI, CH340, CP210x | Puce identifiée, port COM associé (FTDIBUS enfant pour FTDI) | ☐ |
| T7 | Dock DisplayLink | Constat DisplayLink + version firmware (bcdDevice) | ☐ |
| T8 | Portable sur secteur, en charge | Puissance de charge affichée « au mieux » ; limite UCSI affichée | ☐ |
| T9 | Suspension sélective activée dans le plan | Constat correspondant | ☐ |
| T10 | Port en échec d'énumération (périphérique défectueux / câble coupé) | Constat « échec d'énumération » sur le bon port | ☐ |
| T11 | Ports COM : brancher/débrancher plusieurs câbles série | ComDB : réservations, fantômes listés, prochain COM correct | ☐ |
| T12 | Nettoyage COM (admin) | Point de restauration créé, sauvegarde .json + .reg, fantôme désinstallé, ComDB réécrit ; le .reg restaure l'état | ☐ |
| T13 | Port ouvert par PuTTY | « déjà ouvert » + processus PuTTY identifié (admin) | ☐ |
| T14 | Console série sur paire com0com (COM10↔COM11, PuTTY en face) | Réception/émission, ASCII/HEX, horodatage, enregistrement de session | ☐ |
| T15 | Lignes DTR/RTS avec bouchon 4-6-1 et 7-8 | Bascule DTR → DSR/DCD suivent, RTS → CTS suit | ☐ |
| T16 | Test de boucle avec bouchon 2-3 | « réussi » ; sans bouchon « aucun octet revenu » | ☐ |
| T17 | Détection du débit sur balance en émission continue | Débit correct, pesée affichée | ☐ |
| T18 | Profil MT-SICS sur balance Mettler | « SI » envoyé, pesée et stabilité affichées | ☐ |
| T19 | Profil « terminal de paiement » | Aucun envoi possible (refus explicite) | ☐ |
| T20 | Moniteur : débrancher/rebrancher une douchette 3 fois | Événements horodatés, constat « déconnecté 3 fois » ; historique Kernel-PnP affiché | ☐ |
| T21 | Douchette configurée QWERTY US sur poste AZERTY BE | Diagnostic « configurée en QWERTY US, poste en AZERTY Belgique » | ☐ |
| T22 | Douchette correctement configurée, Verr. Maj. actif | Diagnostic verr. maj. | ☐ |
| T23 | Disposition du poste | Lue correctement (0000080C, 0000040C, 00000813…) | ☐ |
| T24 | Code-barres affiché lu par 3 modèles de douchettes (Zebra, Honeywell, Datalogic) | Lecture fiable à l'écran (Code 128) | ☐ |

## Mire

Matériel utile : écran 4K 144 Hz HDR (DP + HDMI), câble HDMI 1.4, adaptateur USB-C→HDMI 1.4, dock DisplayLink, KVM ou prolongateur HDMI, portable avec écran intégré, deux écrans à mises à l'échelle différentes.

| # | Vérification | Attendu | État |
|---|---|---|---|
| M1 | Onglet Écrans, un ou plusieurs écrans | Chaque écran : sortie, connecteur (HDMI/DP/eDP), mode actuel, mise à l'échelle, EDID (fabricant, modèle, série, date, taille, natif, plage, gamut, HDR) | ☐ |
| M2 | Résolution non native forcée | Constat « non native » | ☐ |
| M3 | Écran 144 Hz sur câble/adaptateur HDMI 1.4 | Constat « fréquence 60 Hz alors que 144 Hz » + cause HDMI 1.4 | ☐ |
| M4 | 4K HDMI en YCbCr 4:2:0 (panneau du pilote) | Constat YCbCr sous-échantillonné | ☐ |
| M5 | Écran HDR, HDR désactivé puis activé | Constat « HDR désactivé » puis disparition ; profondeur de couleur et luminance SDR lues | ☐ |
| M6 | Deux écrans 100 % / 150 % + application ancienne ouverte | Constat DPI mixtes listant l'application non adaptée | ☐ |
| M7 | Pilote graphique désinstallé (Microsoft Basic Display Adapter) | Constat pilote générique | ☐ |
| M8 | Écran via DisplayLink | Connecteur « DisplayLink » et constat associé | ☐ |
| M9 | Écran derrière KVM/prolongateur à EDID générique | Constat « EDID générique » | ☐ |
| M10 | TDR provoqué (`dxcap -forcetdr` ou outil TdrDelay) | Constat TDR avec version/date du pilote | ☐ |
| M11 | HDCP | Sortie HDMI/DP : « HDCP : oui » ou erreur OPM explicite ; vérifier qu'aucun plantage ne survient avec Intel, AMD, NVIDIA | ☐ |
| M12 | Mires plein écran sur le 2e écran | La fenêtre se place sur l'écran choisi, plein écran exact (1 px = 1 px), navigation ← →, Échap | ☐ |
| M13 | Mire « saut d'images » sur écran 144 Hz | Fréquence mesurée ≈ 144 Hz, aucun saut | ☐ |
| M14 | `mire export-edid --out .` puis `mire edid fichier.bin` | EDID exporté et redécodé identique | ☐ |

## Console Casse

Préparation : l'archive extraite (ex. `C:\Outils\Casse\` : `casse.exe` + `outils\`), une imprimante réseau installée, une clé USB-série, deux écrans.

| # | Vérification | Attendu | État |
|---|---|---|---|
| C1 | Lancer casse.exe | Onglet Outils : 4 cartes (Diagnostic : Presse, Trame, Mire ; Bureautique : Feuillet), versions affichées | ☐ |
| C2 | Bouton « Ouvrir » de chaque carte | L'outil s'ouvre dans sa propre fenêtre ; Casse reste utilisable | ☐ |
| C3 | Retirer `outils\trame.exe` puis relancer ; puis le poser à côté de casse.exe (disposition à plat) | Carte Trame « non livré » avec chemin attendu `outils\trame.exe` ; `casse.exe tools` → code 1 et constat ; posé à plat : de nouveau trouvé | ☐ |
| C4 | Onglet Bilan du poste → « Lancer le bilan » (sans puis avec élévation) | Trois états qui passent à « terminé » ; ticket 5–10 lignes ; constats Presse/Trame/Mire dans les rapports dépliables | ☐ |
| C5 | « Enregistrer le dossier » vers un dossier, deux fois | Deux paires HTML + JSON, la seconde suffixée « (2) » ; HTML lisible hors ligne, sans script | ☐ |
| C6 | `casse.exe bilan --out . --ticket -` dans cmd | Dossier écrit, ticket dans la console, code de sortie selon la gravité la plus haute | ☐ |

## Feuillet

Matériel utile : VM Windows 10 et 11 **sans réseau** (carte désactivée), Process Monitor (Sysinternals), un PDF signé avec une carte eID belge, un PDF scanné, Tesseract 5 (UB Mannheim, licence Apache-2.0) copié dans `tesseract\` à côté de feuillet.exe.

| # | Vérification | Attendu | État |
|---|---|---|---|
| F1 | Lancer feuillet.exe (double-clic) sur Windows 10 et 11 | Fenêtre WebView2, badge « Hors ligne », langue du système (FR/NL/EN), changement de langue y compris le titre. **1er essai (2026-12-01) : fenêtre blanche** → correctif hôte, à revérifier. Si l'interface reste vide : relancer avec `set CASSE_DEVTOOLS=1` puis `feuillet.exe`, ouvrir F12 → Console et relever l'erreur ; un message « pas de réponse de l'hôte » doit apparaître après 15 s au lieu d'une page vide | ☐ |
| F2 | VM sans runtime WebView2 (Windows 10 LTSC) | Message clair « WebView2 absent » proposant le mode ligne de commande ; aucun plantage | ☐ |
| F3 | Glisser-déposer de fichiers depuis l'Explorateur sur la fenêtre (zone de page et barre de titre) | Fichiers ajoutés à la liste ; sinon noter le comportement (le bouton « Ajouter des fichiers… » reste la voie nominale) | ☐ |
| F4 | Boutons « Ajouter des fichiers… » (sélection multiple), « Analyser un dossier… », « Ouvrir » sur un fichier produit | Dialogues Windows natifs ; ouverture dans le lecteur PDF par défaut | ☐ |
| F5 | Fusion de 3 PDF dont un protégé (mot de passe saisi) | Récapitulatif, confirmation, nouveau fichier « … - fusion.pdf » protégé par le même mot de passe ; sources inchangées (comparer `Get-FileHash` avant/après) | ☐ |
| F6 | Relancer la même fusion | Nouveau nom « … - fusion (2).pdf » ; le premier fichier n'est pas modifié | ☐ |
| F7 | CLI : `feuillet.exe rotate a.pdf --angle 90 -o a.pdf` puis `-o existant.pdf` | Refus (code 4) dans les deux cas, aucun fichier modifié | ☐ |
| F8 | CLI dans `cmd` et PowerShell : `feuillet.exe merge a.pdf b.pdf -o c.pdf --yes`, `feuillet.exe text a.pdf`, `--json -` | Sortie dans la console appelante, accents corrects, codes de sortie 0/1/2 | ☐ |
| F9 | Ouvrir les PDF produits (fusion, protégé AES-256, filigrane, caviardé, PDF/A) dans Acrobat Reader et Edge | Lisibles, sans message de réparation ; mot de passe demandé pour le PDF protégé | ☐ |
| F10 | Caviarder un n° de registre national dans un PDF Word exporté | Zones noires, texte absent à la recherche Ctrl+F et au copier-coller dans Acrobat ; rapport « vérifié » | ☐ |
| F11 | Vérifier un PDF signé avec une carte eID belge (Acrobat ou DigiDoc) | Signataire, n° national (serialNumber), chaîne reconnue via la liste UE, niveau « qualifiée », « révocation non vérifiée » affiché | ☐ |
| F12 | OCR d'un scan (Tesseract dans `tesseract\`, langues fra/nld) | Module détecté (version, langues) ; PDF produit cherchable dans Acrobat, image d'origine intacte ; sans Tesseract : message clair, rien n'est téléchargé | ☐ |
| F13 | PDF/A-2b d'un PDF Word puis validation veraPDF (sur un autre poste) | Conforme si polices incorporées ; sinon non-conformités annoncées par Feuillet = celles de veraPDF | ☐ |
| F14 | Process Monitor filtré sur feuillet.exe pendant F1–F13 | Aucun chargement de ws2_32.dll / dnsapi.dll / winhttp.dll, aucune activité réseau (onglet Réseau vide) ; WebView2 (msedgewebview2.exe) : aucune requête réseau (page injectée, pas de serveur) | ☐ |
| F15 | Contrôle avant envoi d'un dossier contenant photos de smartphone, docx avec suivi des modifications, xlsx avec feuille masquée | GPS, auteurs, révisions, feuille masquée signalés ; « Nettoyer » produit des copies sans ces éléments (revérifier) | ☐ |
| F16 | Fichiers sur partage réseau mappé et chemin long (> 260 caractères) | Lecture et écriture des sorties fonctionnent (le partage est un chemin de fichiers, pas un accès réseau de Feuillet) | ☐ |
