# CLAUDE.md — Projet Casse

Suite d'outils Windows portables « Impression, Périphériques & Bureautique de Terrain ».
Le cahier des charges complet est dans `docs/Structure projet - Suite Impression.md` : **le lire en entier avant tout travail** et s'y conformer. En cas de doute, ce document fait foi.

## Objectif
Un **produit fini et fonctionnel** : quatre exe portables (Presse, Trame, Mire, Feuillet) + la console Casse, **catalogue complet dès la v1** (y compris les fonctions marquées v2 dans le cadrage), interface FR/NL/EN.

## Contraintes techniques
- Go (dernière version stable) + Wails v2, cible `windows/amd64` (et `windows/arm64` si sans coût), compilés **depuis cette devbox Linux ARM64** (compilation croisée).
- **Pas de cgo** sauf impossibilité démontrée et documentée. API Windows via `golang.org/x/sys/windows` et syscalls.
- Monorepo : `shared/` (report, safety, i18n, ui-kit, eventlog, winapi, discovery) + `casse/{console,presse,trame,mire,feuillet}`. Les modules `shared/` sont conçus pour être réutilisés par les suites Géomètre et Établi.
- Chaque outil fonctionne **seul** (exe autonome) et expose : GUI Wails, mode CLI headless, rapport JSON (schéma partagé versionné), rapport HTML, résumé ticket texte, codes de sortie normalisés.
- **Feuillet** : aucun import réseau dans son arbre de dépendances, contrôlé par un test en CI (`go list -deps` ne doit contenir ni `net` ni `net/http`). Ne jamais écraser un fichier source.
- Licences : uniquement MIT/BSD/Apache/ISC/MPL. **Interdit : AGPL (MuPDF, Ghostscript), GPL dans le binaire.** Tenir `THIRD_PARTY_LICENSES.md` à jour.
- Lecture seule par défaut ; toute écriture passe par `shared/safety` : simulation → récapitulatif → confirmation → journal horodaté.
- Pas de signature de code : produire `SHA256SUMS`, builds reproductibles (`-trimpath`, version injectée), pas d'UPX, `DEPLOIEMENT.md` (SmartScreen, Unblock-File, AppLocker par hachage).

## Méthode de travail
1. Travailler **phase par phase** selon le §8 du cadrage. Ne passer à la phase suivante que lorsque le critère de fin est atteint.
2. Tenir `PROGRESS.md` à jour : phase en cours, fait, reste à faire, décisions prises, limites connues. C'est la mémoire du projet entre les sessions : **le relire au début de chaque session**.
3. Commits git fréquents et atomiques (messages en français, préfixe d'outil : `presse:`, `shared:`…).
4. Tests : unitaires pour tout le code indépendant de Windows (parseurs SNMP/IPP/PJL/EDID/USB ids, PDF, rapports). Le code Windows est isolé derrière des interfaces avec des implémentations factices pour les tests sous Linux. Bancs : snmpsim, ippeveprinter, écouteur 9100, corpus EDID, corpus PDF.
5. `make test`, `make lint` (golangci-lint), `go vet` et `make windows` doivent passer avant chaque commit de fin de tâche.
6. Ne jamais déclarer une fonction terminée si elle n'est que simulée : les limites réelles (ex. révocation hors ligne, UCSI « au mieux ») sont affichées dans l'UI et le rapport, et notées dans `PROGRESS.md`.
7. Le code ne peut pas être exécuté sous Windows ici : lister dans `TESTS_WINDOWS.md` les vérifications manuelles à faire sur une VM Windows pour chaque fonction dépendante de Windows.

## Commandes
- `make deps` — installe les outils (Wails CLI, golangci-lint, mingw si nécessaire)
- `make test` · `make lint` · `make windows` · `make release`
