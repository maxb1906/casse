# CLAUDE.md — Projet Casse

Suite d'outils Windows portables « Impression, Périphériques & Bureautique de Terrain ».
Le cahier des charges complet est dans `docs/cadrage/Structure projet.md` : **le lire en entier avant tout travail** et s'y conformer. En cas de doute, ce document fait foi.

## Objectif
Un **produit fini et fonctionnel** : trois exe portables (Presse, Trame, Mire) + la console Casse (Feuillet est devenu un produit autonome, dépôt `feuillet`, réorganisation des suites), **catalogue complet dès la v1** (y compris les fonctions marquées v2 dans le cadrage), interface FR/NL/EN.

## Contraintes techniques
- Go (dernière version stable) + Wails v2, cible `windows/amd64` (et `windows/arm64` si sans coût), compilés **depuis cette devbox Linux ARM64** (compilation croisée).
- **Pas de cgo** sauf impossibilité démontrée et documentée. API Windows via `golang.org/x/sys/windows` et syscalls.
- Monorepo `github.com/maxb1906/casse`, arborescence alignée sur la suite Établi (décision D13, elle prime sur la structure `shared/` + `casse/` décrite dans le cadrage) : un dossier par outil à la racine `{presse,trame,mire}/`, et `console/` = **édition Dépannage** du moteur de console commun `socle/console` (catalogue Presse, Trame, Mire, Loupe, Jalon, Tamis, Rodage ; profils `console/profils/*.yaml` ; distant désactivé par défaut ; Feuillet hors bilan) (paquet importable + `cmd/<outil>/main.go`), code commun dans le module **`github.com/maxb1906/socle/v2`** (report, safety, i18n, uikit, eventlog, winapi, discovery… ; ex-`pkg/`, `replace ../socle` pendant la réorganisation) partagé avec Géomètre et Établi ; tests transversaux dans `internal/alltools`.
- Livraison : exe en minuscules, `casse.exe` à la racine et les outils dans `outils\` (comme Établi et Géomètre).
- Chaque outil fonctionne **seul** (exe autonome) et expose : GUI Wails, mode CLI headless, rapport JSON (schéma partagé versionné), rapport HTML, résumé ticket texte, codes de sortie normalisés.
- **Feuillet** : dépôt autonome `feuillet` (garantie zéro réseau, `make zeronet` là-bas) ; la console Casse le lance comme exe externe (section « Bureautique »).
- Licence de la suite : **GPL-3.0** (`LICENSE`, décision D14). Dépendances tierces : uniquement MIT/BSD/Apache/ISC/MPL. **Interdit pour les dépendances : AGPL (MuPDF, Ghostscript), GPL.** Tenir `THIRD_PARTY_LICENSES.md` à jour (`go run ./tools/licensecheck -write`).
- Lecture seule par défaut ; toute écriture passe par `socle/safety` : simulation → récapitulatif → confirmation → journal horodaté.
- Pas de signature de code : produire `SHA256SUMS`, builds reproductibles (`-trimpath`, version injectée), pas d'UPX, `docs/DEPLOIEMENT.md` (SmartScreen, Unblock-File, AppLocker par hachage).

## Méthode de travail
1. Travailler **phase par phase** selon le §8 du cadrage. Ne passer à la phase suivante que lorsque le critère de fin est atteint.
2. Tenir `docs/AVANCEMENT.md` à jour (phase en cours, fait, reste à faire, limites connues) et `docs/DECISIONS.md` (décisions). C'est la mémoire du projet entre les sessions : **le relire au début de chaque session**.
3. Commits git fréquents et atomiques (messages en français, préfixe d'outil : `presse:`, `pkg:`…).
4. Tests : unitaires pour tout le code indépendant de Windows (parseurs SNMP/IPP/PJL/EDID/USB ids, PDF, rapports). Le code Windows est isolé derrière des interfaces avec des implémentations factices pour les tests sous Linux. Bancs : snmpsim, ippeveprinter, écouteur 9100, corpus EDID, corpus PDF.
5. `make test`, `make lint` (golangci-lint), `go vet` et `make windows` doivent passer avant chaque commit de fin de tâche.
6. Ne jamais déclarer une fonction terminée si elle n'est que simulée : les limites réelles (ex. révocation hors ligne, UCSI « au mieux ») sont affichées dans l'UI et le rapport, et notées dans `docs/AVANCEMENT.md`.
7. Le code ne peut pas être exécuté sous Windows ici : lister dans `docs/RECETTE.md` les vérifications manuelles à faire sur une VM Windows pour chaque fonction dépendante de Windows.

## Commandes
- `make deps` — installe les outils (Wails CLI, golangci-lint, mingw si nécessaire)
- `make test` · `make lint` · `make vet` · `make zeronet` · `make licenses` · `make windows` · `make release` (archives `dist/casse-<version>-windows-<arch>.zip` + `SHA256SUMS`)
