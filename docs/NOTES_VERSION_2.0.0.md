# Casse 2.0.0 — notes de version (réorganisation des suites)

## Changement incompatible : codes de sortie

Les trois suites (Géomètre, Casse, Établi) partagent désormais **les mêmes codes de sortie** (contrat suite v2) :

| Code | Sens | Casse 1.x |
|---|---|---|
| 0 | OK | 0 |
| 1 | Avertissements | 1 |
| 2 | Problèmes | 2 |
| 3 | Erreur d'exécution | 3 |
| 4 | **Interrompu** (délai, annulation) | 4 = *utilisation incorrecte* |
| 5 | Droits insuffisants | 5 |
| 6 | Action refusée | 6 |
| 7 | **Utilisation incorrecte** (arguments) | — |
| 8 | Redémarrage requis | — |

**Scripts RMM** : un test `if %ERRORLEVEL% == 4` qui détectait une erreur d'arguments doit devenir `== 7`.
Pendant cette version, l'option **`--legacy-exit-codes`** rétablit l'ancienne correspondance (7 → 4, 8 → 0).
Elle sera retirée en 2.1.

## Autres changements

- Suite **Casse = dépannage** : Presse, Trame, Mire, plus Jalon, Tamis, Rodage et Loupe (outils autonomes, livrés dans le bundle).
- **Feuillet** devient un produit autonome (dépôt `feuillet`, releases séparées) ; il reste lançable depuis la console s'il est présent.
- Interface machine `suite info --json` / `suite run` pour Presse, Trame et Mire (pilotage par les consoles, `result.json` v2).
- Données à côté de l'exe : `<outil>-data\` (journal, sauvegardes, cache WebView2) au lieu de `%LOCALAPPDATA%\Casse\`.
- Console `casse.exe` reconstruite sur le moteur commun des suites (profils, dossier d'intervention, journal, intégrité).
