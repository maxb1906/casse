# TESTS_WINDOWS.md — vérifications manuelles sur VM Windows

Le code dépendant de Windows est compilé et vérifié statiquement (`GOOS=windows go vet`, golangci-lint) depuis la devbox Linux, mais **ne peut pas y être exécuté**. Chaque ligne ci-dessous doit être vérifiée sur une VM Windows 10/11 (et Windows Server 2019+ pour le mode serveur d'impression) avant de déclarer la fonction validée.

Légende : ☐ à faire · ☑ validé (noter date, version de Windows, build Casse).

## Préparation de la VM

1. Windows 11 23H2+ à jour (WebView2 présent), une VM Windows 10 22H2, une VM Windows Server 2022 avec le rôle Serveur d'impression.
2. Copier `dist/windows-amd64/*.exe` (ou arm64 sur machine ARM). Vérifier `SHA256SUMS` (`Get-FileHash`).
3. Disposer d'au moins une imprimante réseau réelle ou d'un banc : sur la devbox, `go run ./tools/benchd -snmp 0.0.0.0:161 -ipp 0.0.0.0:631 -raw 0.0.0.0:9100` (root requis pour 161/631) et pointer la VM dessus.
4. Créer sur la VM : une file TCP/IP vers l'imprimante, une file « (Copie 1) » en double, une file vers une IP morte, une file sur port WSD si disponible.

## Socle (shared/)

| # | Vérification | Attendu | État |
|---|---|---|---|
| S1 | Double-clic sur chaque exe | La fenêtre s'ouvre, titre et langue = langue de l'interface Windows (FR/NL/EN) | ☐ |
| S2 | Lancer un exe en invite de commandes avec `--help` | L'aide s'affiche dans la console appelante (AttachConsole), pas de fenêtre | ☐ |
| S3 | `presse.exe probe 1.2.3.4 --json -` > fichier | Redirection conservée, JSON valide | ☐ |
| S4 | VM sans WebView2 (désinstallé) | Message localisé explicite, aucun téléchargement automatique | ☐ |
| S5 | « À propos » | SHA-256 affiché = `Get-FileHash` de l'exe | ☐ |
| S6 | Icône, propriétés du fichier (onglet Détails) | Icône dessinée, version, description, « Suite Casse » | ☐ |
| S7 | Écran 150 % / 200 % | Interface nette (manifeste PerMonitorV2) | ☐ |
| S8 | Journal d'actions | `%LOCALAPPDATA%\Casse\journal\<outil>-AAAA-MM-JJ.jsonl` créé après une action | ☐ |
| S9 | `shared/eventlog` : lecture `System` et `Microsoft-Windows-PrintService/Admin` | Événements avec messages localisés | ☐ |
| S10 | `shared/i18n` : changer la langue d'affichage Windows en NL | Outils en néerlandais au démarrage | ☐ |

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
| P11 | Purge du spouleur avec un travail en pause | Récapitulatif listant le travail et les fichiers ; sauvegarde dans `%LOCALAPPDATA%\Casse\presse\sauvegardes\spool-*` ; spouleur redémarré ; vérification OK | ☐ |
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
